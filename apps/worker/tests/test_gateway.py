import asyncio
import json

import httpx
import pytest
from pydantic import ValidationError

from gateway.contracts import (
    ErrorKind, Message, MockProvider, ProviderError, Request, Response, Tool, Usage,
)
from gateway.ollama import OllamaProvider
from gateway.smoke import check


def request(**options):
    return Request(messages=(Message(role="user", content="Check payments"),), **options)


def reply(**changes):
    return {
        "model": "qwen3:4b", "done": True, "done_reason": "stop",
        "message": {"role": "assistant", "content": "OK"},
        "prompt_eval_count": 11, "eval_count": 2, **changes,
    }


def run(handler, **options):
    provider = OllamaProvider(transport=httpx.MockTransport(handler))
    return asyncio.run(provider.chat(request(**options)))


def test_text_and_usage():
    def handler(req):
        assert str(req.url) == "http://127.0.0.1:11434/api/chat"
        body = json.loads(req.content)
        assert body["messages"] == [{"role": "user", "content": "Check payments"}]
        assert body["options"]["num_predict"] == 64
        assert not body["stream"] and not body["think"]
        assert "tools" not in body
        return httpx.Response(200, json=reply())

    result = run(handler, max_output_tokens=64)
    assert result.content == "OK" and result.usage.total == 13
    assert result.latency_ms >= 0 and result.tool_calls == ()


def test_proposal():
    def handler(req):
        assert json.loads(req.content)["tools"][0]["function"]["name"] == "check_health"
        message = {"role": "assistant", "content": "", "tool_calls": [{
            "function": {"name": "check_health", "arguments": {"service": "payments"}, "index": 0}
        }]}
        return httpx.Response(200, json=reply(message=message))

    asyncio.run(check(OllamaProvider(transport=httpx.MockTransport(handler))))


@pytest.mark.parametrize("changes", [
    {"done": False}, {"model": "different"}, {"eval_count": 900},
    {"prompt_eval_count": -1}, {"eval_count": "2"},
    {"message": {"role": "assistant", "content": ""}},
    {"message": {"role": "assistant", "content": "", "tool_calls": [
        {"function": {"name": "unlisted", "arguments": {}}}
    ]}},
    {"message": {"role": "assistant", "content": "", "tool_calls": [
        {"function": {"name": "read", "arguments": "bad"}}
    ]}},
])
def test_malformed(changes):
    with pytest.raises(ProviderError) as caught:
        run(lambda _: httpx.Response(200, json=reply(**changes)),
            tools=(Tool(name="read", description="read", parameters={}),))
    assert caught.value.kind == ErrorKind.INVALID_RESPONSE


@pytest.mark.parametrize("status, expected", [
    (429, "rate_limit"), (503, "transient"), (404, "unsupported"),
    (400, "rejected"), (307, "rejected"), (408, "timeout"),
])
def test_status(status, expected):
    calls = []

    def handler(req):
        calls.append(req)
        return httpx.Response(status, text="private", headers={"Location": "https://example.org"})

    with pytest.raises(ProviderError) as caught:
        run(handler)
    assert len(calls) == 1 and caught.value.kind == expected
    assert caught.value.status == status and "private" not in str(caught.value)


def test_deadline():
    async def slow(_):
        await asyncio.sleep(1)
        raise AssertionError("deadline missed")

    with pytest.raises(ProviderError) as caught:
        run(slow, timeout_seconds=0.02)
    assert caught.value.kind == ErrorKind.TIMEOUT


def test_truncation():
    result = run(lambda _: httpx.Response(200, json=reply(done_reason="length")))
    assert result.finish_reason == "length"


def test_model_allowlist():
    with pytest.raises(ProviderError) as caught:
        run(lambda _: pytest.fail("unexpected network call"), model="cloud")
    assert caught.value.kind == ErrorKind.UNSUPPORTED


@pytest.mark.parametrize("options", [{"max_output_tokens": 0}, {"timeout_seconds": 181}])
def test_bounds(options):
    with pytest.raises(ValidationError):
        request(**options)


def test_scripted_mock():
    result = Response(model="mock", content="ready", usage=Usage(input_tokens=3, output_tokens=1),
                      latency_ms=0)
    provider = MockProvider(result, ProviderError(ErrorKind.TRANSIENT))
    req = request()
    assert asyncio.run(provider.chat(req)) == result
    with pytest.raises(ProviderError):
        asyncio.run(provider.chat(req))
    assert provider.requests == [req, req]
