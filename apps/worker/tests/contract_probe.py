"""Test-only bridge. Input is the synthetic GET /v1/agents/{id} response."""

import asyncio
import sys

from gateway.agent import AgentDefinition
from gateway.contracts import MockProvider, Response, Usage


async def main():
    agent = AgentDefinition.model_validate_json(sys.stdin.buffer.read())
    assert agent.name == "Demo"
    assert agent.limits.max_tool_calls == 0
    assert agent.limits.max_retries == 0
    request = agent.initial_request("Report status")
    assert request.messages[0].role == "system"
    assert request.messages[0].content == "Inspect logs"
    assert request.messages[1].content == "Report status"
    assert request.model == "qwen3:4b" and not request.tools
    provider = MockProvider(Response(
        model=request.model, content="OK", usage=Usage(input_tokens=10, output_tokens=1),
        latency_ms=0,
    ))
    response = await provider.chat(request)
    assert response.usage.total == 11 and response.content == "OK"


if __name__ == "__main__":
    asyncio.run(main())
