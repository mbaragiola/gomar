# Staff invoices and payment receipts

Open **Comprobantes → Facturas y pagos por correo y WhatsApp** for the
selected outlet. The MCP tool `gomar_open_staff_inbox` opens the same page.
An administrator verifies the identity and contact details with the member, chooses an existing member and saves their email address,
international phone number or both. Saving replaces the private address and
clears the phone link. Remove both channels before reassigning a number.

Purchasing can submit invoices and see their own submissions. Accounting
and administration can also submit payment receipts, review the branch queue,
download a file and confirm removal. No submission or review posts a purchase,
moves stock, issues an invoice or records a payment.

Send a PDF, JPEG or PNG up to 4 MiB. Prefix the subject or caption with
`[pago]` for a payment receipt. Use a separate message for each kind.
The inbox accepts up to 100 files per member per branch in seven days.
It shows the oldest 100 pending files first. Identical bytes count once per
outlet. The inbox flags duplicate files and conflicts between kinds. It rejects repeats
after removal until cleanup. Save records elsewhere before review.
Review removes file contents. Access ends after seven days and an hourly
job removes expired rows. Account for backups separately.

## Forwarding

The operator sets up a dedicated receiving subdomain and deploys
[the email relay](../examples/staff-email/worker.mjs) for that subdomain.
Keep support mail separate. Configure the same lowercase domain in
`INBOX_DOMAIN` and `-staff-email-domain`. Store a fresh random signing key
of at least 32 bytes as the Worker secret `INBOX_KEY` and a protected server
file at `-staff-email-key-file`. Point `INBOX_URL` to the HTTPS endpoint
`/webhooks/staff-email` on the protected Unix deployment. Disable request
body and address logging. Both mail settings are off by default.

Only the member can see their private destination. Forward the original
attachments from the assigned address, up to eight files and 12 MiB of
raw email. The relay signs the recipient, timestamp and bytes. The From
header does not prove who sent the file. Treat all files as untrusted and
check the supplier, amount and payment details independently. Mail cannot
read data or issue commands. The app ignores quoted text and links.
It does not connect to a mailbox.

## Staff WhatsApp

Use a separate Cloud API number for each staff inbox. Follow the
[WhatsApp setup](WHATSAPP.md) for credentials and webhook verification.
Set `StaffOutletUUID` to the outlet record UUID in the number's private
configuration. Omit the guest business, branch, venue, contacts and menu.
Keep the guest number on its existing configuration. Give staff the team
number separately. Each member selects **Vincular mi WhatsApp** and sends the
displayed command from their assigned phone within ten minutes.

Send `ayuda` for instructions or `pendientes` for your own pending count.
Optionally install the owner's OpenAI key through `OpenAIKeyFile` on this
number. With a key, the server sends short text after `ia ` to the provider
to classify the request. Keep personal and financial details out of prompts.
The model cannot access files, post entries or reply directly. The app checks
permissions and chooses the response. Fixed commands work without a key.

## Local checks

Run `node examples/staff-email/worker.test.mjs`, the PostgreSQL suite
(including `TestPostgresStaffInbox`) and the packaged MCP journey with
`--with-bookings-wiki`. Before live intake, check migration 080, runtime
table grants, provider delivery, file retrieval and revocation with test
accounts. The synthetic tests use a fake provider transport.

Suspension blocks new deposits and invalidates pairing. Verify the member
again before reactivating. Saving rotates the address. Unknown destinations
and mismatched senders cannot deposit files. Matching email still carries
no authority. All accepted files wait for signed-in human review. Staff
attachments trigger no outbound WhatsApp message.

**Leer datos** runs on demand on the host. Install Bubblewrap, util-linux
(prlimit), Poppler (pdftoppm), Tesseract and its English language data.
Allow unprivileged user namespaces. The reader sees the first page only
and looks for Spanish labels followed by a colon. It never executes text
or sends it to a model. Treat all values as low-confidence suggestions.
If isolation or reading fails, review the original manually. The app
does not store extracted text.

For unknown staff numbers or unknown and ambiguous senders at an assigned
address, quarantine keeps only the last event time per channel and branch
for seven days. Administrators see the latest time. Ask the member to
resubmit after verification. No one can release unknown files into the queue.
