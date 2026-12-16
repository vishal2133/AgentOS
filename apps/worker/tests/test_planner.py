import asyncio

import pytest
from gateway.planner import propose
from gateway.contracts import Response, Usage


class FakePlanner:
    def __init__(self, text, finish="stop"):
        self.text, self.finish = text, finish

    async def chat(self, request):
        assert request.model == "qwen3:4b" and not request.tools
        assert request.response_schema["properties"]["commands"]["maxItems"] == 5
        assert request.messages[1].content == "I need a calculator"
        return Response(model=request.model, content=self.text, finish_reason=self.finish,
                        usage=Usage(input_tokens=1, output_tokens=2), latency_ms=1)


def test_planner_only_proposes():
    assert asyncio.run(propose("I need a calculator", FakePlanner(
        '{"commands":["Open Calculator"]}'))) == ["Open Calculator"]


@pytest.mark.parametrize("text,finish", [
    ('{"commands":[],"execute":true}', "stop"),
    ('{"commands":["Open Calculator"]}', "length"),
    ('{"commands":["a","b","c","d","e","f"]}', "stop"),
    ('{"commands":[12]}', "stop"),
    ("not JSON", "stop"),
])
def test_planner_rejects_invalid(text, finish):
    with pytest.raises(ValueError):
        asyncio.run(propose("I need a calculator", FakePlanner(text, finish)))
