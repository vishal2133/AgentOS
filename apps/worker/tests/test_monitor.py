import asyncio

import httpx
import pytest

from gateway.run import availability


@pytest.mark.parametrize(("body", "expected"), [
    (b'{"models":[{"name":"qwen3:4b"}]}', "available"),
    (b'{"models":[]}', "missing"),
    (b'{"models":[{"name":"other"}]}', "missing"),
    (b"invalid", "offline"),
    (b" " * 262145 + b'{"models":[]}', "offline"),
])
def test_provider_report(body, expected):
    def respond(request):
        assert str(request.url) == "http://127.0.0.1:11434/api/tags"
        assert "authorization" not in request.headers
        return httpx.Response(200, content=body)

    async def check():
        async with httpx.AsyncClient(transport=httpx.MockTransport(respond)) as client:
            assert await availability(client) == expected

    asyncio.run(check())
