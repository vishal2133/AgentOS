# AgentOS Contributor Instructions

## Architecture boundaries

- Go owns public API, authentication, authorization, approvals, jobs, and audit events.
- Python owns agent execution and model-provider integration.
- PostgreSQL is the authoritative persistent state.
- All external tool actions require schema validation and deterministic authorization.

## Engineering rules

- Keep the API, worker and dashboard in this monorepo. Push only when Vishal explicitly requests a push.

- Make focused changes; do not introduce dependencies or change architecture without documenting the reason.
- Never commit credentials, local model data, generated runtime data, or secrets.
- Prefer tests using deterministic mock providers.
- Do not add arbitrary shell or computer-control tools.
- Preserve failure evidence and use explicit bounds for retries, agent iterations, timeouts, and budgets.
