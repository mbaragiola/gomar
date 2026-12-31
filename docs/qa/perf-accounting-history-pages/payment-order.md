# Supplier payment ordering

Measured the complete browser payment query from `listPayments` before and
after migration 089 with `EXPLAIN (ANALYZE, BUFFERS)` on disposable PostgreSQL
16.15 on Rocky Linux. The synthetic business had two outlets, 25 suppliers,
80,000 posted payments with one allocation and invoice each, and 20,000
drafts. Ten percent of the allocations crossed outlet boundaries.
Timestamps were interleaved across IDs. We ran `ANALYZE` before measuring.

| Grants | Offset | Before (ms) | After (ms) | Payment rows scanned after |
| --- | ---: | ---: | ---: | ---: |
| Both outlets | 0 | 268.724 | 1.200 | 50 |
| One outlet | 0 | 189.666 | 1.631 | 96 |
| One outlet | 1,000 | 199.919 | 24.022 | 2,018 |

Each query requested 50 rows. The first line reports the median of three
warm runs after one warmup. The other two are individual runs. The old
plans scanned all 100,000 payments and spilled sorts to disk. The new plans
used `ap_payments_chronology` in index order. Full result rows matched in
all six executions. Visibility checks and larger offsets still require
scanning past some payments.

The index occupied 4,872 KiB and took about 694 ms to build locally.
The transactional build blocks payment writes until commit. Rehearse with
representative data and budget for the lock before deployment. Existing
timestamp text and the previous index remain intact.

`TestPostgresPaymentChronologyUpgrade` exercises the upgrade with equal
instants, offsets, 100 ns differences, legacy dates and hidden payments.
`TestPostgresPayableCrossOutletSettlement` also checks the page after an
invoice outlet grant is revoked. MCP retains its separate outlet checks and
ID cursor.
