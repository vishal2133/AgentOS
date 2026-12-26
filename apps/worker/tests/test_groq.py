import asyncio
import json

import httpx
import pytest

from gateway.contracts import ErrorKind, MockProvider, ProviderError
from gateway.engine import Engine
from gateway.groq import GroqProvider, MODEL, URL
from gateway.workers import RunFailed
from gateway.workers import Claim
from tests.test_engine import claim, reply


def opted(**limits):
    run = claim(**limits)
    return run.model_copy(update={"input": run.input.model_copy(update={"fallback": "groq"})})


def test_opted_retry_uses_bounded_json_request():
    def respond(request):
        assert str(request.url) == URL
        assert request.headers["authorization"] == "Bearer fake"
        data = json.loads(request.content)
        assert data["model"] == MODEL and data["max_completion_tokens"] <= 768
        assert data["model"] == "openai/gpt-oss-20b"
        assert data["reasoning_effort"] == "low" and data["include_reasoning"] is False
        assert data["response_format"] == {"type": "json_object"}
        assert "tools" not in data and "fallback" not in data["messages"][1]["content"]
        assert [m["role"] for m in data["messages"]] == ["system", "user"]
        return httpx.Response(200, json={
            "model": MODEL, "choices": [{"finish_reason": "stop",
            "message": {"role": "assistant", "content": reply().content}}],
            "usage": {"prompt_tokens": 24, "completion_tokens": 9},
        })

    hosted = GroqProvider("fake", transport=httpx.MockTransport(respond))
    local = MockProvider(ProviderError(ErrorKind.RATE_LIMIT))
    result = asyncio.run(Engine(local, fallback=hosted)(opted()))
    assert result["answer"] == "payments"
    usage = result["usage"]
    assert usage["iterations"] == 2 and usage["retries"] == 1
    assert usage["reserved_unknown_tokens"] > 0 and usage["input_tokens"] == 24


@pytest.mark.parametrize("status,kind", [(429, "rate_limit"), (503, "transient"),
                                         (401, "rejected"), (307, "rejected"),
                                         (200, "invalid_response")])
def test_hosted_failure_is_terminal(status, kind):
    sent = []

    def respond(request):
        sent.append(request)
        return httpx.Response(status, content=b"private response",
                              headers={"Location": "https://example.invalid/"})

    hosted = GroqProvider("fake", transport=httpx.MockTransport(respond))
    with pytest.raises(RunFailed) as failure:
        asyncio.run(Engine(MockProvider(ProviderError(ErrorKind.TRANSIENT)),
                           fallback=hosted)(opted(max_retries=3)))
    assert len(sent) == 1
    assert failure.value.result["error"] == kind
    assert "private" not in str(failure.value.result)


@pytest.mark.parametrize("kind", [ErrorKind.REJECTED, ErrorKind.INVALID_RESPONSE,
                                  ErrorKind.UNSUPPORTED, ErrorKind.TIMEOUT])
def test_no_fallback_on_ineligible_error(kind):
    hosted = MockProvider()
    with pytest.raises(RunFailed):
        asyncio.run(Engine(MockProvider(ProviderError(kind)), fallback=hosted)(opted()))
    assert not hosted.requests


def test_configuration_alone_never_sends_data():
    for run in (claim(), opted(max_tool_calls=1)):
        local = MockProvider(ProviderError(ErrorKind.TRANSIENT), reply())
        hosted = MockProvider()
        asyncio.run(Engine(local, fallback=hosted)(run))
        assert not hosted.requests
    local = MockProvider(ProviderError(ErrorKind.TRANSIENT), reply())
    asyncio.run(Engine(local)(opted()))
    assert len(local.requests) == 2


def test_fallback_obeys_budget():
    for run in (opted(max_retries=0), opted(max_iterations=1), opted(token_budget=1500)):
        hosted = MockProvider()
        with pytest.raises(RunFailed):
            asyncio.run(Engine(MockProvider(ProviderError(ErrorKind.TRANSIENT)), fallback=hosted)(run))
        assert not hosted.requests


def test_interrupted_hosted_call_cannot_repeat():
    run = opted()
    usage = dict(iterations=1, retries=0, input_tokens=0, output_tokens=0,
                 tool_calls=0, reserved_unknown_tokens=1200)
    steps = []
    for kind, payload in [
        ("model_started", {"usage": usage, "provider": "ollama"}),
        ("retry", {"usage": dict(usage, retries=1), "reason": "transient"}),
        ("model_started", {"usage": dict(usage, iterations=2, retries=1,
                                         reserved_unknown_tokens=2400), "provider": "groq"}),
    ]:
        steps.append(dict(sequence=len(steps) + 1, kind=kind, payload=payload,
                          elapsed_ms=20, created_at="2026-12-01T00:00:00Z"))
    snapshot = run.model_dump(mode="json", by_alias=True)
    restored = Claim.model_validate_json(json.dumps({**snapshot, "steps": steps}))
    hosted = MockProvider()
    result = asyncio.run(Engine(MockProvider(reply()), fallback=hosted)(restored))
    assert not hosted.requests
    assert result["usage"]["reserved_unknown_tokens"] == 2400
