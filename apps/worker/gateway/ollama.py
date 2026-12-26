from typing import Literal

import httpx
from pydantic import BaseModel, ConfigDict, Field, ValidationError

from .chat_http import post_chat
from .endpoints import ollama_url
from .speech_stream import SpeechStream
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


class OllamaProvider:
    def __init__(self, *, transport: httpx.AsyncBaseTransport | None = None, publish=None):
        self.publish = publish
        self.transport = transport

    async def chat(self, request: Request) -> Response:
        if request.model != "qwen3:4b":
            raise ProviderError(ErrorKind.UNSUPPORTED)
        payload = {
            "model": request.model,
            "messages": [_wire_message(message) for message in request.messages],
            "stream": self.publish is not None,
            "think": False,
            "options": {
                "temperature": request.temperature,
                "num_ctx": request.context_window,
                "num_predict": request.max_output_tokens,
            },
        }
        if request.response_schema is not None:
            payload["format"] = request.response_schema
        if request.tools:
            payload["tools"] = [
                {"type": "function", "function": tool.model_dump()} for tool in request.tools
            ]

        raw, elapsed = await post_chat(ollama_url() + "/api/chat", payload,
                                       request.timeout_seconds, self.transport,
                                       stream=SpeechStream(request.model, self.publish) if self.publish else None)
        return _normalize(raw, request, elapsed)
