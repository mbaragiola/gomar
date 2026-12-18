# WhatsApp request queue · issue 240

Playwright captured the queue on page two of Reservas in local Chrome
during `bash scripts/qa-mcp-stock-journey.sh --with-bookings-wiki`.
The isolated app and PostgreSQL database contained only synthetic data.

- [Automatic updates active](active.png) shows the 30-second interval and pause button.
- [Paused after manual refresh](paused.png) shows the same requests and available actions after pressing Enter to pause and choosing **Actualizar pedidos**.

The journey checked the scoped MCP waiting count while paused, resumed
with Space and claimed the waiting request. Vitest covers timed refreshes,
interrupted requests, pagination and polite network failure announcements.
