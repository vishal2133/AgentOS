"""Bounded worker batches. The caller supplies the execution handler."""

import asyncio
import json
import re
from collections.abc import Awaitable, Callable
from uuid import UUID, uuid4
from typing import Literal

import httpx
from pydantic import AwareDatetime, Field, JsonValue, PrivateAttr

from .agent import AgentDefinition
from .endpoints import jobs_url
from .contracts import Contract, Tool, ToolCall


class Job(Contract):
    id: UUID
    run_id: UUID
    attempts: int = Field(ge=1)
    fencing_token: int = Field(ge=1)
    lease_until: AwareDatetime
    spent_ms: int = Field(default=0, ge=0)


class RunInput(Contract):
    allowGroq: bool = False
    chat: bool = False
    workflow: Literal["incident"] | None = None
    instance: str | None = None
    fallback: Literal["groq", "preferred"] | None = None
    task: str = Field(min_length=1)
    context: dict[str, JsonValue]


class RegisteredTool(Tool):
    version: int = Field(ge=1)
    enabled: bool


class Step(Contract):
    sequence: int = Field(ge=1, le=64)
    kind: str
    payload: dict[str, JsonValue]
    elapsed_ms: int = Field(ge=0)
    created_at: AwareDatetime


class CheckpointError(Exception):
    """A write may have committed. Leave recovery to the operator."""


class ApprovalPending(Exception):
    """Go released the lease and saved the pending action."""


class RetryJob(Exception):
    """A retry checkpoint is durable and ready for queue backoff."""


class Claim(Contract):
    job: Job
    input: RunInput
    agent: AgentDefinition
    steps: tuple[Step, ...] = Field(default=(), max_length=64)
    _save: Callable[[str, dict], Awaitable[None]] | None = PrivateAttr(default=None)
    _draft: Callable[[str], Awaitable[None]] | None = PrivateAttr(default=None)

    async def save(self, kind: str, payload: dict) -> None:
        if self._save:
            await self._save(kind, payload)

    async def retry(self, reason: str, usage: dict, delay: float) -> None:
        if self._save:
            await self.save("retry", {"usage": usage, "reason": reason})
            raise RetryJob(reason)
        await asyncio.sleep(delay)

    tools: tuple[RegisteredTool, ...] = Field(default=(), max_length=16)
    _invoke: Callable[[ToolCall, int], Awaitable[str]] | None = PrivateAttr(default=None)

    async def invoke(self, call: ToolCall, version: int) -> str:
        if self._invoke is None:
            raise RuntimeError("missing worker transport")
        return await self._invoke(call, version)


Handler = Callable[[Claim], Awaitable[dict[str, JsonValue]]]


class RunFailed(Exception):
    """Only sanitized result fields may cross the acknowledgement boundary."""

    def __init__(self, code: str, metrics: dict[str, int]):
        self.result = {"error": code, "usage": metrics}
        super().__init__(code)


async def _leased(client: httpx.AsyncClient, claim: Claim, receipt: dict,
                  handler: Handler, interval: float = 10):
    """Abandon work if the API cannot confirm continued ownership."""
    async def renew():
        while True:
            await asyncio.sleep(interval)
            try:
                pulse = await client.post(f"{claim.job.id}/heartbeat", json=receipt)
                pulse.raise_for_status()
            except httpx.HTTPError:
                raise CheckpointError("lease renewal not confirmed") from None

    task = asyncio.ensure_future(handler(claim))
    heartbeat = asyncio.create_task(renew())
    try:
        done, _ = await asyncio.wait({task, heartbeat}, return_when=asyncio.FIRST_COMPLETED)
        if heartbeat in done:
            heartbeat.result()
        return task.result()
    finally:
        task.cancel()
        heartbeat.cancel()
        await asyncio.gather(task, heartbeat, return_exceptions=True)


