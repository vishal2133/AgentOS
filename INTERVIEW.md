# Interview Notes

## Day 11 questions

- Why enforce the tool budget in Go as well as Python?
- Why check both submission-time and current permissions?
- What happens when a policy is revoked after a worker claims a job?
- Which database lock prevents concurrent calls from exceeding the limit?
- Why would an external restart need a different transaction design?
- How do you distinguish a model claim from a verified observation?

Study topics — function calling, JSON Schema, capability registries, allowlists, authorization boundaries, time-of-check to time-of-use races, transaction isolation, prompt injection, tool provenance.

## Day 10 questions

- How does a provider request differ from a complete agent run?
- Why do retries count toward the iteration limit?
- How do you account for a failed call with unknown token usage?
- How do you distinguish a truncated response from a complete answer?
- Why is permission to see an answer separate from permission to see a run status?
- How would you resume a partially executed loop without repeating an external action?

Study topics — state machines, structured decoding, context management, token reservations, deadline propagation, bounded retries, cancellation, capability isolation.

[Copyable bank of 140 questions and study topics for Days 1–8](INTERVIEW_DAYS_01_08.txt)

**What if the API crashes after committing but before sending 202?** The database already contains the run and its job. Retrying with the same owner, key and input retrieves that run. Without a key, a second submission can create duplicate work. This guarantee covers submission only.

## Week 1 review

**How did you test the Go/Python boundary?** An authenticated Go handler reads a synthetic PostgreSQL record. Its JSON passes to a separate Python process, which validates the fields and builds a mock model request. This catches serialization drift. Queue delivery still needs a separate test.

**Why snapshot an agent at submission?** If a user edits its instructions while a job waits, the original request should remain reproducible. Snapshot the configuration while checking current permissions again before sensitive operations.

**Why can a model propose a tool but never authorize it?** Model input can contain untrusted logs. Go must check the caller, arguments, target and approval independently before any action.
