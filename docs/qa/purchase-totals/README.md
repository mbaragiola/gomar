# Purchase totals on Fedora

The local run on 3846931 passed 492 frontend tests, lint, the frontend build,
both Go suites, the packaged MCP tests and all 124 isolated PostgreSQL cases.

Run `bash scripts/qa-postgres.sh` from a clean checkout after installing
the pinned frontend dependencies. The case
`TestPostgresMCPAccountingReadsScopeAndProjection` checks the HTTP response
against the same fixture as MCP. On 2026-11-01 the selected outlet has 32 ARS
documents totaling -999999999992.24 and one USD credit for -1.25. A deleted
document and another branch stay out. On 2027-01-01 the result has zero
documents and an empty array.

Run `go -C app test -count=1 ./cmd/gomar-mcp` to check the allowed read,
the two denials for another outlet and entity, and the unsupported status
filter. Neither the response format nor the browser controls changed.
