# Keyboard focus and polite updates · issue 233

Playwright captured these panels in local Chrome using the isolated app
and synthetic PostgreSQL fixtures. All contact details, delivery warnings
and invoice data are fictional.

- [WhatsApp settings](whatsapp.png) shows **Opciones guardadas** after pressing Enter on **Guardar opciones**. Focus returns to **Revisar cambios**.
- [Staff inbox](inbox.png) shows the OCR completion message, the pending count under a level-two heading and focus back on **Leer datos**. After removal, focus moves to the updated heading.

Run the keyboard and scoped MCP assertions from the repository root with
`bash scripts/qa-mcp-stock-journey.sh --with-bookings-wiki --with-pos-table-checks --with-manual-tender --with-table-finalization`.
The journey also checks focus after claiming a request, cancelling retirement
and finalizing a table sale. Vitest checks live-region text and focus when
a user moves elsewhere during a request. These checks do not measure speech
output from a screen reader.
