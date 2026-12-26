import asyncio
import json
from uuid import uuid4

import pytest

from gateway.contracts import (
    ErrorKind, MockProvider, ProviderError, Response, ToolCall, Usage,
)
from gateway.engine import Engine
from gateway.workers import Claim, RunFailed


def claim(**limits):
    date = "2026-12-01T00:00:00Z"
    return Claim.model_validate_json(json.dumps({
        "job": {"id": str(uuid4()), "run_id": str(uuid4()), "attempts": 1,
                "fencing_token": 1, "lease_until": date},
        "agent": {
            "id": str(uuid4()), "name": "demo", "instructions": "Summarize the incident.",
            "model_config": {"model": "qwen3:4b", "provider": "ollama"},
            "limits": {"max_iterations": 3, "max_tool_calls": 0, "max_retries": 1,
                       "timeout_seconds": 5, "token_budget": 8192, **limits},
            "created_at": date, "updated_at": date,
        },
        "input": {"task": "Inspect", "context": {"service": "payments"}},
    }))


def reply(action="final", **overrides):
    return Response(**{
        "model": "qwen3:4b", "content": json.dumps({"action": action, "answer": "payments"}),
        "usage": Usage(input_tokens=120, output_tokens=20), "latency_ms": 5, **overrides,
    })


def failure(provider, code, **limits):
    with pytest.raises(RunFailed) as caught:
        asyncio.run(Engine(provider)(claim(**limits)))
    assert caught.value.result["error"] == code
    return caught.value.result["usage"]


def test_revision_and_context():
    provider = MockProvider(reply("revise"), reply())
    result = asyncio.run(Engine(provider)(claim()))
    assert result["answer"] == "payments"
    assert result["usage"]["input_tokens"] == 240
    assert result["usage"]["output_tokens"] == 40
    first, second = provider.requests
    assert first.messages[0].role == "system" and "payments" in first.messages[1].content
    assert all(field not in first.messages[1].content for field in ("workflow", "instance", "fallback"))
    assert second.messages[:2] == first.messages and len(second.messages) == 4
    assert first.response_schema and not first.tools


@pytest.mark.parametrize("boundary", ["revision", "model_started"])
def test_resume_usage_and_messages(boundary):
    original = claim()
    steps = []

    async def save(kind, payload):
        steps.append(dict(sequence=len(steps)+1, kind=kind, payload=payload,
                          elapsed_ms=10, created_at="2026-12-01T00:00:00Z"))
        if kind == boundary:
            raise asyncio.CancelledError

    original._save = save
    with pytest.raises(asyncio.CancelledError):
        asyncio.run(Engine(MockProvider(reply("revise")))(original))
    snapshot = original.model_dump(mode="json", by_alias=True)
    restored = Claim.model_validate_json(json.dumps({**snapshot, "steps": steps}))
    provider = MockProvider(reply())
    usage = asyncio.run(Engine(provider)(restored))["usage"]
    assert usage["iterations"] == 2
    if boundary == "revision":
        assert provider.requests[0].messages[2].content == "payments"
        assert usage["input_tokens"] == 240
    else:
        assert usage["reserved_unknown_tokens"] > 0


def test_single_iteration():
    provider = MockProvider(reply("revise"))
    failure(provider, "iteration_limit", max_iterations=1)
    assert len(provider.requests) == 1


def test_preflight_and_reconciliation():
    provider = MockProvider()
    failure(provider, "token_budget", token_budget=50)
    assert not provider.requests
    provider = MockProvider(reply(usage=Usage(input_tokens=1000, output_tokens=1)))
    failure(provider, "token_budget", token_budget=1000)
    assert 0 < provider.requests[0].max_output_tokens < 768


def test_cumulative_limit():
    provider = MockProvider(reply("revise", usage=Usage(input_tokens=900, output_tokens=50)))
    failure(provider, "token_budget", token_budget=1100)
    assert len(provider.requests) == 1


@pytest.mark.parametrize("bad,code", [
    (reply(content="not json"), "invalid_response"),
    (reply(content='{"action":"final","answer":" "}'), "invalid_response"),
    (reply("execute"), "invalid_response"),
    (reply(finish_reason="length"), "truncated"),
    (reply(tool_calls=(ToolCall(name="unknown", arguments={}),)), "tools_disabled"),
    (ProviderError(ErrorKind.REJECTED), "rejected"),
    (ProviderError(ErrorKind.TRANSIENT), "transient"),
])
def test_stop_on_invalid_or_unavailable(bad, code):
    failure(MockProvider(bad), code, max_retries=0)


def test_retry_uses_shared_limits():
    provider = MockProvider(ProviderError(ErrorKind.TRANSIENT), reply())
    result = asyncio.run(Engine(provider)(claim()))
    assert result["usage"]["retries"] == 1
    assert result["usage"]["reserved_unknown_tokens"] > 0
    assert provider.requests[1].timeout_seconds < provider.requests[0].timeout_seconds
    failure(MockProvider(ProviderError(ErrorKind.RATE_LIMIT)), "rate_limit", max_iterations=1)


