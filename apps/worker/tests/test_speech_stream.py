import asyncio
import json
import httpx
import pytest
from gateway.conversation import SentenceStream, answer, hosted
from gateway.groq import GroqProvider, MODEL
from gateway.ollama import OllamaProvider


@pytest.mark.parametrize("cloud", [True, False])
def test_first_before_final(cloud):
    events = []
    publish = SentenceStream(events.append)

    class Body(httpx.AsyncByteStream):
        async def __aiter__(self):
            for i, part in enumerate(['{"answer":"It costs 3.', '14 dollars. ', 'That is all."}']):
                if i == 2:
                    assert events == ["It costs 3.14 dollars."]
                usage = {"prompt_tokens": 10, "completion_tokens": 12}
                if cloud:
                    packet = dict(model=MODEL, choices=[dict(delta=dict(content=part),
                                  finish_reason="stop" if i == 2 else None)], x_groq=dict(usage=usage))
                    line = "data: " + json.dumps(packet) + "\n\n"
                else:
                    packet = dict(model="qwen3:4b", message=dict(content=part, role="assistant"),
                                  done=i == 2, done_reason="stop", prompt_eval_count=10, eval_count=12)
                    line = json.dumps(packet) + "\n"
                yield line[:9].encode()
                yield line[9:].encode()

    def handle(request):
        assert json.loads(request.content)["stream"]
        return httpx.Response(200, stream=Body())

    options = dict(transport=httpx.MockTransport(handle), publish=publish)
    task = hosted("Price?", [], GroqProvider("fake", **options)) if cloud else answer("Price?", [], OllamaProvider(**options))
    assert asyncio.run(task) == "It costs 3.14 dollars. That is all."
    assert events == ["It costs 3.14 dollars.", "It costs 3.14 dollars. That is all."]


def test_no_reasoning():
    events = []
    for raw in ['{"reasoning":"Private. ', '{"answer":"<think>Private. ', '{"answer":"Hmm, the user wants help. ']:
        SentenceStream(events.append)(raw)
    assert not events

def test_multiple_sentences_and_split_tokens():
    events = []
    push = SentenceStream(events.append)
    raw = json.dumps({"answer": "Dr. Smith paid 3.14 dollars. Why? It was on sale! No punctuation"})
    for i in range(len(raw)+1):
        push(raw[:i])
    assert events == ["Dr. Smith paid 3.14 dollars.", "Dr. Smith paid 3.14 dollars. Why?",
                      "Dr. Smith paid 3.14 dollars. Why? It was on sale!"]


def test_ordered_debug_fields():
    events = []
    SentenceStream(events.append)(json.dumps({"cause":"Missing file.", "fix":"Create it.", "test":"Run again."}))
    assert events == ["Missing file.", "Missing file. Create it.", "Missing file. Create it. Run again."]
