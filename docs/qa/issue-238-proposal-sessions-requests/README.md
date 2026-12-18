# Proposal sessions in Chrome

Playwright recorded these proposal API requests against local PostgreSQL
with synthetic data and the packaged MCP server. Both pending proposals
have ID 1 and open separate previews by action.

| Panel operation | Chrome requests |
| --- | --- |
| Open | 1 GET for proposal-sessions |
| Refresh | 1 GET for proposal-sessions |
| Revoke | 1 DELETE for the selected session, then 1 GET for proposal-sessions |

No per-action list requests appeared. The panel fetches a preview only
when the operator selects a proposal. Vitest also checks the empty panel
with all 22 actions available.

![QA Centro after refreshing two pending proposals](panel.png)

Run the request assertions with
`bash scripts/qa-mcp-stock-journey.sh --with-bookings-wiki --with-purchases --with-barcode`.
