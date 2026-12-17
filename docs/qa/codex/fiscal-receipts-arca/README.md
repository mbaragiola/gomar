# Saved table fiscal status

[Desktop](desktop.png) shows the newly saved synthetic check for table 7.
[Phone](phone.png) shows that check after opening the packaged MCP handoff
and explicitly consulting the table. Both captures show the Caja panel in
Chrome with a pending fiscal document and the separate non-fiscal notice.

Captured with Playwright from the disposable PostgreSQL and loopback runtime
of `bash scripts/qa-mcp-stock-journey.sh --with-pos-table-checks`. Network
isolation was enabled. The journey uses fictional products and staff only.
