import asyncio
import pytest

from gateway.agent_chat import partial_answer
from gateway.engine import Engine
from gateway.contracts import MockProvider
from gateway.ollama import OllamaProvider
from tests.test_engine import claim, reply


def conversation():
    c = claim(timeout_seconds=60)
    c = c.model_copy(update={"input": c.input.model_copy(update={
        "chat": True, "task": "Which code name did I choose earlier? Give the name and two short sentences about it.",
        "context": {"history": [{"question": "I choose Juniper as the project code name.",
                                 "answer": "You chose Juniper."}]}})})
    return c


def test_chat_context():
    provider = MockProvider(reply())
    asyncio.run(Engine(provider)(conversation()))
    messages = provider.requests[0].messages
    assert [m.role for m in messages] == ["system", "user", "assistant", "user"]
    assert "Juniper" in messages[1].content
    assert "Which code" in messages[-1].content


def test_draft_filter():
    assert partial_answer('{"action":"final","answer":"Hello') == "Hello"
    assert partial_answer('{"action":"revise","answer":"Private') == ""
    assert partial_answer('{"action":"final","answer":"<think>') == ""
    assert partial_answer('{"tool_calls":[]}') == ""


@pytest.mark.skipif(__import__("os").getenv("TEST_CHAT_QWEN") != "1", reason="requires local Ollama")
def test_local_chat():
    c = conversation()
    drafts = []
    async def capture(text):
        drafts.append(text)
    c._draft = capture
    result = asyncio.run(Engine(OllamaProvider())(c))
    print(len(drafts), result["answer"][:300])
    assert drafts and drafts[0] != result["answer"]
    assert "juniper" in result["answer"].lower()
