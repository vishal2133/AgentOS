import asyncio
import json

import httpx
import pytest

from gateway.contracts import MockProvider, ToolCall
from gateway.engine import Engine
from gateway.ollama import OllamaProvider
from gateway.workers import RegisteredTool, RunFailed
from tests.test_engine import claim, reply


def granted():
    tool = RegisteredTool(name="check_health", version=1, enabled=True,
                          description="Read health", parameters={"type": "object"})
    return claim(max_tool_calls=1).model_copy(update={"tools": (tool,)})


CALL = ToolCall(name="check_health", arguments={"service": "agentos-db"})


@pytest.mark.parametrize("calls,code", [
    ((CALL, CALL), "tool_limit"),
    ((ToolCall(name="unknown", arguments={}),), "tool_denied"),
])
def test_reject_before_dispatch(calls, code):
    provider = MockProvider(reply(tool_calls=calls))
    with pytest.raises(RunFailed) as failure:
        asyncio.run(Engine(provider)(granted()))
    assert failure.value.result["error"] == code
    assert failure.value.result["usage"]["tool_calls"] == 0


def test_native_wire_messages():
    requests = []

    def model(request):
        data = json.loads(request.content)
        requests.append(data)
        if len(requests) == 1:
            assert "format" not in data
            assert data["tools"][0]["function"]["name"] == "check_health"
            message = {"content": "", "tool_calls": [{"function": CALL.model_dump()}]}
        else:
            assert "tools" not in data and "format" in data
            assert data["messages"][2]["tool_calls"][0]["function"] == CALL.model_dump()
            assert data["messages"][3]["tool_name"] == "check_health"
            assert data["messages"][3]["role"] == "tool"
            message = {"content": '{"action":"final","answer":"ok"}'}
        return httpx.Response(200, json={
            "model": "qwen3:4b", "done": True, "done_reason": "stop",
            "message": {"role": "assistant", **message},
            "prompt_eval_count": 100, "eval_count": 15,
        })

    async def invoke(call, version):
        assert call == CALL and version == 1
        return '{"status":"ok"}'

    job = granted()
    job._invoke = invoke
    result = asyncio.run(Engine(OllamaProvider(transport=httpx.MockTransport(model)))(job))
    assert result["usage"]["tool_calls"] == 1 and result["answer"] == "ok"
