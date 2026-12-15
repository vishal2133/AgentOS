# Product Requirements Document

## Objective

Build a single-user, self-hosted platform that lets applications submit and observe governed AI-agent executions through a unified API.

## MVP outcome

An authenticated client can submit a DevOps investigation run. A persistent worker executes a bounded agent loop using registered tools, the deterministic policy layer authorizes every tool action, sensitive remediation requires human approval, and the system preserves execution and audit history.

## Non-goals for v1.0

- Multi-tenant SaaS, billing, Kubernetes, Kafka, arbitrary shell execution, unrestricted computer control, and advanced semantic memory.

## Quality requirements

- Deny-by-default authorization and explicit approvals for sensitive actions.
- Durable jobs, bounded retry behavior, crash recovery, and idempotent submission where applicable.
- Deterministic test coverage with a mock model provider.
