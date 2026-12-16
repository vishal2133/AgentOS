"""Launch an ephemeral guided demo or evaluate it using only synthetic input."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import secrets
import ssl
import subprocess
import time
from concurrent.futures import ThreadPoolExecutor
from urllib.error import HTTPError
from urllib.request import build_opener, HTTPSHandler, ProxyHandler, Request

ROOT = Path(__file__).resolve().parent


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def evaluate(base, cert, password, decision):
    context = ssl.create_default_context(cadata=cert)
    token = ""

    def call(path, method="GET", data=None, expected=(200,)):
        client = build_opener(ProxyHandler({}), HTTPSHandler(context=context))
        headers = {"Content-Type": "application/json"}
        if token:
            headers["Authorization"] = "Bearer " + token
        req = Request(base + path, json.dumps(data).encode() if data is not None else None,
                      headers, method=method)
        try:
            response = client.open(req, timeout=10)
        except HTTPError as exc:
            response = exc
        with response:
            require(response.status in expected, f"{method} {path} returned {response.status}")
            body = response.read()
            if response.status >= 400 or not body:
                return response.status
            if response.headers.get_content_type() == "application/json":
                return json.loads(body)
            return body

    require(b"Restricted demo" in call("/"), "Wrong dashboard")
    require(b"demo/run" in call("/demo.js"), "Missing application")
    call("/v1/demo/run", "POST", expected=(401,))
    call("/v1/dashboard", expected=(401,))
    token = call("/v1/auth/login", "POST", {"password": password})["token"]
    for path in ("/v1/agents", "/v1/api-keys", "/v1/tools", "/internal/jobs/claim"):
        call(path, "POST", {}, (404,))
    call("/v1/demo/run", "POST", {"task": "custom"}, (400,))
    call("/v1/demo/run", "POST", {"task": "x" * 3000}, (413,))
    with ThreadPoolExecutor(max_workers=4) as pool:
        replies = list(pool.map(lambda _: call("/v1/demo/run", "POST", expected=(202, 429)), range(4)))
    require(replies.count(429) == 3, "Expected a single accepted run")
    run = next(r["run_id"] for r in replies if isinstance(r, dict))
    root = "/v1/runs/" + run

    def wait(status):
        for _ in range(60):
            result = call(root + "/result")
            if result["status"] == status:
                return result["result"]
            require(result["status"] not in ("failed", "completed"), "Unexpected terminal state")
            time.sleep(0.5)
        raise TimeoutError("Demo did not reach " + status)

    wait("waiting_approval")
    actions = call("/v1/approvals?status=pending")["approvals"]
    require(len(actions) == 1, "Expected one approval")
    action = actions[0]
    require(action["run_id"] == run and action["tool_name"] == "restart_test_container"
            and action["arguments"] == {"service": "demo-db"} and "HTTP 503" in action["evidence"],
            "Wrong restart target or missing evidence")
    url = "/v1/approvals/" + action["id"] + "/" + decision
    call(url, "POST")
    call(url, "POST", expected=(409,))
    if decision == "approve":
        result = wait("completed")
        require("Recovery verified" in result["answer"] and result["usage"]["tool_calls"] == 8,
                "Failed recovery")
    else:
        require(wait("failed")["error"] == "approval_denied", "Missing denial record")
    require(b"event: execution" in call(root + "/stream"), "Missing stream")
    require(call("/v1/dashboard")["total"] == 1, "Unexpected runs")
    call("/v1/demo/run", "POST", expected=(429,))
    call("/v1/auth/logout", "POST", expected=(204,))
    call("/v1/dashboard", expected=(401,))
    # Test the edge limiter independently of the one-use run reservation.
    with ThreadPoolExecutor(max_workers=6) as pool:
        statuses = list(pool.map(lambda _: call("/v1/dashboard", expected=(401, 429)), range(36)))
    require(429 in statuses, "Request limiter not observed")
    print(f"PASS {decision}: TLS, authentication, route restrictions, quotas, approval, SSE, logout and throttling.")


def launch(decision=None, build=True):
    project = "agentos-rehearsal-" + secrets.token_hex(8)
    env = dict(os.environ, DEMO_PORT="0" if decision else "18443")
    for name in ("DEMO_ADMIN", "DEMO_DB", "DEMO_WORKER", "DEMO_LAB"):
        env[name] = secrets.token_hex(32)

    def compose(*args, capture=False):
        cmd = ["docker", "compose", "-p", project, "-f", "compose.demo.yaml", *args]
        return subprocess.run(cmd, check=True, text=True, env=env, cwd=ROOT, timeout=600,
                              stdout=subprocess.PIPE if capture else None).stdout

    config = json.loads(compose("config", "--format", "json", capture=True))
    for name, service in config["services"].items():
        require(not service.get("privileged") and not service.get("network_mode"), "Unexpected access")
        require(all(m["type"] != "bind" for m in service.get("volumes", [])), "Host path mounted")
        if name != "web":
            require(not service.get("ports") and all(config["networks"][n].get("internal")
                    for n in service["networks"]), "Unexpected network in " + name)
    for name in ("worker", "api"):
        require(config["services"][name]["environment"]["AGENTOS_RESTRICTED"] == "1",
                "Missing restricted mode")
    if build:
        compose("build", "db", "api", "worker", "web")
    print("Temporary project", project, flush=True)
    try:
        compose("up", "-d", "--no-build", "--pull", "never", "--wait", "--wait-timeout", "120")
        address = compose("port", "web", "8443", capture=True).strip()
        require(address.startswith("127.0.0.1:") and address[10:].isdigit(), "Unexpected binding")
        cert = compose("exec", "-T", "web", "cat", "/tmp/cert.pem", capture=True)
        password = compose("exec", "-T", "api", "/usr/local/bin/api", "-bootstrap", capture=True).strip()
        require(bool(password), "Missing temporary credential")
        base = "https://" + address
        if decision == "browser":
            subprocess.run(["node", "demo-test.mjs"], cwd=ROOT / "apps/web", check=True,
                           input=json.dumps(dict(base=base, cert=cert, password=password)),
                           text=True, timeout=90)
            return
        if decision:
            evaluate(base, cert, password, decision)
            container = compose("ps", "-q", "dependency", capture=True).strip()
            count = subprocess.check_output(["docker", "inspect", "--format", "{{.RestartCount}}",
                                             container], text=True, timeout=10)
            require(int(count) == int(decision == "approve"), "Unexpected dependency restart count")
            return
        print("Local demo:", base)
        print("Temporary TLS certificate SHA-256:", hashlib.sha256(ssl.PEM_cert_to_DER_cert(cert)).hexdigest())
        print("Temporary password:", password)
        print("Use only on this computer. Ctrl+C ends the demo. Automatic shutdown in 20 minutes.", flush=True)
        time.sleep(1200)
    finally:
        compose("down", "--volumes", "--timeout", "4")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    checks = parser.add_mutually_exclusive_group()
    checks.add_argument("--check", action="store_true", help="Test both outcomes on fresh projects")
    checks.add_argument("--browser-check", action="store_true", help="Test the guided flow in Chrome")
    parser.add_argument("--no-build", action="store_true", help="Use existing demo images")
    options = parser.parse_args()
    try:
        if options.browser_check:
            launch("browser", not options.no_build)
        elif options.check:
            launch("approve", not options.no_build)
            launch("deny", False)
        else:
            launch(build=not options.no_build)
    except KeyboardInterrupt:
        print("Demo interrupted.")
