"""Evidence-driven incident workflow for the isolated AgentOS lab."""

import json

from .contracts import Message, ToolCall

CHECKS = ("get_container_status", "check_service_health", "get_application_logs",
          "get_resource_metrics", "check_dependency_health")
RESTART = "restart_test_container"
VERIFY = ("check_dependency_health", "check_service_health")


def batch(names):
    return tuple(ToolCall(name=name, arguments={
        "service": "demo-db" if name in (RESTART, "check_dependency_health") else "demo-api"
    }) for name in names)


def plan_incident(messages: list[Message], available: set[str]) -> tuple[tuple[ToolCall, ...], str]:
    evidence = [m for m in messages if m.role == "tool"]
    if not evidence:
        if not set(CHECKS).issubset(available):
            return (), "Inconclusive. Missing diagnostic permissions. No restart requested."
        return batch(CHECKS), ""

    expected = (*CHECKS, RESTART, *VERIFY)
    names = tuple(m.tool_name for m in evidence)
    if len(names) not in (5, 6, 8) or names != expected[:len(names)]:
        return (), "Inconclusive. The evidence sequence is incomplete. Review the run history."
    rows = [json.loads(m.content) for m in evidence]
    status, service, log, metrics, dependency = rows[:5]
    logs = log.get("logs") or []
    recent = logs[-1] if logs else "unavailable"
    state = status.get("state", "unknown")
    app_code = service.get("http", "unknown")
    db_code = dependency.get("http", "unknown")
    report = [
        "Incident report: demo-api",
        f"[1] Backend PID 1: {state}. [2] Backend HTTP: {app_code}.",
        f"[3] Latest backend log: {recent}.",
        f"[4] Memory: {metrics.get('memory_bytes', 'unknown')} bytes. "
        f"Cumulative CPU: {metrics.get('cpu_usage_usec', 'unknown')} microseconds.",
        f"[5] Database simulator HTTP: {db_code}.",
    ]
    supported = (state == "running" and app_code == 500 and
                 recent == "database unavailable" and db_code == 503)
    if not supported:
        if app_code == db_code == 200:
            report.append("Both probes are healthy. No current outage reproduced.")
        else:
            report.append("Inconclusive. Check the lab and dependency manually. No restart requested.")
    else:
        report.append("Likely cause: database simulator unavailable [2,3,5]. "
                      "Recommended action: restart demo-db and verify both probes.")
        if len(rows) == 5:
            if RESTART in available:
                return batch((RESTART,)), ""
            report.append("Restart permission absent. No action taken.")
        elif len(rows) == 6:
            if set(VERIFY).issubset(available):
                return batch(VERIFY), ""
            report.append("Verification permissions missing. Recovery unconfirmed.")
        else:
            dep = rows[6].get("http")
            app = rows[7].get("http")
            report.append(f"[6] Approved restart request: {rows[5].get('state', 'unknown')}.")
            report.append(f"[7] Database HTTP: {dep or 'unknown'}. [8] Backend HTTP: {app or 'unknown'}.")
            report.append("Recovery verified by both probes [7,8]." if dep == app == 200 else
                          "Recovery unconfirmed. Inspect the lab manually before any further action.")
    return (), "\n".join(report)
