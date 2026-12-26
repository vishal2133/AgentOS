import asyncio
import json
from pathlib import Path


from gateway.agent import Profile
from gateway.contracts import MockProvider, ProviderError, ErrorKind
from gateway.engine import Engine
from gateway.groq import MODEL
from gateway.prompts import GLOBAL
from tests.test_engine import claim, reply


def configured(**context):
    run = claim()
    profile = Profile(route="groq", temperature=0.2)
    return run.model_copy(update={
        "agent": run.agent.model_copy(update={"profile": profile}),
        "input": run.input.model_copy(update={"chat": True, "fallback": "preferred",
            "context": {"allowGroq": True, "skipKnowledge": True, **context}}),
    })


def test_preferred_and_private():
    remote = MockProvider(reply(model=MODEL))
    local = MockProvider(reply())
    engine = Engine(local, fallback=remote)
    asyncio.run(engine(configured()))
    asyncio.run(engine(configured(history=[{"question": "private", "answer": "secret"}])))
    assert len(remote.requests) == len(local.requests) == 1
    for req in (remote.requests[0], local.requests[0]):
        assert req.temperature == 0.2
        assert req.messages[0].content.count(GLOBAL) == 1
    assert len(remote.requests[0].messages) == 2


def test_retry_local():
    remote = MockProvider(ProviderError(ErrorKind.RATE_LIMIT))
    local = MockProvider(reply())
    asyncio.run(Engine(local, fallback=remote)(configured()))
    assert len(remote.requests) == len(local.requests) == 1


def test_catalog_context():
    catalog = json.loads((Path(__file__).resolve().parents[2] / "web/src/agentCatalog.json").read_text(encoding="utf8"))
    assert len(catalog) == 20
    for entry in catalog:
        run = configured()
        agent = run.agent.model_copy(update={"instructions": entry["instructions"]})
        local = MockProvider(reply())
        asyncio.run(Engine(local)(run.model_copy(update={"agent": agent})))
        req = local.requests[0]
        assert req.messages[0].content.startswith(GLOBAL + "\n\n" + entry["instructions"])
        assert req.max_output_tokens >= 768
