"""Loopback integration probe for an isolated Go test server."""

import asyncio
import sys

from gateway.workers import Claim, run_batch


async def main():
    port = int(sys.argv[1])
    token = sys.stdin.read()
    seen = set()
    ready = asyncio.Event()

    async def handle(claim: Claim):
        assert claim.input.task == "probe"
        assert claim.agent.name == "test"
        assert claim.job.id not in seen
        seen.add(claim.job.id)
        if len(seen) == 4:
            ready.set()
        await asyncio.wait_for(ready.wait(), timeout=5)
        usage = dict(iterations=1, retries=0, input_tokens=0, output_tokens=0,
                     reserved_unknown_tokens=10, tool_calls=0)
        await claim.save("model_started", {"usage": usage})
        usage.update(input_tokens=3, output_tokens=2, reserved_unknown_tokens=0)
        result = {"answer": "processed", "usage": usage}
        await claim.save("final", result)
        return result

    count = await run_batch(handle, token=token, port=port, concurrency=8)
    assert count == len(seen) == 4
    assert await run_batch(handle, token=token, port=port, concurrency=2) == 0


if __name__ == "__main__":
    asyncio.run(main())
