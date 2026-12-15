import asyncio
from time import perf_counter
from typing import Literal

import httpx
from pydantic import BaseModel, ConfigDict, Field, ValidationError

from .contracts import ErrorKind, Message, ProviderError, Request, Response, ToolCall, Usage


def _wire_message(message: Message) -> dict:
    data = message.model_dump(exclude={"tool_calls"}, exclude_none=True)
    if message.tool_calls:
        data["tool_calls"] = [{"function": call.model_dump()} for call in message.tool_calls]
    return data


class _Function(BaseModel):
    model_config = ConfigDict(strict=True)
    name: str
    arguments: dict


class _Call(BaseModel):
    function: _Function


class _Message(BaseModel):
    role: Literal["assistant"]
    content: str
    tool_calls: list[_Call] = Field(default_factory=list, max_length=15)


class _Reply(BaseModel):
    model: str
    done: bool
    done_reason: Literal["stop", "length"]
    message: _Message
    prompt_eval_count: int
    eval_count: int


def _normalize(raw: bytes, request: Request, elapsed: float) -> Response:
    try:
        reply = _Reply.model_validate_json(raw, strict=True)
        message = reply.message
        calls = tuple(ToolCall(**call.function.model_dump()) for call in message.tool_calls)
        offered = {tool.name for tool in request.tools}
        if (
            not reply.done
            or reply.model != request.model
            or reply.eval_count > request.max_output_tokens
            or any(call.name not in offered for call in calls)
            or (reply.done_reason == "length" and calls)
            or (reply.done_reason == "stop" and not calls and not message.content.strip())
        ):
            raise ProviderError(ErrorKind.INVALID_RESPONSE)
        return Response(
            model=reply.model,
            content=message.content,
            tool_calls=calls,
            usage=Usage(input_tokens=reply.prompt_eval_count, output_tokens=reply.eval_count),
            latency_ms=elapsed,
            finish_reason=reply.done_reason,
        )
    except ValidationError:
        raise ProviderError(ErrorKind.INVALID_RESPONSE) from None


def _check_status(status: int) -> None:
    if status == 200:
        return
    if status == 429:
        kind = ErrorKind.RATE_LIMIT
    elif status == 408:
        kind = ErrorKind.TIMEOUT
    elif status in (404, 501):
        kind = ErrorKind.UNSUPPORTED
    elif status >= 500:
        kind = ErrorKind.TRANSIENT
    else:
        kind = ErrorKind.REJECTED
    raise ProviderError(kind, status)


class OllamaProvider:
    def __init__(self, *, transport: httpx.AsyncBaseTransport | None = None):
        self.transport = transport

    async def chat(self, request: Request) -> Response:
        if request.model != "qwen3:4b":
            raise ProviderError(ErrorKind.UNSUPPORTED)
        payload = {
            "model": request.model,
            "messages": [_wire_message(message) for message in request.messages],
            "stream": False,
            "think": False,
            "options": {
                "temperature": 0,
                "num_ctx": 4096,
                "num_predict": request.max_output_tokens,
            },
        }
        if request.response_schema is not None:
            payload["format"] = request.response_schema
        if request.tools:
            payload["tools"] = [
                {"type": "function", "function": tool.model_dump()} for tool in request.tools
            ]

        start = perf_counter()
        try:
            async with asyncio.timeout(request.timeout_seconds):
                async with httpx.AsyncClient(
                    transport=self.transport, trust_env=False, follow_redirects=False,
                    timeout=request.timeout_seconds,
                ) as client:
                    async with client.stream(
                        "POST", "http://127.0.0.1:11434/api/chat", json=payload
                    ) as response:
                        _check_status(response.status_code)
                        data = bytearray()
                        async for chunk in response.aiter_bytes():
                            if len(data) + len(chunk) > 1_048_576:
                                raise ProviderError(ErrorKind.INVALID_RESPONSE)
                            data.extend(chunk)
        except (TimeoutError, httpx.TimeoutException):
            raise ProviderError(ErrorKind.TIMEOUT) from None
        except httpx.HTTPError:
            raise ProviderError(ErrorKind.TRANSIENT) from None
        return _normalize(bytes(data), request, (perf_counter() - start) * 1000)
