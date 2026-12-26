import { useEffect, useState, useRef } from "react";
import {
  CalendarClock,
  Newspaper,
  BriefcaseBusiness,
  GraduationCap,
  BookOpenCheck,
} from "lucide-react";
import { type Agent, type RequestAPI, date } from "./api";
import { AnswerText, Badge } from "./views";
import { References, type Source } from "./research";
import { downloadDeliverable } from "./workflows";
import "./schedules.css";

const presets = {
  news: {
    title: "Tech news",
    hint: "Artificial intelligence",
    icon: Newspaper,
    help: "Google News India receives this topic. Reports cover recent headlines and link to the publishers.",
  },
  jobs: {
    title: "Remote jobs",
    hint: "Backend",
    icon: BriefcaseBusiness,
    help: "Remotive receives this keyword. Listings may be delayed by 24 hours. Check location and availability before applying.",
  },
  interview: {
    title: "Interview practice",
    hint: "Backend systems",
    icon: GraduationCap,
    help: "Local Qwen prepares five questions, short answers and a practical exercise.",
  },
  learning: {
    title: "Learning report",
    hint: "Backend engineering",
    icon: BookOpenCheck,
    help: "Local Qwen reviews up to ten recent questions from this agent’s chats over the past seven days and suggests next steps.",
  },
};
type Kind = keyof typeof presets;
type Report = {
  id: string;
  created: string;
  status: string;
  answer?: string;
  web?: Source[];
  error?: string;
};
type Schedule = {
  id: string;
  kind: Kind;
  topic: string;
  agent: string;
  zone: string;
  time: string;
  weekday: number;
  paused: boolean;
  pending: boolean;
  archived: boolean;
  next: string;
  issue?: string;
  attempt?: string;
  reports: Report[];
};
const days = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
];
const browserZone =
  Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Kolkata";
