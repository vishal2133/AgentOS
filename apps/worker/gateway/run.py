"""Process one bounded local batch or poll continuously with --watch."""

import argparse
import asyncio
import os

import httpx

from .engine import Engine
from .endpoints import jobs_url, ollama_url
from .groq import GroqProvider
from .ollama import OllamaProvider
from .workers import CheckpointError, run_batch
from .contracts import ErrorKind, ProviderError


class DisabledProvider:
    """The isolated demonstration never uses a model, even on unexpected input."""

    async def chat(self, request):
        raise ProviderError(ErrorKind.UNSUPPORTED)


async def availability(client):
    try:
        async with client.stream("GET", ollama_url() + "/api/tags") as response:
            response.raise_for_status()
            raw = bytearray()
            async for chunk in response.aiter_bytes():
                if len(raw) + len(chunk) > 262144:
                    return "offline"
                raw.extend(chunk)
            import json
            models = json.loads(raw)["models"]
            return "available" if any(m["name"] == "qwen3:4b" for m in models) else "missing"
    except (httpx.HTTPError, ValueError, TypeError, KeyError):
        return "offline"


async def monitor(port, token, fallback):
    async with httpx.AsyncClient(timeout=2, trust_env=False) as client:
        while True:
            try:
                async with asyncio.timeout(5):
                    status = await availability(client)
                    await client.post(jobs_url(port) + "providers",
                                      headers={"Authorization": f"Bearer {token}"},
                                      json={"ollama": status, "fallback_configured": fallback})
            except (TimeoutError, httpx.HTTPError):
                pass
            await asyncio.sleep(10)


async def consume(args, token, secondary):
    if not args.watch or os.getenv("AGENTOS_RESTRICTED") == "1":
        return await poll(args, token, secondary)
    task = asyncio.create_task(monitor(args.port, token, secondary is not None))
    try:
        return await poll(args, token, secondary)
    finally:
        task.cancel()
        await asyncio.gather(task, return_exceptions=True)


async def poll(args, token, secondary):
    engine = (Engine(DisabledProvider()) if os.getenv("AGENTOS_RESTRICTED") == "1"
              else Engine(OllamaProvider(), fallback=secondary))
    failures = 0
    while True:
        try:
            count = await run_batch(
                engine, token=token, port=args.port, concurrency=args.concurrency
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
    parser.add_argument("--groq-fallback", action="store_true",
                        help="Allow opted-in text chat routing and explicit Groq fallback")
    parser.add_argument("--port", type=int, default=18080)
    parser.add_argument("--concurrency", type=int, choices=range(1, 17), default=1)
    args = parser.parse_args()
    token = os.environ.get("AGENTOS_WORKER_TOKEN")
    if not token:
        parser.error("AGENTOS_WORKER_TOKEN is required")
    try:
        secondary = GroqProvider(os.environ.get("GROQ_API_KEY", "")) if args.groq_fallback else None
    except ValueError as exc:
        parser.error(str(exc))
    try:
        asyncio.run(consume(args, token, secondary))
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
