import asyncio
import os
import sys

from gateway.contracts import ErrorKind, MockProvider, ProviderError, Response, Usage
from gateway.groq import MODEL
from gateway.engine import Engine
from gateway.workers import run_batch


def reply(action):
    return Response(
        model="qwen3:4b", content='{"action":"' + action + '","answer":"payments"}',
        usage=Usage(input_tokens=80, output_tokens=12), latency_ms=1,
    )


async def main():
    if sys.argv[2] in ("outage", "fallback"):
        local = MockProvider(ProviderError(ErrorKind.TRANSIENT))
        hosted = MockProvider(reply("final").model_copy(update={"model": MODEL}))
        count = await run_batch(Engine(local, fallback=hosted), token=os.environ["AGENTOS_WORKER_TOKEN"],
                                port=int(sys.argv[1]), concurrency=1)
        assert count == 1
        assert len(local.requests) == int(sys.argv[2] == "outage")
        assert len(hosted.requests) == int(sys.argv[2] == "fallback")
        return
    last = "revise" if sys.argv[2] == "limit" else "final"
    provider = MockProvider(reply("revise"), reply(last))

    async def execute(claim):
        if sys.argv[2] == "heartbeat":
            await asyncio.sleep(11)  # Cross one real renewal interval.
        return await Engine(provider)(claim)

    count = await run_batch(
        execute, token=os.environ["AGENTOS_WORKER_TOKEN"],
        port=int(sys.argv[1]), concurrency=1,
    )
    assert count == 1 and len(provider.requests) == 2
    assert "payments" in provider.requests[0].messages[1].content
    assert provider.requests[1].messages[2].role == "assistant"


if __name__ == "__main__":
    asyncio.run(main())
