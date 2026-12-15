"""Exercise inference with synthetic data. No tool implementation is registered."""

import asyncio

from .contracts import Message, Provider, Request, Tool, ProviderError
from .ollama import OllamaProvider


async def check(provider: Provider) -> None:
    health = Tool(
        name="check_health",
        description="Read service health",
        parameters={
            "type": "object",
            "properties": {"service": {"type": "string"}},
            "required": ["service"],
        },
    )
    request = Request(
        messages=(Message(
            role="user",
            content="Check the health of the payments service using the available tool. /no_think",
        ),),
        tools=(health,),
    )
    result = await provider.chat(request)
    print(f"{result.model} {result.finish_reason} {result.latency_ms:.0f} ms "
          f"input={result.usage.input_tokens} output={result.usage.output_tokens}")
    if len(result.tool_calls) != 1 or result.tool_calls[0].name != health.name or (
        result.tool_calls[0].arguments != {"service": "payments"}
    ):
        raise SystemExit("Expected one payments health proposal")
    print("Validated check_health(payments) proposal. No tool ran.")


if __name__ == "__main__":
    try:
        asyncio.run(check(OllamaProvider()))
    except ProviderError as error:
        raise SystemExit(f"Local provider failed: {error.kind} (HTTP {error.status})") from None
