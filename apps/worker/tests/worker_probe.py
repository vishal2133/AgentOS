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
        return {"processed": True}

    count = await run_batch(handle, token=token, port=port, concurrency=8)
    assert count == len(seen) == 4
    assert await run_batch(handle, token=token, port=port, concurrency=2) == 0


if __name__ == "__main__":
    asyncio.run(main())
