import { useEffect, useState } from "react";
import { Playback } from "./playback";
import { useStream, type Execution } from "./live";
import {
  Bot,
  Activity,
  CircleCheck,
  ShieldCheck,
  ChevronRight,
  Layers3,
  ArrowRight,
  CalendarDays,
} from "lucide-react";
import {
  type Dashboard,
  type Run,
  type RequestAPI,
  type Audit,
  date,
  duration,
  json,
} from "./api";

export function Badge({ status }: { status: string }) {
  return (
    <span className={"badge " + status}>{status.replaceAll("_", " ")}</span>
  );
}
export function Overview({
  d,
  go,
}: {
  d: Dashboard;
  go: (page: string) => void;
}) {
  const metrics = [
    { label: "Registered agents", value: d.agents, icon: Bot, to: "Agents" },
    { label: "Active runs", value: d.active, icon: Activity, to: "Runs" },
    {
      label: "Completed runs",
      value: d.completed,
      icon: CircleCheck,
      to: "Runs",
    },
    {
      label: "Pending approvals",
      value: d.pending,
      icon: ShieldCheck,
      to: "Approvals",
    },
  ];
  const week = Array.from({ length: 7 }, (_, i) => {
    const day = new Date(Date.now() - (6 - i) * 86400000);
    const item = d.days.find((x) => x.day === day.toISOString().slice(0, 10));
    return {
      label: day.toLocaleDateString("en-US", {
        weekday: "short",
        timeZone: "UTC",
      }),
      total: item?.total || 0,
      completed: item?.completed || 0,
    };
  });
  const peak = Math.max(
    4,
    Math.ceil(Math.max(...week.map((x) => x.total)) / 4) * 4,
  );
  const ratio = d.total ? (100 * d.completed) / d.total : 0;
  const failedShare = d.total ? (100 * d.failed) / d.total : 0;
  return (
    <>
      <div className="metrics">
        {metrics.map(({ label, value, icon: Icon, to }) => (
          <button className="panel metric" key={label} onClick={() => go(to)}>
            <span className="tile">
              <Icon />
            </span>
            <span>
              {label}
              <strong>{value.toLocaleString()}</strong>
            </span>
          </button>
        ))}
      </div>
      <div className="graphs">
        <section className="panel">
          <div className="row">
            <h2>Run activity</h2>
            <small>
              <CalendarDays size={15} /> Last 7 days · UTC
            </small>
          </div>
          <div className="legend">
            <span>Total runs</span>
            <span>Completed</span>
          </div>
          <div className="chart">
            {[0, 1, 2, 3, 4].map((n) => (
              <div
                className="gridline"
                key={n}
                style={{ bottom: n * 25 + "%" }}
              >
                <span>{(peak * n) / 4}</span>
              </div>
            ))}
            {week.map((day) => (
              <div
                className="pair"
                key={day.label}
                tabIndex={0}
                aria-label={
                  day.label +
                  " " +
                  day.total +
                  " runs, " +
                  day.completed +
                  " completed"
                }
              >
                <i style={{ height: (100 * day.total) / peak + "%" }} />
                <i style={{ height: (100 * day.completed) / peak + "%" }} />
                <span>{day.label}</span>
                <b>
                  {day.total} runs · {day.completed} done
                </b>
              </div>
            ))}
          </div>
        </section>
        <section className="panel">
          <div className="row">
            <h2>Run status</h2>
            <small>All time</small>
          </div>
          <div
            className="ring"
            style={{
              background: `conic-gradient(#098574 ${ratio}%, #dc6570 0 ${ratio + failedShare}%, #e7eef1 0)`,
            }}
          >
            <div>
              <strong>{d.total ? Math.round(ratio) + "%" : "—"}</strong>
              Completed
            </div>
          </div>
          {Object.entries({
            "Total runs": d.total,
            "In queue / retry": d.queued,
            Failed: d.failed,
          }).map(([k, n]) => (
            <div
              className={
                "row line" + (k === "Failed" && n ? " has-failures" : "")
              }
              key={k}
            >
              {k}
              <b>{n}</b>
            </div>
          ))}
        </section>
      </div>
    </>
  );
}
export function Runs({
  runs,
  open,
  all,
}: {
  runs: Run[];
  open: (id: string) => void;
  all?: () => void;
}) {
  return (
    <section className="panel table">
      <div className="row">
        <h2>{all ? "Recent runs" : "Run history"}</h2>
        {all && (
          <button className="link" onClick={all}>
            View all <ArrowRight size={15} />
          </button>
        )}
      </div>
      {!runs.length ? (
        <div className="empty">
          <Layers3 />
          No runs yet. Submit a task to see its progress here.
        </div>
      ) : (
        <div className="scroll">
          <table className="run-list">
            <thead>
              <tr>
                {["Agent", "Run ID", "Status", "Duration", "Submitted", ""].map(
                  (k) => (
                    <th key={k}>{k}</th>
                  ),
                )}
              </tr>
            </thead>
            <tbody>
              {runs.map((r) => (
                <tr key={r.id} onClick={() => open(r.id)}>
                  <td>
                    <button className="name">
                      <Bot />
                      {r.agent}
                    </button>
                  </td>
                  <td>
                    <code>{r.id.slice(0, 8)}</code>
                  </td>
                  <td>
                    <Badge status={r.status} />
                  </td>
                  <td>{duration(r)}</td>
                  <td>{date(r.created_at)}</td>
                  <td>
                    <ChevronRight size={16} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
export function AuditList({ events }: { events: Audit[] }) {
  return (
    <>
      {events.map((e) => (
        <details key={e.id}>
          <summary>
            {e.event_type} · {e.actor} <small>{date(e.created_at)}</small>
          </summary>
          <pre>{json(e.metadata)}</pre>
        </details>
      ))}
    </>
  );
}
export const failureHelp: Record<string, string> = {
  truncated:
    "The model reached its output limit. Try one topic at a time or request a shorter answer.",
  invalid_response:
    "The model returned an unusable answer. Ask for a concise response in plain language.",
  result_too_large:
    "The answer exceeded the storage limit. Request a shorter response.",
  token_budget:
    "The run used its token budget. Reduce earlier context or increase the budget in Agents.",
  timeout:
    "The run timed out. Check that the model is running or increase the agent timeout.",
};
export function AnswerText({
  text,
  sources,
}: {
  text: string;
  sources?: { link: string; title: string }[];
}) {
  const citations = (s: string) =>
    sources
      ? s.split(/(\[W[0-9]+\])/g).map((tag, i) => {
          const item =
            i % 2 ? sources[Number(tag.slice(2, -1)) - 1] : undefined;
          return item?.link.startsWith("https://") ? (
            <a
              key={i}
              href={item.link}
              title={item.title}
              target="_blank"
              rel="noopener noreferrer"
            >
              {tag}
            </a>
          ) : (
            tag
          );
        })
      : s;
  return (
    <div className="answer-text">
      {text.split(/(```[\s\S]*?```)/g).map((block, i) =>
        block.startsWith("```") ? (
          <pre key={i}>{block.slice(3, -3).replace(/^\w*\n/, "")}</pre>
        ) : (
          block.split("\n").map((line, j) => {
            const Tag = /^#{1,4} /.test(line) ? "h3" : "div";
            return (
              <Tag key={i + "-" + j}>
                {line
                  .replace(/^#{1,4} /, "")
                  .split(/(\*\*[^*]+\*\*|\x60[^`]+\x60|\*[^*]+\*)/g)
                  .map((piece, k) =>
                    k % 2 === 0 ? (
                      citations(piece)
                    ) : piece.startsWith("`") ? (
                      <code key={k}>{piece.slice(1, -1)}</code>
                    ) : piece.startsWith("**") ? (
                      <b key={k}>{citations(piece.slice(2, -2))}</b>
                    ) : (
                      <em key={k}>{citations(piece.slice(1, -1))}</em>
                    ),
                  )}
              </Tag>
            );
          })
        ),
      )}
    </div>
  );
}
type Detail = {
  status: string;
  result: { answer?: string; error?: string; usage?: unknown } | null;
  audit: Audit[];
  steps: { sequence: number; kind: string; elapsed_ms: number }[];
};
export function Details({
  follow,
  token,
  api,
  id,
  tick,
}: {
  token: string;
  api: RequestAPI;
  id: string;
  tick: number;
  follow?: (answer: string) => void;
}) {
  const [data, set] = useState<Detail>();
  const [events, append] = useState<Execution[]>([]);
  const stream = useStream("runs/" + id + "/stream", token, (event) =>
    append((rows) => [...rows, event]),
  );
  const [error, fail] = useState("");
  useEffect(() => {
    let active = true;
    const root = "runs/" + id + "/";
    Promise.all([
      api<Pick<Detail, "status" | "result">>(root + "result"),
      api<Pick<Detail, "steps">>(root + "steps"),
      api<{ events: Audit[] }>("audit?run_id=" + id),
    ])
      .then(([result, steps, audit]) => {
        if (active) {
          set({ ...result, ...steps, audit: audit.events });
          fail("");
        }
      })
      .catch((e) => {
        if (active) fail(e.message);
      });
    return () => {
      active = false;
    };
  }, [api, id, tick, events.length]);
  if (error || !data) return <p>{error || "Loading run…"}</p>;
  return (
    <>
      <code>{id}</code>
      <p>
        <Badge status={data.status} />
      </p>
      {data.result && (
        <>
          <h3>Result</h3>
          {data.status === "completed" && data.result.answer?.trim() && (
            <Playback key={id} answer={data.result.answer} />
          )}
          {data.result.answer ? (
            <AnswerText text={data.result.answer} />
          ) : (
            <>
              <p role="alert">
                {failureHelp[data.result.error || ""] ||
                  "The run did not produce an answer. Review the execution events below."}
              </p>
              <details>
                <summary>Failure details</summary>
                <pre>{json(data.result)}</pre>
              </details>
            </>
          )}
          {follow &&
            data.status === "completed" &&
            data.result.answer?.trim() && (
              <button
                type="button"
                onClick={() => follow(data.result!.answer!)}
              >
                Follow up
              </button>
            )}
          {data.result.answer && (
            <details>
              <summary>Token usage and retries</summary>
              <pre>{json(data.result.usage)}</pre>
            </details>
          )}
        </>
      )}
      <div className="row">
        <h3>Execution events</h3>
        <small>{stream}</small>
      </div>
      {events.map((e) => (
        <div className="row line" key={e.sequence}>
          {e.sequence} · {e.kind.replaceAll("_", " ")}
          <small>{date(e.created_at)}</small>
        </div>
      ))}
      <details>
        <summary>Checkpoints</summary>
        {data.steps.map((s) => (
          <p key={s.sequence}>
            {s.sequence} · {s.kind} · {s.elapsed_ms} ms
          </p>
        ))}
      </details>
      <h3>Audit trail</h3>
      <AuditList events={data.audit} />
    </>
  );
}