async def _one(client: httpx.AsyncClient, handler: Handler) -> bool:
    worker = uuid4().hex
    response = await client.post("claim", json={"worker_id": worker})
    if response.status_code == 204:
        return False
    response.raise_for_status()
    claim = Claim.model_validate_json(response.content)
    receipt = {"worker_id": worker, "fencing_token": claim.job.fencing_token}

    sequence = len(claim.steps)

    async def write(route: str, data: dict) -> httpx.Response:
        nonlocal sequence
        try:
            reply = await client.post(
                f"{claim.job.id}/{route}",
                json={**receipt, "sequence": sequence + 1, **data},
            )
            reply.raise_for_status()
            if route == "tools" and reply.status_code == 202:
                raise ApprovalPending
            if reply.status_code != (200 if route == "tools" else 204):
                raise CheckpointError("unexpected worker response")
        except httpx.HTTPError as exc:
            if route == "tools" and isinstance(exc, httpx.HTTPStatusError) and exc.response.status_code < 500:
                raise
            raise CheckpointError("checkpoint not confirmed") from None
        sequence += 1
        return reply

    async def save(kind: str, payload: dict) -> None:
        await write("steps", {"kind": kind, "payload": payload})

    async def invoke(call: ToolCall, version: int) -> str:
        reply = await write("tools", {"version": version, **call.model_dump()})
        return reply.text

    claim._save = save
    async def draft(text: str) -> None:
        response = await client.post(f"{claim.job.id}/draft", json={**receipt, "draft": text}, timeout=2)
        response.raise_for_status()
    if claim.input.chat and not claim.input.context.get("scheduleID"):
        claim._draft = draft
    claim._invoke = invoke
    elapsed = max(claim.job.spent_ms, claim.steps[-1].elapsed_ms if claim.steps else 0)
    try:
        if elapsed >= claim.agent.limits.timeout_seconds * 1000:
            raise TimeoutError
        async with asyncio.timeout(claim.agent.limits.timeout_seconds - elapsed / 1000):
            result = await _leased(client, claim, receipt, handler)
        if not isinstance(result, dict):
            raise ValueError("expected an object")
        payload = json.dumps(
            {**receipt, "outcome": "completed", "result": result},
            allow_nan=False, ensure_ascii=False,
        ).encode()
        if len(payload) > 4096 or b"\\u0000" in payload:
            raise ValueError("invalid or oversized worker result")
    except ApprovalPending:
        return True
    except CheckpointError:
        raise
    except RetryJob as retry:
        payload = json.dumps(
            {**receipt, "outcome": "retry", "result": {"error": str(retry)}}
        ).encode()
    except RunFailed as failure:
        payload = json.dumps(
            {**receipt, "outcome": "failed", "result": failure.result}
        ).encode()
    except Exception as error:
        # Never forward exception messages, prompts or credentials to the run result.
        reason = "timeout" if isinstance(error, TimeoutError) else "handler_failed"
        payload = json.dumps(
            {**receipt, "outcome": "failed", "result": {"error": reason}}
        ).encode()
    # A failed acknowledgement is ambiguous. Do not execute the handler again.
    ack = await client.post(
        f"{claim.job.id}/finish", content=payload, headers={"Content-Type": "application/json"}
    )
    ack.raise_for_status()
    return True


async def run_batch(
    handler: Handler, *, token: str, concurrency: int = 2, port: int = 18080,
) -> int:
    """Each slot claims at most one job. Idle slots return immediately."""
    if not 1 <= concurrency <= 16 or not 1 <= port <= 65535:
        raise ValueError("invalid concurrency or loopback port")
    if not re.fullmatch("[0-9a-f]{64}", token):
        raise ValueError("invalid worker token")
    async with httpx.AsyncClient(
        base_url=jobs_url(port),
        headers={"Authorization": f"Bearer {token}"},
        trust_env=False, follow_redirects=False, timeout=7,
    ) as client:
        # Let other in-flight handlers finish even if one slot loses its connection.
        results = await asyncio.gather(
            *(_one(client, handler) for _ in range(concurrency)), return_exceptions=True
        )
    for result in results:
        if isinstance(result, BaseException):
            raise result
    return results.count(True)
