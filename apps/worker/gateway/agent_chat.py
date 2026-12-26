"""Bounded context and non-authoritative live previews for web agent chats."""
import asyncio
import json
import re

import httpx

from .contracts import Message
from .ollama import OllamaProvider


def chat_messages(claim, system):
    # Keep the entire transcript in PostgreSQL. Only recent text enters Qwen.
    prompt = Message(role="user", content=claim.input.task)
    budget = min(8192 if claim.agent.profile else 4096, claim.agent.limits.token_budget) - 1280
    budget -= len(system.model_dump_json().encode()) + len(prompt.model_dump_json().encode())
    recent = []
    for turn in claim.input.context.get("history", [])[:6]:
        if budget < 240:
            break
        question = turn["question"]
        answer = turn["answer"]
        if len(question.encode()) > budget // 2:
            question = question.encode()[:budget // 2].decode(errors="ignore") + "…"
        room = max(1, budget - len(question.encode()) - 160)
        if len(answer.encode()) > room:
            answer = answer.encode()[:room].decode(errors="ignore") + "…"
        pair = [Message(role="user", content=question), Message(role="assistant", content=answer)]
        budget -= sum(len(m.model_dump_json().encode()) for m in pair)
        if budget < 0:
            break
        recent[:0] = pair
    return [system, *recent, prompt]


def partial_answer(content):
    # Only the final answer string is displayable. Ignore partial JSON escapes,
    # reasoning fields, tool calls and revision drafts.
    match = re.match(r'^\s*\{\s*"action"\s*:\s*"final"\s*,\s*"answer"\s*:\s*"((?:[^"\\]|\\.)*)', content)
    if not match:
        return ""
    try:
        text = json.loads('"' + match[1] + '"')
        text.encode("utf-8")
    except ValueError:
        return ""
    if len(text) > 3000 or "\x00" in text or re.search(r"(?i)</?(?:think|reasoning|analysis)", text):
        return ""
    return text


async def stream_chat(provider, request, write):
    # Coalesce updates instead of spawning an HTTP request per token.
    changed = asyncio.Event()
    latest = ""

    def publish(content):
        nonlocal latest
        draft = partial_answer(content)
        if draft and draft != latest:
            latest = draft
            changed.set()

    async def send():
        try:
            while True:
                await changed.wait()
                changed.clear()
                await write(latest)
                await asyncio.sleep(0.12)
        except httpx.HTTPError:
            # The normal fenced checkpoint and result remain authoritative.
            return

    sender = asyncio.create_task(send())
    try:
        return await OllamaProvider(transport=provider.transport, publish=publish).chat(request)
    finally:
        sender.cancel()
        await asyncio.gather(sender, return_exceptions=True)
