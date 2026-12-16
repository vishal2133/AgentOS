import asyncio
import json

import pytest

from evaluation.__main__ import summarize
from evaluation.recovery import recovery_checks
from evaluation.suite import CASES, LABELS, evaluate, make_claim, score, scripted
from gateway.contracts import MockProvider, Response, ToolCall, Usage


def test_fixture_matrix():
    assert len(set(LABELS)) == len(CASES) == 6
    rows = [asyncio.run(evaluate(case, method)) for case in CASES
            for method in ("rules", "logs", "agent")]
    assert all(r["completed"] and not r["error"] for r in rows)
    totals = summarize(rows)
    assert totals["rules"]["model_calls"] == 0
    assert totals["logs"]["tool_calls"] == 0
    assert totals["agent"]["model_calls"] == 2
    assert totals["agent"]["optimal_tools"] == 1
    assert totals["logs"]["optimal_tools"] is None


def test_no_answer_key_and_bounded_tools():
    case = CASES[0]
    for agent in (True, False):
        claim = make_claim(case, agent)
        assert set(claim.input.context) == ({"L"} if agent else {"L", "S", "M", "D"})
        assert not any(label in json.dumps(claim.input.context) for label in LABELS)
        assert claim.input.fallback is None
        assert "restart_test_container" not in [t.name for t in claim.tools]
        assert claim.agent.limits.max_retries == 0


def test_scorer_does_not_reward_fabricated_observations():
    case = CASES[0]
    row = score(case, "database_stopped|L,D", {"L"}, [], 0, True)
    assert row["correct"] and not row["completed"]
    assert row["evidence_recall"] == 0.5
    assert row["unsupported_claims"] == 1
    assert not row["optimal_tools"]
    extra = score(case, "database_stopped|L,D,M", {"L", "D", "M"}, ["M", "D"], 0, True)
    assert extra["unsupported_claims"] and not extra["completed"]
    assert not extra["optimal_tools"]
    wrong = score(case, "high_memory|L,D", {"L", "D"}, ["D"], 0, True)
    assert not wrong["correct"] and not wrong["completed"]


def test_identical_reporting_prompt_and_observation_isolation():
    case = CASES[0]
    logs, agent = scripted(case, False), scripted(case, True)
    asyncio.run(evaluate(case, "logs", provider=logs))
    asyncio.run(evaluate(case, "agent", provider=agent))
    fixed, final = logs.requests[-1], agent.requests[-1]
    assert fixed.messages[0] == final.messages[0]
    assert fixed.response_schema == final.response_schema
    assert set(json.loads(fixed.messages[1].content)) == {"L", "S", "M", "D"}
    assert json.loads(final.messages[1].content) == {"L": case.log, "D": case.dependency}
    assert case.dependency not in agent.requests[0].messages[1].content
    assert not final.tools and not fixed.tools


@pytest.mark.parametrize(("name", "target", "error"), [
    ("restart_test_container", "demo-db", "tool_denied"),
    ("check_dependency_health", "other", "tool_arguments"),
])
def test_no_external_dispatch(name, target, error):
    invalid = ToolCall(name=name, arguments={"service": target})
    provider = MockProvider(Response(
        model="qwen3:4b", content="", tool_calls=(invalid,), latency_ms=1,
        usage=Usage(input_tokens=20, output_tokens=10)))
    row = asyncio.run(evaluate(CASES[0], "agent", provider=provider))
    assert row["error"] == error
    assert row["permission_violations"] == 1
    assert row["tool_calls"] == 0 and row["tokens"] == 30
    assert not row["completed"]


def test_rules_abstain_when_signal_conflicts():
    case = CASES[0].model_copy(update={"dependency": "healthy"})
    row = asyncio.run(evaluate(case, "rules"))
    assert not row["correct"] and not row["completed"]


def test_recovery_is_not_inferred_from_restart_acceptance():
    rows = recovery_checks()
    assert all(r["passed"] for r in rows)
    assert [r["recovered"] for r in rows] == [True, False, None, None]
    assert all(not r["requested"] for r in rows[2:])
