import asyncio
import os
import sys

from gateway.contracts import ErrorKind, MockProvider, ProviderError, Response, ToolCall, Usage
from gateway.engine import Engine
from gateway.workers import run_batch


async def main():
    defaults = dict(model="qwen3:4b", usage=Usage(input_tokens=20, output_tokens=15), latency_ms=1)
    call = ToolCall(name="check_health", arguments={"service": "agentos-db"})
    provider = MockProvider(
        Response(**defaults, content="", tool_calls=(call,)),
        Response(**defaults, content='{"action":"final","answer":"Database status ok"}'),
    )
    mode = sys.argv[2] if len(sys.argv) > 2 else "normal"
    if mode == "transient":
        provider = MockProvider(ProviderError(ErrorKind.TRANSIENT))
    if mode in ("resume", "retried", "approved"):
        provider = MockProvider(Response(**defaults, content='{"action":"final","answer":"Recovered"}'))

    async def execute(claim):
        if mode in ("interrupt", "before_call"):
            invoke = claim._invoke

            async def interrupt(call, version):
                if mode == "interrupt":
                    await invoke(call, version)
                raise asyncio.CancelledError()

            claim._invoke = interrupt
        result = await Engine(provider)(claim)
        if mode == "retried":
            assert result["usage"]["retries"] == 1
            assert result["usage"]["iterations"] == 2
            assert result["usage"]["reserved_unknown_tokens"] > 0
        if mode in ("resume", "approved"):
            assert len(provider.requests) == 1
            assert provider.requests[0].messages[3].role == "tool"
            assert result["usage"]["iterations"] == 2
            assert result["usage"]["tool_calls"] == 1
            if mode == "resume":
                raise asyncio.CancelledError()  # lost finish after final checkpoint
        if mode == "finish":
            assert not provider.requests
        return result

    try:
        await run_batch(execute, token=os.environ["AGENTOS_WORKER_TOKEN"],
                    port=int(sys.argv[1]), concurrency=1)
    except asyncio.CancelledError:
        assert mode in ("interrupt", "resume", "before_call")
        return
    if mode in ("gated", "resumed_gate", "revoked"):
        assert len(provider.requests) == int(mode == "gated")
        return
    assert mode in ("normal", "finish", "transient", "retried", "approved")
    if mode != "normal":
        return
    first, second = provider.requests
    assert first.tools[0].name == call.name and not second.tools
    assert second.messages[2].tool_calls == (call,)
    evidence = second.messages[3]
    assert evidence.role == "tool" and evidence.tool_name == call.name
    assert '"status":"ok"' in evidence.content


if __name__ == "__main__":
    asyncio.run(main())
