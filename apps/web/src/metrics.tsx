import { useEffect, useState } from "react";
import { type RequestAPI, date } from "./api";
import { Activity, Clock3, ShieldCheck, Server } from "lucide-react";

type Snapshot = {
  api_ms: number;
  api_calls: number;
  provider: null | {
    ollama: string;
    fallback_configured: boolean;
    checked_at: string;
  };
  runs: {
    count: number;
    completed: number;
    failed: number;
    tokens: number;
    retries: number;
    denied: number;
    approvals: number;
    model_ms: number | null;
    tool_ms: number | null;
    wait_ms: number | null;
    duration_ms: number | null;
  };
};
function ms(n: number | null) {
  return n === null
    ? "—"
    : n >= 1000
      ? (n / 1000).toFixed(2) + " s"
      : n.toFixed(2) + " ms";
}
export function Metrics({
  api,
  tick,
  queued,
  compact = false,
}: {
  api: RequestAPI;
  tick: number;
  queued: number;
  compact?: boolean;
}) {
  const [data, set] = useState<Snapshot>();
  const [error, fail] = useState(false);
  useEffect(() => {
    let active = true;
    api<Snapshot>("metrics")
      .then((d) => {
        if (active) {
          set(d);
          fail(false);
        }
      })
      .catch(() => {
        if (active) fail(true);
      });
    return () => {
      active = false;
    };
  }, [api, tick]);
  if (error || !data)
    return <p>{error ? "Metrics unavailable" : "Loading metrics…"}</p>;
  const { runs: r, provider: p } = data;
  const finished = r.completed + r.failed;
  const providers = (
    <section className="panel">
      <h2>Worker report</h2>
      <p>
        {p
          ? "Last check · " + date(p.checked_at)
          : "No recent report. Start the worker with Watch."}
      </p>
      <div className="row line">
        Ollama · qwen3:4b<b>{p?.ollama ?? "unknown"}</b>
      </div>
      <div className="row line">
        Groq fallback
        <b>
          {p ? (p.fallback_configured ? "Configured" : "Disabled") : "unknown"}
        </b>
      </div>
      <p>
        Ollama checks the local model list. Groq configuration is reported
        without making a hosted request.
      </p>
    </section>
  );
  if (compact) return providers;
  return (
    <>
      <div className="metrics">
        {[
          { name: "Queue depth", value: queued, icon: Activity },
          { name: "Mean API latency", value: ms(data.api_ms), icon: Server },
          {
            name: "Success rate",
            value: finished
              ? ((100 * r.completed) / finished).toFixed(1) + "%"
              : "—",
            icon: ShieldCheck,
          },
          { name: "Failed runs", value: r.failed, icon: Clock3 },
        ].map(({ name, value, icon: Icon }) => (
          <div key={name} className="panel metric row">
            <span className="tile">
              <Icon />
            </span>
            <span>
              {name}
              <strong>{value}</strong>
            </span>
          </div>
        ))}
      </div>
      <p>
        Latest {r.count} runs · Success uses completed and failed runs. Queue
        depth is current. API latency covers {data.api_calls} non-stream
        requests since startup.
      </p>
      <div className="graphs">
        <section className="panel">
          <h2>Mean timings</h2>
          <p>Missing measurements appear as —.</p>
          {Object.entries({
            "First queue wait": r.wait_ms,
            "Execution including pauses": r.duration_ms,
            "Model response": r.model_ms,
            "Tool execution": r.tool_ms,
          }).map(([k, n]) => (
            <div key={k} className="row line">
              {k}
              <b>{ms(n)}</b>
            </div>
          ))}
          <h3>Usage and decisions</h3>
          {Object.entries({
            "Reported tokens": r.tokens,
            "Retry waits": r.retries,
            "Policy denials": r.denied,
            "Approval requests": r.approvals,
          }).map(([k, n]) => (
            <div key={k} className="row line">
              {k}
              <b>{n.toLocaleString()}</b>
            </div>
          ))}
        </section>
        {providers}
      </div>
    </>
  );
}
