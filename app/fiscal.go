package main

import (
	"errors"
	"strconv"
	"strings"
)

func validateFiscalConfig(live bool, getenv func(string) string) error {
	if !live {
		return nil
	}
	point, err := strconv.Atoi(getenv("GOMAR_ARCA_POINT_OF_SALE"))
	if err != nil || point < 1 || point > 99999 || strings.TrimSpace(getenv("GOMAR_ARCA_CUIT")) == "" ||
		strings.TrimSpace(getenv("GOMAR_ARCA_CERT_REF")) == "" || strings.TrimSpace(getenv("GOMAR_ARCA_KEY_REF")) == "" {
		return errors.New("live fiscal issuance requires ARCA point of sale, CUIT, certificate and key references")
	}
	return errors.New("live fiscal issuance unavailable pending approval and transport implementation")
}
