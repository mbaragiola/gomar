# WhatsApp Business reservations

This opt-in adapter serves one Meta app and multiple restaurants. Each Cloud
API phone number maps to one published branch. Guests and staff stay in the
same WhatsApp chat. The adapter does not assign an agent or run an inbox.

## Before enabling a number

1. Check [Meta's Coexistence requirements](https://developers.facebook.com/documentation/business-messaging/whatsapp/embedded-signup/onboarding-business-app-users/).
   Use Embedded Signup through a Tech Provider or Solution Partner for an
   existing WhatsApp Business app number. A phone app login alone cannot send
   Cloud API messages. Keep the phone registration. Do not import history.
2. Use a test number first. Check that branch staff see incoming chats and
   can answer from the phone. Assign someone to watch the inbox. Disable
   conflicting automated replies. Verify both guest messages and staff echoes
   on the devices staff actually use.
3. Check the business, branch and venue mapping, available tables, service
   times, cancellation terms and guest privacy notice. The adapter cannot
   publish a venue. Staff confirm pending requests in the normal branch queue
   and review a separate notice under **Avisar al cliente**.
4. Apply migrations 075 through 087 on an isolated copy first. Run the server behind the
   protected Unix HTTPS proxy without direct public reservation routes. Add
   one `-whatsapp-config /absolute/private/path` per number. Use a regular
   owner-only file (0400 or 0600) with a single compact JSON object, no
   spaces or line breaks inside, at most 4096 bytes. Keep it out of Git.

| Field | Value |
| --- | --- |
| BusinessID, PhoneNumberID | Meta WhatsApp Business Account ID and phone number ID as digit strings |
| Business, Branch, Venue | Published business slug, branch slug and venue slug |
| AppSecret, VerifyToken | Meta app secret and a separate random callback verification token of at least 32 characters. Common to the app |
| AccessToken | Cloud API messaging token for the number |
| ChatKey | Independent random 32-byte key in unpadded base64url. Keep stable across restarts and access token changes |
| SharedInboxVerified | Boolean true only after testing the staff inbox |

5. Expose only the exact HTTPS path `/webhooks/whatsapp` for GET and POST.
   Keep query strings, headers and bodies out of logs. Preserve the raw
   request body and signature. Subscribe to `messages` and
   `smb_message_echoes` and connect the correct WhatsApp Business Account.
   Check access to Graph v27.0. Monitor failed callbacks and message delivery
   in Meta. API acceptance does not establish delivery.

## Branch menu and other chats

Branch admins open **Reservas → WhatsApp** to add, edit, move or remove
destinations and control the PDF link. Review and save the list. Settings
apply to future messages. Server options below supply initial defaults only.
After the first save the branch settings take precedence, even for an empty
list. Use `gomar_open_whatsapp_settings` to check status and open the same
editor from an authorized MCP connection. Keep provider keys on the server.

Under **Mensaje de bienvenida**, choose **Subir carta PDF** for the branch upload
or **Usar enlace externo** for a public HTTPS link. Preview the link in a browser
and verify that it opens the correct menu without signing in. The server checks
the URL format and never downloads the external file. Anyone who receives the
link can share it. Removing a link from new replies cannot revoke external access.
Changing to an external link disables the WhatsApp download of the uploaded file.
It keeps the file for the branch and does not change web reservation settings.

Set `"ShareMenuPDF":true` only for a branch that wants its uploaded menu
to be public. Allow GET and HEAD to the exact menu path
`/api/v1/public/reservas/{venue}/menu.pdf` on the configured HTTPS host.
Preserve the query string and disable caching. The welcome reply includes
the link only while the branch and venue are enabled and the PDF exists.
Check the download from a signed-out phone. Removing the PDF disables
existing links. This setting does not enable web reservations.

To offer another team’s public WhatsApp number, add a field like
`"Contacts":[{"Label":"Eventos","Phone":"+12025550100"}]` to that number's
configuration. Replace the fictional number with the approved international
destination. Use short one-word labels. Guests can type the option number
or label at the main menu. The link opens another chat. The guest sends
the first message. The bot shares no conversation or booking details.
Option 0 still pauses automation in the original chat.

## Fixed menu and optional date parsing

The default numbered menu works without an LLM. Guests choose 1 to reserve,
2 for the cancellation policy, or 0 to reach staff. They can type `menú`
to restart the booking steps. Numbers refer to the times the guest saw,
even if availability changes.

To add optional date and party-size parsing for one number, set
`OpenAIKeyFile` in its configuration to an absolute path to a separate
0400 or 0600 file containing that branch's OpenAI API key. Restart the
server. Omit the field to disable AI. Check the guest notice and provider
budget first. The operator supplies the file outside the dashboard.

Only option 3 on the main menu followed by `IA mañana para cuatro` or
another explicitly prefixed query sends the query text to OpenAI. The
prompt includes today's local date. Do not include personal data in the
query. The bot adds no guest identifier or chat history. It uses
`gpt-4.1-mini` with storage disabled, checks the parsed date and party size,
and falls back to the fixed date menu if the call fails. Only the booking
service lists slots and accepts the guest's explicit request.

## Acceptance check

Use an approved test guest. Choose 1, then 2 for tomorrow, then 4 guests. Pick a listed time and
send `confirmo Ana Pérez`. Check for one pending request in the right
branch. A repeated delivery of the same message must not add a request.
Selection expires after 30 minutes of inactivity. Dates use Argentina time.

Send `humano` midway through a new request. Confirm that staff see the
request in the app, can answer there and the bot stays silent on further
guest messages. A staff message echo also pauses automation. The guest
can send `bot` to start again. The pause ends after 24 hours of inactivity.
The guest adapter ignores media. Signed status updates only affect delivery tracking. It does not forward transcripts.
The local message and chat tables hold keyed digests, times, a pause flag
and the current selection. The next accepted message clears rows older
than 24 hours. The normal reservation record includes the guest name.

Remove the number's flag and restart to stop automatic replies. Leave the
staff inbox available. Do not remove shared subscriptions for other numbers.

## Optional branch assistant

[Ziggy](../ziggy/README.md) adds branch-specific guest support to option 3.
Set both `OpenAIKeyFile` and `ZiggyFile` on a guest number to opt in.
Keep staff numbers separate. The operator installs both private files.

## Delivery status

The branch settings and the packaged MCP settings tool show separate
counts for accepted, delivered, read, failed and unknown replies in the
last 24 hours. Check WhatsApp Business before following up. A missing
read receipt does not mean failure. Delivery never changes a reservation.

Each attempt uses scoped HMACs for the event, recipient and provider ID.
The callback carries the opaque attempt key so an early signed update
can bind the provider ID. The app keeps no message text, phone number
or provider error details in this table. Only the numeric error code
reaches the support log for a matched failure. An hourly sweep deletes expired
rows. An ambiguous response leaves the attempt unknown and blocks a
second dispatch for that event.

## Processing inbound messages

After checking the signature and number, Gomar commits guest messages to
PostgreSQL before acknowledging them. Each number has two workers and room
for 256 pending jobs. A full queue returns 503 so Meta can retry. Staff
echoes pause the chat immediately, even while a worker waits for AI.
Other messages run in arrival order within a chat. Workers release the
database connection before provider calls.

The queue encrypts each message with a key derived from the number's
ChatKey. Keep this key stable while work remains. Each job expires after
30 minutes or at the end of the 23-hour reply window, whichever comes
first. The minute sweep removes expired ciphertext and keeps the keyed
event ID in the 24-hour replay ledger. A stopped worker's
lease expires after 45 seconds. The delivery record blocks a second send
after an ambiguous dispatch.

After 30 seconds, branch settings and the packaged MCP settings tool
show a delay warning. The support log reports oldest age and retry count
without message content. Check the phone inbox before replying.

## Guest choices

Lists keep the numbered reply in the message body. Guests can tap a day,
an offered time, a named destination or human help. With eight destinations,
the list keeps all eight, human help and the reservation action. Type the
other fixed options using the numbers in the message. **Más horarios** opens
the rest of a long time list. Messages longer than the interactive limit
use text only.

Each reply replaces the chat's previous offer. A changed menu, a forwarded
or repeated tap or an expired offer asks the guest to choose again.
Availability is checked again before the guest confirms a booking.
No staff endpoint or MCP action can answer for a guest.

## Staff requests

Reservas shows the last four digits and request time for open requests.
Match both in the branch's WhatsApp Business inbox. If the match is
ambiguous, check the thread before replying. Gomar keeps no transcript
in the task. Access ends after 24 hours and the minute sweep removes
expired tasks. A new request alerts each open panel once. Refresh runs
every 30 seconds while visible.

**Me ocupo** claims the task. Use **Dejar para otro turno** to release it.
A staff echo stops the wait timer. A bot acknowledgment does not count.
Closing records the operator and leaves the bot paused. The guest can
send **bot** to restart it.

### Review Ziggy answers

In Reservas open WhatsApp and select Revisar respuestas. The first draft
uses the operator profile. Staff answer dietary questions until the first
publication. Guests can still ask for hours. Later drafts start with the
branch publication.
A preview shows the answer for a sample intent without contacting a model.
Blank facts and allergy questions go to staff. Review changes and publish.
To roll back, load the previous version as a draft and publish again.
Each publication records the author and time. Reload after a conflict.

The next Ziggy question uses the published facts for that branch. Changing
the uploaded bytes or saved external URL after review blocks both dietary
answers until the next review. The service does not fetch external files.
If a file changes at the same external URL, review it manually. A publication
does not enable Ziggy or change the booking calendar.

### Branch allowance for optional AI

Start at zero. The operator verifies the current standard rates for the
configured gpt-4.1-mini account. Set AIInputNanos and AIOutputNanos in the
private number file to conservative whole billionths of a US dollar per
token, rounding up. Multiply USD per million tokens by 1000. Set AIRatesUntil
to the RFC3339 expiry of that rate check. Missing or expired rates disable
paid calls. Restart after changing the private file. Keep a separate provider
limit. The branch estimate excludes WhatsApp, taxes and other clients.

In Reservas open WhatsApp, review the monthly USD allowance and approve it.
Zero stops new paid calls. Each chat gets at most 12 calls per calendar month
in Buenos Aires. A single alert in the branch panel shows when the next
reservation would exceed the limit. Refresh to see recent use. The allowance
renews on the first day of each month without buying credit.

Each event reserves up to 4096 input and 64 output tokens before dispatch.
Valid usage replaces the reservation. Unknown usage, failures and timeouts
keep the full amount and discard the model answer. A retry cannot dispatch
that event again. The ledger stores keyed event and chat digests and amounts,
without question text, phone numbers or keys.

### Connect and test each branch

Migration 086 starts each number without approval, including existing
numbers. Arrange phone coverage before upgrading. Staff keep their phone
registration and answer there during setup. In Reservas open WhatsApp,
follow the connection step and refresh after each change. Canceling a
step does not unlink the phone. The service team handles eligibility,
official Meta pairing and callbacks. Resolve duplicate mappings in the
private number files before restarting. Never move a number to resolve
a duplicate without checking ownership.

Set TestNumber true on a rehearsal number. Set PrivacyNoticeChecked true
only after verifying the branch notice. The service team can mark a lost
connection with ConnectionOffline true and restart. Restore the same
mapping after recovery. The panel reports the last recorded step, not a
live provider probe. A new number, venue, chat key or test mode requires
another test. Keep at least one future service time and a table.

Use a controlled second phone with permission. Prepare a test and send
the private code within 15 minutes. Check the delivered reply, answer from
the business phone, then send hola from the second phone. Refresh after
each step. Only an administrator can approve a live number after the
staff echo and silence check. Pause stops new replies. A request already
sent to the provider may still arrive. Repeat the test to resume.

## One reservation notice

Only a guest who starts the conversation, sees the link notice and
confirms the slot with a name can create a link. The booking transaction
stores an encrypted recipient tied to that reservation and a keyed chat
identifier. Names never select a recipient. BAJA deletes links for that
chat at intake, even during a handoff. The minute cleanup removes links
90 days after the booking date at midnight in Buenos Aires. Staff cannot
use expired links between sweeps. Keep the chat key stable while links
exist. Include this retention rule in backup and recovery procedures.

After confirming or cancelling, open **Avisar al cliente** in Reservas.
Check the branch, Argentina date and time, party size and decision. Only
**Aprobar y enviar por WhatsApp** sends the reviewed text. Refresh to
check delivery separately. If delivery is uncertain, check the phone.
A second approval cannot repeat that decision.

[Meta policy](https://business.whatsapp.com/policy) limits free-form
replies to the 24 hours after the last customer message.
[Meta pricing](https://whatsappbusiness.com/products/platform-pricing/)
lists service replies as free. Check both before activation. Gomar stops
ten seconds early and never sends a paid message or a template for a
decision. If blocked, ask the guest to message first. Without a link,
answer on the phone after checking the conversation.
