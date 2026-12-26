"""Read the Go agent representation without exposing API or database credentials."""

from typing import Literal
from uuid import UUID

from pydantic import AwareDatetime, Field

from .prompts import system_prompt
from .contracts import Contract, Message, Request


class ModelSettings(Contract):
    provider: Literal["ollama"]
    model: Literal["qwen3:4b"]


class RunLimits(Contract):
    max_iterations: int = Field(ge=1, le=10)
    max_tool_calls: int = Field(ge=0, le=15)
    timeout_seconds: int = Field(ge=1, le=180)
    token_budget: int = Field(ge=1, le=32768)
    max_retries: int = Field(ge=0, le=3)


class Profile(Contract):
    route: Literal["auto", "local", "groq"]
    temperature: float = Field(ge=0.1, le=0.5)


class AgentDefinition(Contract):
    profile: Profile | None = None
    id: UUID
    name: str = Field(min_length=1, max_length=80)
    instructions: str = Field(min_length=1, max_length=3000)
    settings: ModelSettings = Field(alias="model_config")
    limits: RunLimits
    created_at: AwareDatetime
    updated_at: AwareDatetime

    def initial_request(self, prompt: str) -> Request:
        """Prepare a tool-free first request. Run-wide accounting belongs to the runtime."""
        return Request(
            model=self.settings.model,
            temperature=self.profile.temperature if self.profile else 0,
            context_window=8192 if self.profile else 4096,
            messages=(
                Message(role="system", content=system_prompt(self.instructions, self.profile)),
                Message(role="user", content=prompt),
            ),
            timeout_seconds=min(60, self.limits.timeout_seconds),
            max_output_tokens=min(768, self.limits.token_budget),
        )
