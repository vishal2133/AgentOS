"""Smoke test prebuilt images in a unique, disposable Compose project."""
import argparse
import json
import os
from pathlib import Path
import secrets
import subprocess
import time
from urllib.error import HTTPError
from urllib.request import build_opener, ProxyHandler, Request


ROOT = Path(__file__).resolve().parents[1]


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def smoke(live):
    project = "agentos-test-" + secrets.token_hex(8)
    env = dict(os.environ, STACK_PORT="0")
    for name in ("STACK_ADMIN_PASSWORD", "STACK_API_PASSWORD", "STACK_WORKER_TOKEN", "STACK_LAB_KEY"):
        env[name] = secrets.token_hex(32)

    def compose(*args, capture=False):
        cmd = ["docker", "compose", "-p", project, "-f", "compose.stack.yaml",
               "-f", "compose.stack.lab.yaml", *args]
        return subprocess.run(cmd, cwd=ROOT, env=env, text=True, check=True, timeout=180,
                              stdout=subprocess.PIPE if capture else None).stdout

    def start():
        compose("up", "-d", "--no-build", "--pull", "never", "--wait", "--wait-timeout", "120")
        port = compose("port", "web", "8080", capture=True).strip()
        check(port.startswith("127.0.0.1:") and port[10:].isdigit(), "Unexpected dashboard binding")
        return "http://" + port

    headers = {}
    opener = build_opener(ProxyHandler())

    def request(path, data=None, expected=200, method=None, raw=False):
        payload = None if data is None else json.dumps(data).encode()
        req = Request(base + path, payload, {**headers, "Content-Type": "application/json"}, method=method)
        try:
            response = opener.open(req, timeout=12)
        except HTTPError as exc:
            response = exc
        with response:
            check(response.status == expected, f"{path} returned {response.status}, expected {expected}")
            body = response.read()
            if raw or not body or expected >= 400:
                return body
            return json.loads(body)

    def wait_result(run, status, timeout=40):
        until = time.monotonic() + timeout
        while time.monotonic() < until:
            result = request("/v1/runs/" + run + "/result")
            check(result["status"] != "failed", "Worker reported failure")
            if result["status"] == status:
                return result.get("result")
            time.sleep(0.5)
        raise TimeoutError("Did not reach " + status)

    try:
        base = start()
        check(b'id="root"' in request("/", raw=True), "Dashboard unavailable")
        request("/v1/dashboard", expected=401)
        request("/internal/jobs/claim", {}, 404)
        password = compose("exec", "-T", "api", "/usr/local/bin/api", "-bootstrap", capture=True).strip()
        token = request("/v1/auth/login", {"password": password})["token"]
        headers["Authorization"] = "Bearer " + token
        check(request("/v1/dashboard")["lab"], "Incident configuration missing")
        agent = request("/v1/agents", {"name": "Docker test", "instructions": "Verify the demo.",
                        "limits": {"max_iterations": 6, "max_tool_calls": 8, "timeout_seconds": 90,
                                   "token_budget": 8192}}, 201)
        url = "/v1/agents/" + agent["id"]
        request(url + "/policies", {"allow": ["get_container_status", "get_application_logs",
                "get_resource_metrics", "check_service_health", "check_dependency_health"],
                "require_approval": ["restart_test_container"]}, 204, "PUT")
        run = request(url + "/runs", {"task": "Investigate demo", "workflow": "incident"}, 202)["run_id"]
        wait_result(run, "waiting_approval")
        pending = request("/v1/approvals?status=pending")["approvals"]
        check(len(pending) == 1 and pending[0]["run_id"] == run and
              pending[0]["tool_name"] == "restart_test_container" and
              pending[0]["arguments"] == {"service": "demo-db"}, "Unexpected approval request")
        request("/v1/approvals/" + pending[0]["id"] + "/approve", {})
        result = wait_result(run, "completed")
        check("Recovery verified" in result["answer"], "Simulator recovery failed")
        stream = request("/v1/runs/" + run + "/stream", raw=True)
        check(b"event: execution" in stream and b'"kind":"completed"' in stream, "Missing SSE replay")
        print("Dashboard, authentication, isolated restart, recovery and SSE passed.", flush=True)
        if live:
            check(request("/v1/metrics")["provider"]["ollama"] == "available", "Local Qwen unavailable")
            run_id = request(url + "/runs", {"task": "Say hello in one word."}, 202)["run_id"]
            check(wait_result(run_id, "completed", 100)["usage"]["output_tokens"] > 0, "Missing inference")
            print("Host Ollama inference passed.", flush=True)
        compose("down")
        base = start()
        check(request("/v1/runs/" + run + "/result")["result"] == result, "Lost persisted result")
        request("/v1/auth/logout", {}, 204)
        request("/v1/dashboard", expected=401)
        print("Database persistence, repeat migration and logout passed.", flush=True)
    finally:
        compose("down", "--volumes")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", action="store_true", help="Also require host Ollama and run Qwen")
    smoke(parser.parse_args().live)