const zones = Array.from(
  new Set([
    browserZone,
    "Asia/Kolkata",
    "UTC",
    ...((
      Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] }
    ).supportedValuesOf?.("timeZone") ?? []),
  ]),
);
export function Schedules({
  api,
  agents,
  open,
  go,
}: {
  api: RequestAPI;
  agents: Agent[];
  open: (id: string) => void;
  go: (name: string) => void;
}) {
  const [kind, setKind] = useState<Kind>("news");
  const [agent, choose] = useState(agents[0]?.id ?? "");
  const [topic, edit] = useState("");
  const [zone, setZone] = useState(browserZone);
  const [time, setTime] = useState("09:00");
  const [day, setDay] = useState(-1);
  const [list, setList] = useState<Schedule[]>();
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);
  const [refresh, reload] = useState(0);
  const [status, notice] = useState("");
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    let alive = true;
    let timer: number;
    async function load() {
      try {
        const res = await api<{ items: Schedule[] }>("schedules");
        if (alive) setList(res.items);
      } catch (e) {
        if (alive) fail((e as Error).message);
      } finally {
        if (alive) timer = window.setTimeout(load, 12000);
      }
    }
    load();
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [api, refresh]);
  async function change(action: string, id?: string) {
    if (busy) return;
    if (
      action === "delete" &&
      !confirm(
        "Delete this schedule? Previously queued work and run history will remain.",
      )
    )
      return;
    wait(true);
    fail("");
    notice("");
    try {
      await api(
        "schedules",
        "POST",
        id
          ? { action, id }
          : {
              action,
              agent,
              kind,
              time,
              zone,
              weekday: day,
              topic: topic.trim(),
            },
      );
      if (!id) {
        edit("");
        form.current?.reset();
      }
      reload((x) => x + 1);
      notice(
        action === "run"
          ? "Run requested. Results will appear here automatically."
          : action === "create"
            ? "Schedule saved."
            : "Schedule updated.",
      );
    } catch (e) {
      fail((e as Error).message);
    } finally {
      wait(false);
    }
  }
  return (
    <div className="schedules">
      <section className="panel">
        <h2>New schedule</h2>
        <div className="schedule-kinds">
          {(Object.keys(presets) as Kind[]).map((k) => {
            const Icon = presets[k].icon;
            return (
              <button
                key={k}
                aria-pressed={kind === k}
                onClick={() => {
                  setKind(k);
                  setDay(k === "learning" ? 0 : -1);
                  edit("");
                }}
              >
                <Icon size={18} />
                {presets[k].title}
              </button>
            );
          })}
        </div>
        {agents.length ? (
          <form
            ref={form}
            onSubmit={(e) => {
              e.preventDefault();
              change("create");
            }}
          >
            <label>
              Agent
              <select
                required
                value={agent}
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">Choose an agent</option>
                {agents.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Topic or keyword
              <input
                required
                minLength={2}
                maxLength={160}
                value={topic}
                onChange={(e) => edit(e.target.value)}
                placeholder={presets[kind].hint}
              />
            </label>
            <p>{presets[kind].help}</p>
            <div className="schedule-time">
              <label>
                Repeat
                <select
                  value={day}
                  onChange={(e) => setDay(Number(e.target.value))}
                >
                  {kind !== "learning" && <option value={-1}>Every day</option>}
                  {days.map((d, i) => (
                    <option value={i} key={d}>
                      Every {d}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                Time
                <input
                  required
                  type="time"
                  value={time}
                  onChange={(e) => setTime(e.target.value)}
                />
              </label>
            </div>
            <label>
              Time zone
              <select value={zone} onChange={(e) => setZone(e.target.value)}>
                {zones.map((z) => (
                  <option key={z}>{z}</option>
                ))}
              </select>
            </label>
            <button
              className="primary"
              disabled={busy || topic.trim().length < 2 || !agent}
            >
              <CalendarClock size={16} />
              Create schedule
            </button>
          </form>
        ) : (
          <button onClick={() => go("Templates")}>Create an agent first</button>
        )}
        <p>
          Keep the API, worker and Ollama running. After downtime, missed runs
          are combined into one.
        </p>
      </section>
      <div>
        <div className="schedule-heading">
          <h2>Your schedules</h2>
          <button onClick={() => reload((x) => x + 1)}>Refresh</button>
        </div>
        {error && <p role="alert">{error}</p>}
        {status && <p role="status">{status}</p>}
        {!list ? (
          <p>Loading schedules…</p>
        ) : list.length === 0 ? (
          <div className="panel">
            <CalendarClock size={26} />
            <h3>No schedules yet</h3>
            <p>
              Create a schedule to collect reports here. You can run it
              immediately or wait for the next scheduled time.
            </p>
          </div>
        ) : (
          list.map((s) => {
            const latest = s.reports[0];
            const running =
              latest &&
              !["failed", "completed", "cancelled"].includes(latest.status);
            const cooldown =
              s.attempt && Date.now() - Date.parse(s.attempt) < 60000;
            return (
              <article className="panel" key={s.id}>
                <div className="schedule-heading">
                  <strong>{presets[s.kind].title}</strong>
                  <span>
                    {s.archived
                      ? "Agent archived"
                      : s.paused
                        ? "Paused"
                        : s.pending
                          ? "Pending"
                          : "Active"}
                  </span>
                </div>
                <h3>{s.topic}</h3>
                <p>
                  {s.agent} ·{" "}
                  {s.weekday < 0 ? "Daily" : "Every " + days[s.weekday]} at{" "}
                  {s.time} · {s.zone}
                </p>
                {!s.paused && !s.archived && (
                  <p>
                    Next run ·{" "}
                    {new Date(s.next).toLocaleString(undefined, {
                      timeZone: s.zone,
                      dateStyle: "medium",
                      timeStyle: "short",
                    })}
                  </p>
                )}
                <div className="schedule-actions">
                  {!s.archived && (
                    <>
                      <button
                        disabled={
                          busy ||
                          s.paused ||
                          s.pending ||
                          !!running ||
                          !!cooldown
                        }
                        title={
                          cooldown ? "Wait one minute between requests" : ""
                        }
                        onClick={() => change("run", s.id)}
                      >
                        Run now
                      </button>
                      <button
                        disabled={busy}
                        onClick={() =>
                          change(s.paused ? "resume" : "pause", s.id)
                        }
                      >
                        {s.paused ? "Resume" : "Pause"}
                      </button>
                    </>
                  )}
                  <button
                    disabled={busy}
                    onClick={() => change("delete", s.id)}
                  >
                    Delete
                  </button>
                </div>
                {s.issue && <p>{s.issue}</p>}
                {s.reports.map((r) => (
                  <details key={r.id} className="schedule-report">
                    <summary>
                      {date(r.created)} <Badge status={r.status} />
                    </summary>
                    {r.answer && (
                      <>
                        <AnswerText text={r.answer} sources={r.web} />
                        {r.web ? (
                          <References items={r.web} answer={r.answer} />
                        ) : (
                          <button
                            onClick={() => downloadDeliverable(r.answer!)}
                          >
                            Download report
                          </button>
                        )}
                      </>
                    )}
                    {r.error && <p>{r.error}</p>}
                    <button onClick={() => open(r.id)}>Run details</button>
                  </details>
                ))}
              </article>
            );
          })
        )}
      </div>
    </div>
  );
}
