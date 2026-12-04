# Gomar

Gomar is an open-source restaurant back office. Staff can ask Claude Code or
Codex what their branch sold, using their current Gomar permissions. With
proposal access, a branch administrator can ask the assistant to prepare a
catalog change, then review and approve or reject it in Gomar.

[Connect Claude Code or Codex](app/README.md#staff-mcp-connection) ·
[Run Gomar locally](app/README.md#local-startup) ·
[Try the synthetic demo](#synthetic-demo-with-invented-data)

Gomar uses Go, PostgreSQL, and Vue. Turnate is a separate hosted service.
The steps below describe the features of a Gomar instance with the stated
settings enabled. [BSD 3-Clause license](LICENSE)

## Read sales for one branch

Open the staff workspace at `/`, sign in, and select your business under
**Razón social** and your branch under **Local**.

On an instance with protected HTTPS Unix ingress, `-enable-mcp`, and
`-enable-mcp-remote`, choose **Claude** or **Codex** and run the displayed
command in your terminal with that client installed. Check the branch in the
browser and choose **Autorizar lectura**. This read-only connection uses
OAuth and Streamable HTTP at `<app-origin>/mcp`. It lasts 15 minutes and you
can revoke it under **Administrar accesos**.

For this suggested prompt, the app also needs `-enable-pos`. Your membership
needs `read_business_data` and a current grant to the active branch. Use a
read connection pinned to that branch.

> ¿Cuánto vendimos por Caja el mes pasado en [sucursal]? Decime el mes y el total en pesos.

The assistant can resolve the business and branch with `gomar_list_entities`
and `gomar_list_outlets`, then call `gomar_sales_summary` with
`period=previous_month` for that branch. It totals recorded Caja sales by
Gomar's registration time for the previous Buenos Aires calendar month and
returns ARS in integer centavos. If Gomar denies the call, report the denial.

## Propose a product rename and approve it in Gomar

For this local stdio workflow, start Gomar with `-enable-mcp`, `-enable-pos`,
and `-enable-mcp-proposal-sessions`. Sign in with an `administration`
membership and a current grant to the active branch you want to change.

1. For the branch read connection, open **Integraciones → Conectar Claude o
   Codex → Comandos para este local**. The packaged `bin/gomar-mcp` runs over
   stdio with `--origin` and `--token-file`.
2. Under **Sesiones de propuestas → Qué puede proponer este chat**, select
   **Cambiar el nombre de un producto de caja** and choose **Crear sesión de
   propuestas**. Add `--proposal-session-token-file <private-file>` and
   `--proposal-session-action pos_product_rename` to the local MCP command.
   Use absolute paths to separate private `0600` files for the two keys.
   Keep the keys out of chat, URLs, command arguments, and shared config.
3. Try this suggested prompt.

   > En [sucursal], prepará una propuesta para cambiar el nombre de [producto] a [nombre nuevo]. Si hay más de una coincidencia, preguntame cuál.

   The assistant can use `gomar_pos_catalog` to identify the product and its
   current revision, then call `gomar_propose_pos_rename` to get a pending
   receipt.
4. In the **same browser login** that issued the session, open **Sesiones de
   propuestas**, choose **Actualizar sesiones y propuestas**, and open the
   receipt with **Ver propuesta** followed by its number. Review **Nombre
   actual** and **Nombre propuesto**. Choose **Continuar con este cambio**
   and **Confirmar cambio de nombre** to apply the rename, or **Rechazar
   propuesta** and **Sí, rechazar** to decline it.

Use Gomar's browser interface for checkout, private files, and proposal
decisions. Caja pre-bills and tender records are internal, non-fiscal records.
The repository includes a fiscal controller simulator and a WSFE outbox
fixture. See the [Spanish prompt guide](app/MCP-GUIA-DE-CONSULTAS.md) and
[MCP coverage matrix](app/MCP-COVERAGE.md) for tool limits and workflows,
including the scope of payment and reconciliation reads.

## Run the application

Build and start the [standalone application](app/README.md). The staff
workspace at `/` accepts a scoped link such as
`/?entidad=<entity>&local=<outlet>` and checks your access when you open it.
Use `/pos` for **Caja** when POS is enabled, `/reservas/{venue}` for a
configured venue with public reservations enabled, and `/admin/` for
platform administration. `/alta` is a separate, gated signup flow.

## Synthetic demo with invented data

The root `bin/gomar` preview uses fixed payables fixtures and runs without
the app, a database, or a Gomar account.

### Try it in Codex

The module requires Go 1.25 or newer. The preview has been tested with Go 1.27.4. Build from the repository root:

```sh
mkdir -p bin
go build -o bin/gomar ./cmd/gomar
```

Register the binary in Codex CLI from the same directory:

```sh
codex mcp add gomar-preview -- "$PWD/bin/gomar" --synthetic-demo
codex mcp get gomar-preview
```

Open a new Codex session and paste:

> Usá la herramienta de Gomar para decirme cuánto queda pendiente y cuánto está vencido. Separá pesos y dólares y aclarame que son datos inventados.

The preview exposes one read-only tool, `get_payables_summary`. It takes no arguments and returns integer cents by currency. At the fixed example date, it reports ARS 209.50 pending, of which ARS 128.50 is overdue, and USD 6.25 pending, none overdue.

The command requires the exact `--synthetic-demo` option. It runs over standard input and output using the official MCP Go SDK. It opens no network listener, uses no credentials, and has no database, upload, or write actions. Remove the preview entry with `codex mcp remove gomar-preview`.

### Try it in Claude Code

Use the same build. Start the preview and leave this terminal open:

```sh
./bin/gomar --synthetic-claude
```

It prints a fresh local URL, such as `http://127.0.0.1:43129/mcp`.
Copy the exact URL from your terminal. From the project where you want
to try the preview, register it and check its status:

```sh
claude mcp add --transport http --scope local gomar-preview 'http://127.0.0.1:43129/mcp'
claude mcp get gomar-preview
```

Replace the example port. The `add` command changes Claude Code's
local entry for that project. This is separate from Codex's stdio
command and registration. Remove it with
`claude mcp remove gomar-preview --scope local`. To stop the server,
press Ctrl-C in its terminal. Restarting may select a new port.

The HTTP preview binds only to `127.0.0.1` and uses short-lived
sessions. It accepts no credentials and does not authenticate other
local processes. Do not expose it through a tunnel or proxy, or use it
for real data. The status check does not start a model conversation.

### WhatsApp fixture replay

This offline preview reads one generated event to EOF and prints a JSON
reply to stdout. It does not connect to WhatsApp or send anything.

```sh
./bin/gomar --synthetic-whatsapp < examples/whatsapp-synthetic.json
```

“Cuánto debemos” returns the same generated payables totals as the Codex
preview. Other text, statuses, non-text messages, and unknown senders get
no reply. This is a one-event fixture, not a webhook server, provider
integration, or persistent message journal.

The fixture uses the [Meta WhatsApp envelope](https://developers.facebook.com/docs/whatsapp/guides/interactive-messages/).

## Tests

Run the synthetic preview tests from the repository root.

```sh
go test ./...
```

See [application build and tests](app/README.md#build-and-test) for app checks
and [third-party notices](THIRD_PARTY_NOTICES.md) for dependency licenses.
