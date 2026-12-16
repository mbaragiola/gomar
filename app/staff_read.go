package main

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Read only the first page. The renderer and OCR process see no app files,
// network, inherited environment, or writable host directory.
func staffRead(ctx context.Context, file staffFile) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	run := func(input []byte, limit int, tool string, args ...string) []byte {
		path, err := exec.LookPath(tool)
		if err != nil {
			return nil
		}
		flags := []string{"--unshare-all", "--die-with-parent", "--clearenv", "--setenv", "OMP_THREAD_LIMIT", "1", "--ro-bind", "/usr", "/usr", "--symlink", "usr/lib64", "/lib64", "--symlink", "usr/lib", "/lib", "--dev", "/dev", "--ro-bind", path, "/reader", "/usr/bin/prlimit", "--as=536870912", "--cpu=5", "--", "/reader"}
		cmd := exec.CommandContext(ctx, "bwrap", append(flags, args...)...)
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(out, int64(limit)+1))
		out.Close()
		if cmd.Wait() != nil || err != nil || len(data) > limit {
			return nil
		}
		return data
	}
	data := file.body
	if file.mime == "application/pdf" {
		data = run(data, 16<<20, "pdftoppm", "-singlefile", "-scale-to", "2000", "-gray", "-")
	}
	if len(data) == 0 {
		return nil
	}
	return staffFields(string(run(data, 64<<10, "tesseract", "stdin", "stdout", "--psm", "6")))
}

var staffLabel = regexp.MustCompile(`(?i)^(proveedor|razón social|razon social|fecha de emisión|fecha|vencimiento|total|iva|impuestos)\s*:\s*(.+)$`)
var staffAmount = regexp.MustCompile(`^\$? *[0-9][0-9.,]{0,19}$`)
var staffDate = regexp.MustCompile(`^[0-9]{1,2}[/.-][0-9]{1,2}[/.-][0-9]{4}$`)

func staffFields(text string) map[string]string {
	fields := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		match := staffLabel.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		key, value := strings.ToLower(match[1]), match[2]
		switch key {
		case "proveedor", "razón social", "razon social":
			key = "proveedor"
			if len(value) > 120 {
				continue
			}
		case "fecha", "fecha de emisión", "vencimiento":
			if key != "vencimiento" {
				key = "fecha"
			}
			if !staffDate.MatchString(value) {
				continue
			}
		default:
			if key == "iva" {
				key = "impuestos"
			}
			if !staffAmount.MatchString(value) {
				continue
			}
		}
		if old, ok := fields[key]; ok && old != value {
			value = "En conflicto"
		}
		fields[key] = value
	}
	return fields
}
