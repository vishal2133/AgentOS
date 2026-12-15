import asyncio
import json
from types import SimpleNamespace

import httpx
import pytest

from gateway.workers import CheckpointError, _leased


@pytest.mark.parametrize("status", [204, 409, 503])
def test_heartbeat_ownership(status):
    async def scenario():
        renewed = asyncio.Event()
        stopped = asyncio.Event()
        receipt = {"worker_id": "test", "fencing_token": 3}

        async def transport(request):
            assert request.url.path == "/job/heartbeat"
            assert json.loads(request.content) == receipt
            if status == 204:
                renewed.set()
            return httpx.Response(status)

        async def handle(claim):
            try:
                await renewed.wait()
                return "done"
            finally:
                stopped.set()

        claim = SimpleNamespace(job=SimpleNamespace(id="job"))
        async with httpx.AsyncClient(transport=httpx.MockTransport(transport),
                                     base_url="http://localhost/") as client:
            async with asyncio.timeout(2):
                work = _leased(client, claim, receipt, handle, interval=0.001)
                if status == 204:
                    assert await work == "done"
                else:
                    with pytest.raises(CheckpointError):
                        await work
                assert stopped.is_set()

    asyncio.run(scenario())
