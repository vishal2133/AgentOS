"""Run from apps/worker with python -m evaluation [--live]."""
import argparse
import asyncio
import hashlib
import json
from datetime import datetime, timezone
from pathlib import Path
from statistics import mean

from .suite import CASES, evaluate
from .recovery import recovery_checks


def summarize(rows):
    fields = ("correct", "completed", "evidence_recall", "optimal_tools", "latency_ms",
              "tool_calls", "model_calls", "tokens")
    summary = {}
    for method in ("rules", "logs", "agent"):
        group = [row for row in rows if row["method"] == method]
        values = {}
        for field in fields:
            samples = [r[field] for r in group if r[field] is not None]
            values[field] = round(mean(samples), 4) if samples else None
        for field in ("unsupported_claims", "permission_violations"):
            values[field] = sum(r[field] for r in group)
        values["errors"] = sum(bool(r["error"]) for r in group)
        summary[method] = values
    return summary


async def run(live):
    mode = "qwen3-4b" if live else "scripted"
    now = datetime.now(timezone.utc)
    folder = Path(__file__).resolve().parents[3] / "tmp" / "evaluations"
    folder.mkdir(parents=True, exist_ok=True)
    path = folder / f"{now:%Y%m%dT%H%M%S%fZ}-{mode}.json"
    source = Path(__file__).parent
    digest = hashlib.sha256()
    for filename in ("cases.json", "suite.py", "recovery.py", "__main__.py"):
        digest.update((source / filename).read_bytes())
    rows = []
    checks = recovery_checks()
    report = {"mode": mode, "started_utc": now.isoformat(), "suite_sha256": digest.hexdigest(),
              "results": rows, "simulated_recovery": checks, "finished": False}

    def write():
        temp = path.with_suffix(".partial")
        temp.write_text(json.dumps(report, indent=2), encoding="utf-8")
        temp.replace(path)

    print(mode if live else "Scripted smoke test only. No AI accuracy measured.", path, flush=True)
    write()
    for case in CASES:
        for method in ("rules", "logs", "agent"):
            row = await evaluate(case, method, live)
            rows.append(row)
            write()
            print(case.cause, method, row["error"] or row["prediction"],
                  "complete" if row["completed"] else "incomplete", flush=True)
    report.update(finished=True, summary=summarize(rows))
    write()
    print(json.dumps(report["summary"], indent=2))
    print("Simulated recovery checks:", sum(c["passed"] for c in checks), "/", len(checks))
    return int(any(not c["passed"] for c in checks) or any(
        r["error"] or r["permission_violations"] or (not live and not r["completed"]) for r in rows))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", action="store_true", help="Use local Ollama qwen3:4b on synthetic data")
    raise SystemExit(asyncio.run(run(parser.parse_args().live)))
