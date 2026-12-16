"""Separate deterministic recovery checks. No tool execution or real approvals."""
import json

from gateway.contracts import Message
from gateway.incident import CHECKS, RESTART, VERIFY, plan_incident


def evidence(name, data):
    return Message(role="tool", tool_name=name, content=json.dumps(data))


def recovery_checks():
    results = []
    for scenario, granted, before, after, expected in (
        ("approved_recovered", True, 503, 200, "Recovery verified"),
        ("approved_still_down", True, 503, 503, "Recovery unconfirmed"),
        ("permission_absent", False, 503, None, "No action taken"),
        ("conflicting_evidence", True, 200, None, "Inconclusive"),
    ):
        tools = set(CHECKS)
        if granted:
            tools.add(RESTART)
        rows = [{"state": "running"}, {"http": 500}, {"logs": ["database unavailable"]},
                {"memory_bytes": 100}, {"http": before}]
        history = [evidence(k, v) for k, v in zip(CHECKS, rows)]
        calls, report = plan_incident(history, tools)
        requested = [c.model_dump() for c in calls]
        valid = not calls
        if after is not None:
            valid = requested == [{"name": RESTART, "arguments": {"service": "demo-db"}}]
            if valid:
                history.append(evidence(RESTART, {"state": "accepted"}))
                verify, _ = plan_incident(history, tools)
                valid = tuple(c.name for c in verify) == VERIFY
                history.extend(evidence(k, {"http": v}) for k, v in zip(VERIFY, (after, 200)))
                calls, report = plan_incident(history, tools)
        results.append({"scenario": scenario, "requested": requested,
                        "recovered": "Recovery verified" in report if after is not None else None,
                        "passed": valid and not calls and expected in report and
                        ("Recovery verified" in report) == (after == 200), "report": report})
    return results
