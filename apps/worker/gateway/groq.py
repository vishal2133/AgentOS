"""Opt-in, text-only Groq fallback. No model or endpoint discovery."""

import re
from typing import Literal

import httpx
from pydantic import BaseModel, Field, ValidationError

from .chat_http import post_chat
from .contracts import ErrorKind, ProviderError, Request, Response, Usage

MODEL = "llama-3.1-8b-instant"
URL = "https://api.groq.com/openai/v1/chat/completions"


class _Message(BaseModel):
    role: Literal["assistant"]
    content: str
    tool_calls: None = None
    function_call: None = None


class _Choice(BaseModel):
    finish_reason: Literal["stop", "length"]
    message: _Message


class _Usage(BaseModel):
    prompt_tokens: int = Field(ge=0)
    completion_tokens: int = Field(ge=0)


class _Reply(BaseModel):
    model: Literal["llama-3.1-8b-instant"]
    choices: list[_Choice] = Field(min_length=1, max_length=1)
    usage: _Usage


class GroqProvider:
    def __init__(self, key: str, *, transport: httpx.AsyncBaseTransport | None = None):
        if not re.fullmatch(r"[A-Za-z0-9_.-]{1,256}", key):
            raise ValueError("Missing or invalid GROQ_API_KEY")
        self._key = key
        self.transport = transport

    async def chat(self, request: Request) -> Response:
        if (request.model != MODEL or request.tools
                or tuple(m.role for m in request.messages) != ("system", "user")
                or any(m.tool_calls or m.tool_name for m in request.messages)):
            raise ProviderError(ErrorKind.UNSUPPORTED)
        payload = {
            "model": MODEL,
            "messages": [{"role": m.role, "content": m.content} for m in request.messages],
            "temperature": 0,
            "max_completion_tokens": request.max_output_tokens,
            "response_format": {"type": "json_object"},
            "stream": False,
        }
        raw, elapsed = await post_chat(URL, payload, request.timeout_seconds, self.transport,
                                       headers={"Authorization": f"Bearer {self._key}"})
        try:
            reply = _Reply.model_validate_json(raw, strict=True)
            choice = reply.choices[0]
            if (not choice.message.content.strip()
                    or reply.usage.completion_tokens > request.max_output_tokens):
                raise ProviderError(ErrorKind.INVALID_RESPONSE)
            return Response(model=reply.model, content=choice.message.content,
                            finish_reason=choice.finish_reason, latency_ms=elapsed,
                            usage=Usage(input_tokens=reply.usage.prompt_tokens,
                                        output_tokens=reply.usage.completion_tokens))
        except ValidationError:
            raise ProviderError(ErrorKind.INVALID_RESPONSE) from None
