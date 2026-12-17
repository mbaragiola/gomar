# Frontend npm advisory fixes — local QA on mariano-dell

Commit: 21ca8e858b98a38b8464c3edd81f21eb8caa5097

- npm audit (frontend): 0 vulnerabilities after the bumps.
- Frontend lint, typecheck, Vitest (39 files, 472 tests) and production build passed.
- Go: build-app.sh, go vet, go test ./... (root and app), packaged MCP tests passed.
- PostgreSQL gate scripts/qa-postgres.sh: 123/123 cases passed.
- scripts/qa-mcp-stock-journey.sh --with-local-checks: PASS (packaged MCP session, Chrome review, denials, revocation, stock readback).
- scripts/qa-staff-runtime.sh: PASS on desktop and mobile Chromium (sign-in, dashboard/Caja, modules, denials).

Screenshots: the sign-in page served by gomar-server built from this commit, on a disposable synthetic PostgreSQL database, desktop 1280x900 and phone 390x844.

![desktop](desktop-signin.png)

![phone](phone-signin.png)
