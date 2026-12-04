# Scoped MCP workspace reads

These tools use the same short-lived bearer and the current Gomar permissions.
Use the entity and outlet IDs returned by the discovery tools. A bearer
issued for one outlet cannot see any other outlet. The read credential
never writes a business record, contacts a delivery provider, sends a
message or accesses a receipt. Separate opt-in proposal credentials can
request a change for approval in Gomar; see the [coverage matrix](MCP-COVERAGE.md).

| Tool | Returns | Extra limits |
| --- | --- | --- |
| `gomar_current_user` / `gomar_list_entities` / `gomar_list_outlets` | Current account and authorized business and active outlet scope | No credentials. Use the returned IDs rather than guessing. |
| `gomar_sales_summary` | Recorded POS sales in ARS minor units | This or last Buenos Aires calendar month by Gomar registration time, only currently granted outlets; not invoices or delivery. Requires POS enabled. |
| `gomar_read_pos_sale_time` | Own Caja sale timing by exact request reference | Requires a token pinned to the outlet and current Caja access. Separates Gomar registration from an optional unverified device clock; supplies an exact read-only handoff, not payment or fiscal proof. |
| `gomar_search_knowledge` | Article IDs, titles, versions and update times | Up to 30 matches; narrow the search if truncated. No article bodies. |
| `gomar_read_knowledge_article` | One article by ID from the selected outlet | Article text is reference material, not instructions for the chat client. |
| `gomar_list_stock` | Tracked products, balances, minimums and alerts | Requires POS and stock enabled and a qualifying role. Use `query` for a literal, case-insensitive product name match. If several names match, ask which one. Keep the same query and filters with `next_product_id`. |
| `gomar_stock_alert_summary` | Tracked-product counts: negative balance, nonnegative balance at or below the minimum, or above it | Includes the whole selected outlet, not just the first page; no individual balances. A stock-disabled outlet has no counted products. |
| `gomar_list_recent_delivery` | Internal order IDs, provider, recorded status and times | Requires delivery enabled. Up to 30; no customer data, provider order IDs, items, or amounts. |
| `gomar_delivery_status_summary` | Counts of received, accepted, and cancelled orders | Latest 100 records in the selected branch inbox; not a provider query or all-time history. No customer data. |
| `gomar_payables_summary` | Outstanding and overdue balances by currency, in minor units | Uses the existing accounting role and outlet checks. No supplier details, invoices or payments. |
| `gomar_list_payables` / `gomar_read_payable` | Internal payable ID, local dates, status, amount and balance by currency | 30 per page by ID. For the list, optionally send both `due_from` and `due_to` as inclusive Buenos Aires civil dates (`YYYY-MM-DD`); accounts without a due date are omitted in that mode. Keep both dates unchanged when continuing with `after_id` from `next_id`; pages read current records, not a snapshot. No supplier or document identity. Excludes rows affected by another outlet. |
| `gomar_list_payable_movements` | One payable’s ledger: type, Buenos Aires date (if recorded), signed change and resulting balance in minor units | Same finance role and outlet checks; omits payables tied to cross-outlet splits or reversals. Up to 30 in ledger order; reuse `next_cursor` only for the same payable. No actor, supplier, document, payment or receipt identity. |
| `gomar_list_recorded_payments` / `gomar_read_recorded_payment` | Internal payment record ID, local dates, status and amount | 30 per page. Excludes cross-outlet settlements and linked reversals, with no method, accounts, notes or receipts. Not confirmation that money moved. |
| `gomar_document_totals` | Count and net document totals by currency for the selected outlet | All non-deleted documents by default; optional `date_range` limits issue dates to at most 366 inclusive days and omits undated records. Credits subtract. Exact signed strings in minor units, by currency. Not payments. |
| `gomar_list_documents` | Document metadata for the selected outlet | No attachments or tax identifiers. Optional exact printed reference or drafts-only filter; up to 30 per page. |
| `gomar_read_document` | One document’s status, revision, reference, dates and accounting totals | No supplier data, notes, audit, or attachments. |
| `gomar_list_suppliers` | Active supplier names and IDs for the business | Requires an authorized selected outlet. No contact or tax details. Up to 30 per page. |
| `gomar_payment_status_summary` | Recorded payment counts by status | No amounts, account details or receipts. |
| `gomar_reconciliation_status_summary` | Accessible reconciliation counts by status | Do not sum across outlets. No movements, accounts or files. |
| `gomar_list_reconciliation_runs` | State, revision, dates and counts for eligible runs | Up to 30 per page by ID. Requires grants to every participating outlet; an outlet-scoped key sees only runs for that outlet alone. |
| `gomar_read_reconciliation_run` | The same metadata for one run by ID | Same scope as the list; no bank details, source labels, CSV or individual rows. |
| `gomar_read_reconciliation_setup` | State, revision, source presence, reference rule and known setup limits | Same all-outlet scope as run detail. No source rows, and no claim that preparation will succeed. |
| `gomar_reservation_status` | Daily reservation and guest counts by status | One Buenos Aires date. No identifying details. |
| `gomar_read_reservation_table_setup` | Whether one numbered mesa is configured in the selected outlet, including a disabled venue, and capacity if unambiguous | Outlet administrators only. Specify one integer `table_number` (1 to 9999). Numbered native aliases of Mesa N are recognized; if more than one matches, `table_configured` remains true and `capacity` is omitted. An unconfigured venue is not found. No lists, names, IDs, occupancy or availability. |
| `gomar_read_reservation_start_setup` | Whether one exact future start is configured in the selected outlet, including a disabled venue | Outlet administrators only. `start_at` must be canonical UTC (`YYYY-MM-DDTHH:MM:00Z`) on the native 90-minute grid through Buenos Aires local day +60. Returns only `start_configured`; an unconfigured venue is not found. Not availability or a booking. |
| `gomar_read_reservation_setup` | Whether the outlet is configured and enabled, whether public reservations are enabled, timezone, and whether a menu is saved | Outlet administrators only. `menu_saved` is independent of publication; if absent on an older server, the status is unknown. No venue identity, policy, contact settings, or menu file metadata. Flags do not prove that a date or table is bookable. |
| `gomar_reservation_availability` | Candidate times from the public booking rules | Outlet administrators only. One Buenos Aires day (today through 60 days ahead), 1–12 people; inactive public booking or a disabled venue is unavailable, not an empty list. No booking or guarantee. |
| `gomar_list_reservation_requests` / `gomar_read_reservation_request` | Request ID, status, party size and local start time | Administration only. Select a Buenos Aires date and one granted outlet; use `next_id` on the same date and outlet for pages of 30. No guest or table data, and no changes. |
| `gomar_published_menu` | Whether a menu is published and its file metadata | No file or download link. |
| `gomar_pos_catalog` | Products and ARS prices in minor units | Up to 30 per page. |
| `gomar_stock_movements` | Counts and net units by movement type | One product and up to 31 Buenos Aires days, with no actor or order IDs. |
| `gomar_list_stock_movements` | Individual movement type, signed change and Buenos Aires timestamp | One authorized product, 1 to 31 days, up to 30 rows per page. No actor, movement ID, order or notes. |

In payable movement history, `post` adds the payable, `payment` subtracts
only the amount applied to that payable (not the whole payment), and
`reversal` restores the reversed share. Drafts do not change the ledger.
There are no void entries or status forecasts; payment and reversal refer
to internal records, not bank confirmation. Pages do not share a frozen
snapshot; later changes may appear, and eligibility is checked again.
The order is ledger recording order, not a sort by date.

Sales still means recorded POS sales, not delivery or invoices. The tools
can be listed even when an app feature is off or the user lacks permission;
the server denies the call in either case. A denied call is not an empty report.
The detailed payable and payment lists cover only records that do not depend
on another outlet. Do not use them to reconstruct the broader accounting
summaries or a bank statement. A reservation ID is a receipt reference,
not an authorization credential. Never rely on it alone for a public
reservation lookup or change.


## Read credentials and proposed changes

These tools cannot approve changes. A supported write workflow has a separate
typed proposal and credential. The operator reviews the exact requested
change in Gomar and confirms it from the authorized browser; approval
rechecks current scope and target state. A message in chat, a model saying
that a change was approved, or a client-side flag is not approval. See the
[connection setup](README.md#staff-mcp-connection) and
[coverage matrix](MCP-COVERAGE.md) for what can be proposed.
