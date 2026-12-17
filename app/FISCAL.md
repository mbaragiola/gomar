# Fiscal documents for saved checks

Live issuance is disabled. This is an implementation checklist, not a tax
determination. Continue the business's approved external issuance and reporting
process. Gomar neither queries nor infers what was issued outside Gomar.

In Caja, consult a saved table under **Cuentas guardadas de mesa**. The
[scoped MCP read](MCP-COVERAGE.md#save-and-reopen-an-untendered-table-check)
returns the same status. The active check is identified by its immutable UUID
in its business and outlet. A linked POS sale retains that identity. Reusing a
table starts a different history. Finalization frees the slot and ends the
active lookup. There is no historical fiscal search in this version.

| Status | Evidence in Gomar |
| --- | --- |
| pending | No attempt recorded. Includes pre-upgrade checks. This says nothing about when issuance is due. |
| needs_reconciliation | A number was reserved without a verified authorization. Stop and verify the exact document. |
| issued | An exact approved reply supplied a validated authorization code and expiry. Only fictional tests can exercise this path today. |

Service completion, printing the non-fiscal prebill, partial or full payment
and POS finalization never issue a document. No browser or MCP action can
approve, dispatch, retry or reconcile. Any future sensitive action needs a
separate authorized native confirmation with fresh scope and grants.

## ARCA electronic invoicing (preferred)

- Mariano and the accountant must confirm issuer CUIT, outlet mapping,
  web-services-enabled point of sale number, document classes, recipient
  and tax data, and timing at payment or table close. Cover completion before
  tender, deposits, partial payments and corrections explicitly.
- Follow [ARCA's WSFEv1 documentation](https://www.arca.gob.ar/ws/documentacion/ws-factura-electronica.asp).
  Arrange service authorization, protected certificate and private key,
  renewal and revocation. Separate homologation and production credentials,
  endpoints and numbering. Verify homologation before production approval.
- Reconcile sequential numbering per environment, issuer, point and class.
  Validate the full authorized voucher, CAE and expiry, retain evidence,
  deliver the required representation and QR, and agree with the accountant
  on sales/VAT records, applicable filings, corrections and reporting deadlines.
- Agree on an approved contingency for outages, responsible staff and
  recovery reporting. An unknown outcome or missing lookup never permits
  another submission or switching to a controller. Confirm the accountant's
  sign-off and Mariano's explicit enablement before any live rollout.

The reserved server flag `-enable-live-fiscal` defaults off. Even with
`GOMAR_ARCA_POINT_OF_SALE`, `GOMAR_ARCA_CUIT`, `GOMAR_ARCA_CERT_REF` and
`GOMAR_ARCA_KEY_REF` present, startup refuses activation. No credentials are
loaded and no transport is installed. Do not supply real values for tests.

## Hasar (future placeholder)

No adapter is implemented. Before implementing the issuer interface, confirm
the exact homologated model, firmware and supported documents with an
authorized technician. Verify taxpayer registration, assigned point of sale,
activation, daily closures, audit exports, required periodic submissions,
retention, contingency and decommissioning with the accountant. Confirm
the reporting calendar and responsible operator under the applicable rules.
See the [controller checklist and ARCA references](../internal/fiscalcontroller/README.md#hardware-pilot-prerequisites).
Test read-only recovery and enforce the same check reservation across methods.

## Offline evidence and upgrades

Migration 088 adds two append-only tables. Apply with `-init` and verify
with `-check`. Restore the complete database including both tables and the
migration ledger with matching private state. To rehearse rollback before
operations resume, restore the pre-upgrade snapshot with its matching binary.
Never discard later attempts or restore stale evidence to retry a document.

The synthetic adapter uses the preview's confirmed fixture and a supplied
reserved number. A committed reservation precedes the only submission.
After interruption, only lookup of that same key can recover a matching
approval. The separate fixture outbox is not a production allocator.
Production needs durable channel sequencing, full payload validation,
authorized reconciliation and independent approval of the workflow.