def test_deadline_and_cancellation():
    class Slow:
        async def chat(self, request):
            await asyncio.sleep(10)

    failure(Slow(), "timeout", timeout_seconds=1)

    async def cancel():
        task = asyncio.create_task(Engine(Slow())(claim()))
        await asyncio.sleep(0)
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task

    asyncio.run(cancel())

@pytest.mark.parametrize("bad,reason", [
    (reply(finish_reason="length"), "truncated"),
    (reply(content="not json"), "invalid_response"),
    (reply(content=json.dumps({"action":"final","answer":"x"*1700 + "\u20ac"*600})), "result_too_large"),
])
def test_repair_charges_usage_and_resumes_locally(bad, reason):
    original = claim()
    steps = []

    async def save(kind, payload):
        steps.append(dict(sequence=len(steps)+1, kind=kind, payload=payload,
                          elapsed_ms=10, created_at="2026-12-01T00:00:00Z"))
        if kind == "retry":
            raise asyncio.CancelledError

    original._save = save
    with pytest.raises(asyncio.CancelledError):
        asyncio.run(Engine(MockProvider(bad))(original))
    assert steps[-1]["payload"]["reason"] == reason
    resumed = Claim.model_validate_json(json.dumps({**original.model_dump(mode="json", by_alias=True), "steps": steps}))
    provider = MockProvider(reply())
    result = asyncio.run(Engine(provider)(resumed))
    assert "Start fresh" in provider.requests[0].messages[0].content
    assert result["usage"]["retries"] == 1
    assert result["usage"]["output_tokens"] == 40
    assert result["answer"] == "payments"
    failure(MockProvider(bad, bad), reason, max_retries=2)


def test_collaboration_isolation_synthesis_and_resume():
    from gateway.workers import Step
    c = claim()
    team = [{"name": name, "instructions": name, "budget":8192, "timeout":60,
             "sources":[{"name":"notes.md","location":"line 1","text":name+" private"}]}
            for name in ("Design","QA")]
    c = c.model_copy(update={"input": c.input.model_copy(update={"chat": True, "context":{"team":team}})})
    saved = []
    async def save(kind, payload):
        saved.append(Step(sequence=len(saved)+1, kind=kind, payload=payload, elapsed_ms=1, created_at=c.agent.created_at))
    c._save = save
    provider = MockProvider(reply(), reply(), reply())
    result = asyncio.run(Engine(provider)(c))
    assert result["usage"]["iterations"] == 3
    assert "Design private" in provider.requests[0].messages[-1].content
    assert "Design private" not in provider.requests[1].messages[-1].content
    final = provider.requests[-1].messages[-1].content
    assert "Design" in final and "QA" in final and "private" not in final
    resumed = MockProvider(reply())
    asyncio.run(Engine(resumed)(c.model_copy(update={"steps":tuple(saved[:4])})))
    assert resumed.requests[0].messages == provider.requests[-1].messages


def test_workflow_handoffs_and_recovery():
    from gateway.workers import Step
    c = claim()
    team = [{"name":name,"instructions":name,"timeout":45,"budget":8192}
            for name in ("Author","Reviewer")]
    c = c.model_copy(update={"input":c.input.model_copy(update={
        "chat":True, "context":{"team":team,"workflowID":"fixture"}})})
    saved = []
    async def save(kind, payload):
        saved.append(Step(sequence=len(saved)+1,kind=kind,payload=payload,
                          elapsed_ms=1,created_at=c.agent.created_at))
    c._save = save
    def stage(text):
        return reply(content=json.dumps({"action":"final","answer":text}))
    provider = MockProvider(stage("initial draft"),stage("proposed correction"),stage("finished"))
    result = asyncio.run(Engine(provider)(c))
    assert result["answer"] == "finished"
    assert json.loads(provider.requests[1].messages[-1].content)["draft"] == "initial draft"
    final = provider.requests[-1].messages[-1].content
    assert "initial draft" in final and "proposed correction" in final
    assert all(not request.tools for request in provider.requests)
    resumed = MockProvider(stage("finished"))
    assert asyncio.run(Engine(resumed)(c.model_copy(update={"steps":tuple(saved[:4])}))) == result
    assert resumed.requests[0].messages == provider.requests[-1].messages


def test_research_only_uses_selected_evidence():
    c = claim(max_tool_calls=2)
    context = {"web":[{"title":"Sample","publisher":"Press","kind":"Title only","text":""}],
               "history":[{"question":"secret","answer":"private"}]}
    c = c.model_copy(update={"input":c.input.model_copy(update={"chat":True,"context":context})})
    provider = MockProvider(reply(content=json.dumps({"action":"final","answer":"Example [W1] [W44]"})))
    result = asyncio.run(Engine(provider)(c))
    assert result["answer"] == "Example [W1] [?]"
    request = provider.requests[0]
    assert not request.tools and len(request.messages)==2
    assert "[W1] Press" in request.messages[-1].content
    assert "secret" not in str(request.messages)
