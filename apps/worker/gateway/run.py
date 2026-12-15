"""Process one bounded local batch or poll continuously with --watch."""

import argparse
import asyncio
import os

import httpx

from .engine import Engine
from .ollama import OllamaProvider
from .workers import CheckpointError, run_batch


async def consume(args, token):
    failures = 0
    while True:
        try:
            count = await run_batch(
                Engine(OllamaProvider()), token=token, port=args.port, concurrency=args.concurrency
            )
        except (httpx.HTTPError, CheckpointError) as exc:
            failures += 1
            if (not args.watch or failures >= 6 or
                    isinstance(exc, httpx.HTTPStatusError) and exc.response.status_code in (401, 403)):
                raise
            print("Worker connection or lease lost. Polling again after backoff.")
            await asyncio.sleep(min(2 ** failures, 16))
            continue
        failures = 0
        if count or not args.watch:
            print(f"Acknowledged {count} job(s). Check run status for outcomes.")
        if not args.watch:
            return
        if not count:
            await asyncio.sleep(1)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--watch", action="store_true", help="Poll continuously until interrupted")
    parser.add_argument("--port", type=int, default=18080)
    parser.add_argument("--concurrency", type=int, choices=range(1, 17), default=1)
    args = parser.parse_args()
    token = os.environ.get("AGENTOS_WORKER_TOKEN")
    if not token:
        parser.error("AGENTOS_WORKER_TOKEN is required")
    try:
        asyncio.run(consume(args, token))
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
