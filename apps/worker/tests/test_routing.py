import asyncio
import pytest
from gateway.conversation import route
from gateway.contracts import ErrorKind, ProviderError, Response, Usage

class Fake:
    def __init__(self, error=None):
        self.calls = []
        self.error = error

    async def chat(self, request):
        self.calls.append(request)
        assert not request.tools
        if self.error:
            raise ProviderError(self.error)
        content = '{"answer":"Local"}' if request.model == "qwen3:4b" else '{"answer":"Hosted"}'
        if request.response_schema and "cause" in request.response_schema["properties"]:
            content = '{"cause":"Missing index.","fix":"Add index.","test":"Retry."}'
        return Response(model=request.model, content=content, usage=Usage(input_tokens=1, output_tokens=1), latency_ms=3)


def test_auto_policy():
    local, cloud = Fake(), Fake()
    assert asyncio.run(route("Compare apples and pears", [], local))["answer"] == "Local"
    assert asyncio.run(route("Hello", [], local, cloud))["answer"] == "Local"
    assert asyncio.run(route("Compare A and B", [{"question":"password","answer":"secret"}],local,cloud))["answer"] == "Local"
    assert not cloud.calls
    assert asyncio.run(route("Compare A and B", [], local, cloud))["answer"] == "Hosted"
    assert len(cloud.calls) == 1 and len(local.calls) == 3

@pytest.mark.parametrize("error", [ErrorKind.TIMEOUT, ErrorKind.TRANSIENT, ErrorKind.RATE_LIMIT])
def test_one_retry(error):
    local, cloud = Fake(error), Fake()
    assert asyncio.run(route("Hi", [], local, cloud))["answer"] == "Hosted"
    assert len(local.calls) == len(cloud.calls) == 1
    fallback = asyncio.run(route("Debug this loop", [], Fake(), Fake(error)))
    assert fallback["provider"] == "Qwen"
    assert fallback["answer"] == "Missing index. Add index. Retry."

def test_rejection_stays_local():
    cloud = Fake()
    with pytest.raises(ProviderError):
        asyncio.run(route("Hi", [], Fake(ErrorKind.REJECTED), cloud))
    assert not cloud.calls


@pytest.mark.parametrize("question", [
    "Compare microservices and monolithic architecture in detail",
    "Explain microservices in detail",
    "What is the difference between queues and stacks?",
    "Walk me through this step-by-step",
])
def test_complex_routes_directly_to_groq(question):
    local, cloud = Fake(), Fake()
    reply = asyncio.run(route(question, [], local, cloud))
    assert reply["provider"] == "Groq" and reply["reason"] == "complex request"
    assert len(cloud.calls) == 1 and not local.calls


def test_cloud_rejection_is_visible():
    class Unauthorized:
        async def chat(self, request):
            raise ProviderError(ErrorKind.REJECTED, 401)

    reply = asyncio.run(route("Compare squares and triangles", [], Fake(), Unauthorized()))
    assert reply["provider"] == "Qwen"
    assert reply["reason"] == "Groq unavailable (HTTP 401)"
