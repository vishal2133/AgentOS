import json
from uuid import uuid4

import pytest
from pydantic import ValidationError

from gateway.agent import AgentDefinition


@pytest.fixture
def definition():
    return {
        "id": str(uuid4()),
        "name": "Investigator",
        "instructions": "Use approved diagnostics",
        "model_config": {"provider": "ollama", "model": "qwen3:4b"},
        "limits": {
            "max_iterations": 2, "max_tool_calls": 0, "timeout_seconds": 5,
            "token_budget": 128, "max_retries": 0,
        },
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-01T00:00:00Z",
    }


def test_smaller_limits_are_preserved(definition):
    agent = AgentDefinition.model_validate_json(json.dumps(definition))
    request = agent.initial_request("Investigate")
    assert request.timeout_seconds == 5
    assert request.max_output_tokens == 128
    assert request.tools == ()


@pytest.mark.parametrize("section,key,value", [
    ("model_config", "provider", "hosted"),
    ("model_config", "model", "unknown"),
    ("limits", "token_budget", 0),
    ("limits", "max_iterations", 11),
    ("limits", "timeout_seconds", 181),
    ("limits", "max_retries", -1),
    ("limits", "max_tool_calls", 16),
    ("limits", "max_tool_calls", "1"),
])
def test_invalid_config_rejected(definition, section, key, value):
    definition[section][key] = value
    with pytest.raises(ValidationError):
        AgentDefinition.model_validate_json(json.dumps(definition))
