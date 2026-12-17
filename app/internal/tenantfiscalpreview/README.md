# Tenant fiscal invoice fixture

The saved-check follow-up history, WSFE preview and outbox, and fiscal
controller simulator are separate fixtures. The live POS calls none of
them. The fixtures have no shared guard against sending the same sale
through WSFE and a controller.

## Follow-up history fixture

Each fictional sequence uses the same business, outlet and saved-check ID
throughout. The history is in memory and uses the stable check ID even
when a table number is reused.

| Fictional sequence | After the first event | After the second event and a later sale link |
| --- | --- | --- |
| Service completes before any tender | `ServiceCompletedWitness` sets `ReviewPending` with no sale ID. | A tender witness leaves the review pending with no sale ID. Linking a sale records its ID and leaves the review pending. |
| Staff attest to partial tender before service completes | `ActualTenderWitness` sets `ReviewPending` with no sale ID. | A completion witness leaves the review pending with no sale ID. Linking a sale records its ID and leaves the review pending. |

The partial tender example records only the staff witness. The fixture has
no amount, balance, or payment verification. `NoWitness` means the fixture
has seen no evidence. `ReviewPending` records evidence for follow-up.
Neither state determines tax status or when issuance is required. Neither
sequence creates a sale or enqueues an issue request.

Replaying an event with the same ID and contents leaves history unchanged.
Reusing the ID with different contents fails without changing history. A
tender correction preserves the original witness and pending review. A sale
link may arrive first and only supplies a sale ID.
[Follow-up event-order test](followup_test.go#L41)

## WSFE preview and outbox tests

The preview takes an online synthetic sale explicitly marked fiscal due
for the configured business and outlet, with an opaque synthetic issuer
alias. It uses a fixed document class, consumer profile and amount ceiling.
The retry test drops a fake submit reply and recovers the exact fake
authorization by looking up the same attempt after one submit.
`NotFound` leaves the attempt unknown.
[Preview retry test](preview_test.go#L193)

The opt-in outbox installs its own schema in a fresh `gomar_qa_*` database
outside app migrations and startup.
The offline QA script runs its race test in an isolated network namespace
with a disposable PostgreSQL cluster listening only on a private Unix
socket. The provider is an in-process fake.
[Outbox test](outbox_test.go#L15) ·
[Offline QA script](../../../scripts/qa-tenant-fiscal-outbox.sh)

The fixture freezes an outlet sale per confirmation. Enqueue replays return
the same intent. A database claim reserves one number for one synthetic
issuer and point of sale. After a lost reply, lookup can recover the
persisted attempt after its lease expires. `NotFound` leaves the number
blocked. Only matching authorization advances the channel to the next
number. A second database client can read the persisted attempt without
obtaining another dispatch claim. The fixture has no worker, provider
transport, or runtime caller.

## Hasar controller simulator tests

The controller tests use an in-process fake device with no network or
hardware I/O. Exact replay returns the original simulated document. A
lost response blocks further sends on that device. Read-only
reconciliation can recover the matching document. Only conclusive evidence
that the exact request was never issued permits an explicit retry. The
restart test reopens the local journal against the same fake device.
[Controller tests](../../../internal/fiscalcontroller/controller_test.go) ·
[Journal restart test](../../../internal/fiscalcontroller/journal_test.go#L36)

## Caja prebill and MCP

Keep the non-fiscal prebill in the native Caja print path with its printed
strings `DOCUMENTO NO VÁLIDO COMO FACTURA` and `No acredita pago.`. Printing
an open check, recording tender legs, and finalizing a POS sale each leave
any required fiscal issuance outstanding. Chrome QA checks both strings in
the rendered PDF and verifies zero sale writes. The controller test rejects
`table_check` before device I/O.
[Prebill QA](../../../scripts/qa/pos_prebill_checks.py) ·
[Controller validation](../../../internal/fiscalcontroller/controller_test.go#L21)

`gomar_read_pos_table_check` exposes scoped POS check and tender-review
status. Its `ready_for_review` value concerns POS finalization only.
The offline `IssueCheck` integration test uses a confirmed preview and
migration 088 to exercise recovery without installing the fixture outbox.
[Current MCP coverage](../../MCP-COVERAGE.md#finalize-a-covered-saved-table-check)

The [saved-check status](../../FISCAL.md) exposes the same evidence-backed pending,
issued, or needs-reconciliation status through MCP under the same grants,
flags, business and outlet scope. Approval, issuance and any retry that can
issue require an authorized native handoff that rechecks permissions.
Opening the handoff must have no side effects. Test the packaged MCP
workflow for allowed access, missing permissions, and a different business
or outlet. Denied calls must leave state unchanged and disclose no
protected data.

## Before live issuance

Keep live issuance off. The business's accountant must confirm the issuing
method, point of sale, timing for both event orders, contingency, approvals
and reporting. A controller pilot also needs an authorized technician to
verify the actual unit, firmware, supported document types and recovery
behavior. Hasar SMH/PT-250F 02.00 is a candidate for that check.
[Hardware pilot prerequisites](../../../internal/fiscalcontroller/README.md#hardware-pilot-prerequisites)

A live integration also needs an authorized source of completion and tender
evidence, current server-side grants and issuer configuration, and a
persisted sale snapshot tied to native confirmation. It needs durable
numbering and reconciliation per environment, issuer, point of sale and
document type, plus a sale-level guard against issuing through both methods.
Turnate subscription billing uses a separate issuer and repository.
