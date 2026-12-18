# Row action names · issue 234

Playwright captured the local app in Chrome with extra synthetic records in
the disposable bookings and inbox fixture. The visible button text stays
short. The accessibility tree includes the row context after that text.

- [Staff inbox](inbox.png) shows two files in the pending list. For example,
  the first read action starts with **Leer datos · archivo 1 · Factura · WhatsApp**.
- [WhatsApp requests](whatsapp.png) shows three open requests. The second
  claim action starts with **Me ocupo · pedido 2 · terminación 0002**.
- [Reservations](reservations.png) shows several bookings at the same time.
  The second cancellation starts with **Cancelar reserva · QA Grupo 2**.

The Chrome journey selects controls by accessible name and checks list
semantics. Run it with `bash scripts/qa-mcp-stock-journey.sh --with-bookings-wiki --with-pos-table-checks --with-manual-tender --with-table-finalization`.
The screenshots show layout. Vitest checks duplicate records, visible label
prefixes, menu positions, payment details and the notice approval step.
