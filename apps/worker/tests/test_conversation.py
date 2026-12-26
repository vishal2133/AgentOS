import asyncio
import json
import pytest

from gateway.conversation import answer
from gateway.contracts import Response, Usage, ProviderError


class LocalChat:
    def __init__(self, content):
        self.content = content

    async def chat(self, request):
        assert request.model == "qwen3:4b"
        assert not request.tools and request.max_output_tokens == 256 and request.response_schema
        assert [(msg.role, msg.content) for msg in request.messages[1:]] == [
            ("user", "2"), ("assistant", "reply 2"),
            ("user", "3"), ("assistant", "reply 3"),
            ("user", "4"), ("assistant", "reply 4"),
            ("user", "Continue"),
        ]
        return Response(model=request.model, content=json.dumps({"answer":self.content}),
                        usage=Usage(input_tokens=10, output_tokens=3), latency_ms=2)


def ask(reply):
    history = [{"question": str(i), "answer": f"reply {i}"} for i in range(5)]
    return asyncio.run(answer("Continue", history, LocalChat(reply)))


def test_local_context_and_plain_answer():
    assert ask(" New reply ") == "New reply"


def test_personalization_uses_only_bounded_local_context():
    class PersonalChat:
        async def chat(self, request):
            assert request.response_schema and not request.tools
            assert "The user's name is Alex" in request.messages[0].content
            assert len(request.messages) == 10
            return Response(model=request.model, content='{"answer":"Hello Alex."}',
                            usage=Usage(input_tokens=10, output_tokens=3), latency_ms=2)
    history = [{"question": "Hello", "answer": "Hi"}] * 5
    assert asyncio.run(answer("My name?", history, PersonalChat(), profile=["Call me Alex"])) == "Hello Alex."


def test_long_reply_keeps_complete_sentences():
    assert ask("First. Second! " + "a" * 1050) == "First. Second!"
    assert ask("a" * 1001) == "a" * 999 + "…"


def test_only_final_answer():
    assert ask("<think>draft</think>New Delhi.") == "New Delhi."


@pytest.mark.parametrize("text", [" ", "a\x00b", "Hmm, the user is asking about India.", "<think>unfinished"])
def test_invalid_spoken_answer(text):
    with pytest.raises(ProviderError):
        ask(text)
