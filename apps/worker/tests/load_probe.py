"""Disposable loopback benchmark worker. Never start against the development queue."""
import asyncio
import json
import os
import sys

from gateway.contracts import MockProvider, Response, Usage
from gateway.engine import Engine
from gateway.workers import Claim, run_batch


async def main():
    port, slots, batches = map(int, sys.argv[1:4])
    mode = sys.argv[4]
    if mode not in ("load", "crash", "resume") or slots != 10 or not 1 <= batches <= 10:
        raise ValueError("invalid benchmark configuration")
    token = sys.stdin.read()
    seen = set()
    simultaneous = asyncio.Barrier(slots)
    finished = asyncio.Barrier(slots)

    async def execute(claim: Claim):
        if claim.agent.name != "load-test" or claim.job.run_id in seen:
            raise AssertionError("unexpected or duplicate claim")
        seen.add(claim.job.run_id)
        # No slot can complete until all ten are holding distinct jobs.
        await asyncio.wait_for(simultaneous.wait(), 10)
        replay = mode == "resume"
        if replay != bool(claim.steps) or claim.job.attempts != (2 if replay else 1):
            raise AssertionError("unexpected attempt or missing checkpoint")
        answer = claim.input.task
        reply = Response(model="qwen3:4b", content=json.dumps({"action": "final", "answer": answer}),
                         usage=Usage(input_tokens=15, output_tokens=5), latency_ms=0)
        provider = MockProvider() if replay else MockProvider(reply)
        result = await Engine(provider)(claim)
        if result["answer"] != answer or len(provider.requests) != int(not replay):
            raise AssertionError("wrong result or repeated inference")
        if mode == "crash":
            # Every final checkpoint has committed. No handler can reach /finish.
            await asyncio.wait_for(finished.wait(), 10)
            os._exit(26)
        return result

    for _ in range(batches):
        count = await run_batch(execute, token=token, port=port, concurrency=slots)
        if count != slots:
            raise AssertionError("batch did not drain")


if __name__ == "__main__":
    asyncio.run(main())
