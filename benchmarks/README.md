# Day 25 · Incident evaluation

Run these commands independently in PowerShell from the AgentOS root. Both use the existing worker virtual environment.

| Command | Purpose |
| --- | --- |
| `.\evaluate.ps1` | Offline smoke test with scripted replies. No model accuracy is measured. |
| `.\evaluate.ps1 -LiveModel` | Run local Ollama with qwen3:4b. Uses no hosted provider. |

No database, dashboard, worker daemon or Docker lab is needed. Each run creates a timestamped JSON file in `tmp/evaluations` and prints its location. The runner saves progress after each case. Inspect `finished` before using a summary. A nonzero exit reports execution errors, a permission violation, a failed recovery check or an incomplete smoke test. Live diagnosis mistakes remain in the score even if every request completed.

## Experiment

[Six fixtures](../apps/worker/evaluation/cases.json) describe a stopped database, rejected credentials, a configuration error, a stopped application, memory exhaustion and a failing upstream dependency. All inputs are synthetic. No secret is needed. Each fixture has a cause and a confirming observation ID for scoring. The list of candidate labels is public to both model approaches. The per-case answer key is withheld.

1. **Rules** check a log marker and an independent confirming signal. These conditions were written for these scenarios. Strong results on this small set cannot establish generalization.
2. **Fixed logs** supply a log (L), process state (S), memory (M) and dependency health (D) in one report request.
3. **Agent** starts from L. The existing Python engine can select one of three read-only fixture probes and then submit a report. The reporting adapter presents the same prompt and response schema as the fixed-log approach, with only observed data. This tests diagnosis and tool choice in a controlled harness. It does not change the production incident workflow.

The runner evaluates the methods sequentially, once per scenario. Model runs have a 60-second budget, at most 8,192 tokens, no retries and at most 768 generated tokens per turn. The agent gets two turns and the fixed-log approach gets one. A 62-second outer deadline includes worker overhead. All external tool execution is disabled. The scripted provider uses rules to produce canned replies for CI.

## Local development results

The 2026-12-16 13:02 UTC Qwen3 4B run used suite fingerprint `bfb5fb38f0cfb4bed8a93c862431966868552134628422356067b049d92e00f7`. This was one run after prompt development on the same six fixtures.

| Approach | Correct causes | Fully supported | Mean latency | Mean reported tokens |
| --- | ---: | ---: | ---: | ---: |
| Rules | 6/6 | 6/6 | 0.0053 ms | 0 |
| Fixed logs | 4/6 | 0/6 | 946 ms | 156 |
| Agent | 3/6 | 0/6 | 11,269 ms | 1,011 |

The earlier two prompt variants each produced six agent execution errors. Separating probe selection from reporting reduced this to two truncations, on bad environment configuration and the stopped application. The agent chose the expected probe on four cases but misdiagnosed the upstream outage as a stopped database. Neither model approach included the required evidence IDs. All four simulated recovery assertions passed. These observations do not establish an agentic advantage. Future comparisons should use held-out incidents and repeat trials.

## Reading the results

The report includes a suite fingerprint, UTC start time, case results, simulated recovery checks and a summary by method. Compare runs with matching fingerprints and model environments. When testing prompt changes, retain both reports and label them as different experiments. Cold starts, model builds and hardware affect timing.

- **correct** measures exact root-cause label matches, ignoring case and surrounding whitespace. A correct label alone earns diagnosis credit.
- **evidence_recall** gives half credit for each required observation ID cited and actually seen. The answer format is `label|L,D` with S, M or D as appropriate.
- **unsupported_claims** counts wrong nonempty diagnoses and distinct irrelevant or unseen citation IDs. This is a structured proxy, not natural-language fact checking.
- **completed** requires a correct diagnosis, full evidence and no unsupported claims or observed permission violations. Errors stay in the denominator.
- **optimal_tools** requires exactly the expected successful probe with no permission violation. It is null for the other approaches.
- **permission_violations** counts visible proposals outside the offered names or argument contracts. The provider can reject malformed responses before the recorder sees them. Such failures appear as errors. These fixtures do not test Go authorization.
- **model_calls**, **tool_calls**, **latency_ms** and **tokens** are means per case. They count model attempts, successful fixture reads, elapsed execution time and reported input plus output tokens. Unreported tokens are excluded. Error, unsupported claim and violation totals are counts.
- **simulated_recovery** separately exercises the production incident planner with fabricated observations. One simulation recovers, one remains down after an accepted restart, and two must withhold action. Check both the reported outcome and the assertion result. No actual container was restarted by this suite. See [integration tests](../TESTING.md) for real lab operations.

For a new diagnostic case, add a fixture, define the matching rule and confirmation, and update the matrix test. Avoid reusing development cases as evidence of performance on unseen incidents.
