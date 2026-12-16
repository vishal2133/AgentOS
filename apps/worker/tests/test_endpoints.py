from gateway.endpoints import jobs_url, ollama_url
import asyncio
import pytest
from gateway.contracts import ErrorKind, ProviderError
from gateway.run import DisabledProvider


def test_restricted_provider_never_sends_requests():
    with pytest.raises(ProviderError) as error:
        asyncio.run(DisabledProvider().chat(None))
    assert error.value.kind == ErrorKind.UNSUPPORTED


def test_container_routes_are_opt_in(monkeypatch):
    monkeypatch.setenv("AGENTOS_CONTAINER", "other")
    assert jobs_url(18080) == "http://127.0.0.1:18080/internal/jobs/"
    assert ollama_url() == "http://127.0.0.1:11434"
    monkeypatch.setenv("AGENTOS_CONTAINER", "1")
    assert jobs_url(18080) == "http://api:18080/internal/jobs/"
    assert ollama_url() == "http://host.docker.internal:11434"
