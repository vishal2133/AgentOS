from enum import StrEnum
from typing import Literal, Protocol

from pydantic import BaseModel, ConfigDict, Field, JsonValue


class Contract(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True, frozen=True)


class ToolCall(Contract):
    name: str = Field(min_length=1, max_length=64)
    arguments: dict[str, JsonValue]


class Message(Contract):
    role: Literal["system", "user", "assistant", "tool"]
    content: str = Field(min_length=1, max_length=16384)
    tool_calls: tuple[ToolCall, ...] = ()
    tool_name: str | None = None


class Tool(Contract):
    name: str = Field(pattern=r"^[a-zA-Z_][a-zA-Z0-9_]{0,63}$")
    description: str = Field(min_length=1, max_length=1024)
    parameters: dict[str, JsonValue]


class Request(Contract):
    temperature: float = Field(default=0, ge=0, le=1)
    context_window: Literal[4096, 8192] = 4096
    model: str = "qwen3:4b"
    messages: tuple[Message, ...] = Field(min_length=1, max_length=40)
    tools: tuple[Tool, ...] = Field(default=(), max_length=16)
    response_schema: dict[str, JsonValue] | None = None
    max_output_tokens: int = Field(default=768, ge=1, le=2048)
    timeout_seconds: float = Field(default=60, gt=0, le=180)


class Usage(Contract):
    input_tokens: int = Field(ge=0)
    output_tokens: int = Field(ge=0)

    @property
    def total(self) -> int:
        return self.input_tokens + self.output_tokens


class Response(Contract):
    model: str
    content: str
    tool_calls: tuple[ToolCall, ...] = ()
    usage: Usage
    latency_ms: float = Field(ge=0)
    finish_reason: Literal["stop", "length"] = "stop"


class ErrorKind(StrEnum):
    TIMEOUT = "timeout"
    TRANSIENT = "transient"
    RATE_LIMIT = "rate_limit"
    UNSUPPORTED = "unsupported"
    INVALID_RESPONSE = "invalid_response"
    REJECTED = "rejected"


class ProviderError(Exception):
    def __init__(self, kind: ErrorKind, status: int | None = None):
        self.kind = kind
        self.status = status
        super().__init__(kind.value)


class Provider(Protocol):
    async def chat(self, request: Request) -> Response: ...


class MockProvider:
    """Consume deterministic results in order, including scripted failures."""

    def __init__(self, *results: Response | ProviderError):
        self.results = iter(results)
        self.requests: list[Request] = []

    async def chat(self, request: Request) -> Response:
        self.requests.append(request)
        result = next(self.results, None)
        if result is None:
            raise AssertionError("unexpected model call")
        if isinstance(result, ProviderError):
            raise result
        return result
