import { useState, useEffect, useMemo, useRef, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import {
  Layers3,
  Activity,
  LayoutDashboard,
  Bot,
  PlayCircle,
  ShieldCheck,
  Wrench,
  KeyRound,
  ScrollText,
  LogOut,
  Plus,
  X,
  RefreshCw,
  ArrowRight,
  LockKeyhole,
  Menu,
  Server,
  Settings2,
  GraduationCap,
  CodeXml,
  ArrowUpRight,
  MessagesSquare,
  LayoutGrid,
} from "lucide-react";
import {
  type Agent,
  type Dashboard,
  type Tool,
  type Key,
  type Audit,
  type Approval,
  client,
  date,
  json,
} from "./api";
import {
  AgentForm,
  KeyForm,
  Policy,
  RunForm,
  submit,
  type Conversation,
  type Turn,
} from "./forms";
import { Overview, Runs, Details, Badge, AuditList } from "./views";
import { AgentChat } from "./chat";
import { Templates, agentDescription } from "./templates";
import "./style.css";
import { useStream } from "./live";
import { Metrics } from "./metrics";
import { Jarvis } from "./jarvis";
import { Schedules } from "./schedules";
import { Mic, CalendarClock } from "lucide-react";

const pages = {
  Overview: LayoutDashboard,
  Chat: MessagesSquare,
  Agents: Bot,
  Templates: LayoutGrid,
  Schedules: CalendarClock,
  Runs: PlayCircle,
  Jarvis: Mic,
  Approvals: ShieldCheck,
  Tools: Wrench,
  Models: Server,
  Observability: Activity,
  "API keys": KeyRound,
  "Audit log": ScrollText,
  Settings: Settings2,
};
const logo = (
  <div className="logo">
    <span>
      <Layers3 />
    </span>
    AgentOS
  </div>
);
const localDashboard = location.origin === "http://127.0.0.1:5173";
function App() {
  const [checking, check] = useState(localDashboard);
  const [token, set] = useState("");
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);
  useEffect(() => {
    if (!localDashboard) return;
    client("dashboard", () => {})<{user_id:string}>("auth/me")
      .then((me) => { if (me.user_id) set("dashboard"); })
      .catch(() => {})
      .finally(() => check(false));
  }, []);
  if (checking) return <main className="login">Checking saved sign-in...</main>;
  if (token)
    return (
      <Console
        token={token}
        exit={(message = "") => {
          set("");
          fail(message);
        }}
      />
    );
  return (
    <main className="login">
      <div className="welcome">
        {logo}
        <div className="orbit">
          {[1, 2, 3, 4, 5, 6].map((n) => (
            <i key={n} />
          ))}
          <Layers3 size={74} />
        </div>
        <div>
          <h1>Agent workspace</h1>
          <p>
            Run your agents, review their answers and decide which tools they
            can use.
          </p>
        </div>
      </div>
      <form
        onSubmit={submit(async (f) => {
          wait(true);
          fail("");
          try {
            const session = await client("", () => {})<{ token: string }>(
              "auth/login",
              "POST",
              { password: f.get("password"), ...(f.has("remember") ? {remember:true} : {}) },
            );
            set(session.token);
          } catch (e) {
            fail((e as Error).message);
          } finally {
            wait(false);
          }
        })}
      >
        {logo}
        <h1>Sign in</h1>
        <p>Use your local AgentOS operator password.</p>
        <label>
          Operator password
          <input
            name="password"
            type="password"
            required
            autoComplete="current-password"
          />
        </label>
        {localDashboard && <label style={{display:"flex", alignItems:"center",gap:8}}>
          <input type="checkbox" style={{width:"auto"}} name="remember" defaultChecked />
          Keep me signed in for 30 days
        </label>}
        {error && <div role="alert">{error}</div>}
        <button className="primary" disabled={busy}>
          {busy ? "Signing in…" : "Sign in"}
          <ArrowRight size={17} />
        </button>
        <small>
          <LockKeyhole size={14} /> Sign out before sharing this browser.
        </small>
      </form>
    </main>
  );
}

type Modal = { title: string; content: ReactNode; run?: string };
function Popup({
  title,
  children,
  close,
  busy,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
  busy: boolean;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  return (
    <dialog
      ref={dialog}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) close();
      }}
    >
      <div className="row">
        <h2>{title}</h2>
        <button aria-label="Close" disabled={busy} onClick={close}>
          <X size={17} />
        </button>
      </div>
      <fieldset disabled={busy}>{children}</fieldset>
    </dialog>
  );
}
function Console({
  token,
  exit,
}: {
  token: string;
  exit: (message?: string) => void;
}) {
  const api = useMemo(
    () => client(token, () => exit("Session expired. Sign in again.")),
    [token],
  );
  const linkedAgent = /^#agent=([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$/.exec(location.hash)?.[1];
  const [page, setPage] = useState(linkedAgent ? "Chat" : "Overview");
  const [chatAgent, selectAgent] = useState(linkedAgent ?? "");
  useEffect(() => {
    function followLink() {
      const match = /^#agent=([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$/.exec(location.hash);
      if (match) {
        selectAgent(match[1]);
        go("Chat");
      }
    }
    window.addEventListener("hashchange", followLink);
    return () => window.removeEventListener("hashchange", followLink);
  }, []);
  useEffect(() => {
    if (page === "Chat" && chatAgent && linkedAgent && linkedAgent !== chatAgent)
      window.history.replaceState(null, "", "#agent=" + chatAgent);
  }, [page, chatAgent, linkedAgent]);
  const [mobile, menu] = useState(false);
  const [modal, show] = useState<Modal>();
  const [tick, change] = useState(0);
  const refresh = () => change((t) => t + 1);
  const stream = useStream("dashboard/stream", token, refresh);
  const [offline, lost] = useState("");
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);
  const [offset, move] = useState(0);
  const [history, toggle] = useState(false);
  const [d, set] = useState<Dashboard>();
  const [agents, list] = useState<Agent[]>([]);
  const conversation = useRef<(Conversation & { id: string }) | undefined>(
    undefined,
  );
  const [tools, catalog] = useState<Tool[]>([]);
  const [keys, credentials] = useState<Key[]>([]);
  const [audit, log] = useState<Audit[]>([]);
  const [approvals, review] = useState<Approval[]>([]);
  const [loaded, mark] = useState("");
  const section = [page, offset, history].join("/");
  function go(next: string) {
    if (next !== "Chat" && location.hash.startsWith("#agent="))
      window.history.replaceState(null, "", location.pathname + location.search);
    setPage(next);
    move(0);
    menu(false);
    fail("");
    show(undefined);
  }
  function popup(title: string, content: ReactNode) {
    fail("");
    show({ title, content });
  }
  function open(run: string) {
    fail("");
    show({ title: "Run details", run, content: null });
  }
  useEffect(() => {
    const timer = setInterval(() => {
      if (!document.hidden) refresh();
    }, 6000);
    return () => clearInterval(timer);
  }, []);
  useEffect(() => {
    let current = true;
    async function load() {
      const [summary, records, registry, actions, access, events] =
        await Promise.all([
          api<Dashboard>("dashboard?offset=" + (page === "Runs" ? offset : 0)),
          api<{ agents: Agent[] }>(
            "agents?limit=100&offset=" + (page === "Agents" ? offset : 0),
          ),
          api<{ tools: Tool[] }>("tools"),
          page === "Approvals"
            ? api<{ approvals: Approval[] }>(
                "approvals?offset=" +
                  offset +
                  (history ? "" : "&status=pending"),
              )
            : null,
          page === "API keys" ? api<{ keys: Key[] }>("api-keys") : null,
          page === "Audit log" ? api<{ events: Audit[] }>("audit") : null,
        ]);
      if (!current) return;
      set(summary);
      list(records.agents);
      catalog(registry.tools);
      review(actions?.approvals || []);
      credentials(access?.keys || []);
      log(events?.events || []);
      mark(section);
      lost("");
    }
    load().catch((e) => {
      if (current) lost(e.message);
    });
    return () => {
      current = false;
    };
  }, [api, tick, section]);
  async function save(action: () => Promise<void>, keep = false) {
    if (busy) return;
    wait(true);
    fail("");
    try {
      await action();
      if (!keep) show(undefined);
      refresh();
    } catch (e) {
      fail((e as Error).message);
    } finally {
      wait(false);
    }
  }
  function agentForm(agent?: Agent) {
    popup(
      agent ? "Edit agent" : "New agent",
      <AgentForm {...{ api, save, agent }} />,
    );
  }
  function run(initial?: Agent, turns: Turn[] = []) {
    if (!agents.length && !initial) return agentForm();
    popup(
      turns.length ? "Follow up" : "New run",
      <RunForm
        {...{ api, initial, turns }}
        agents={turns.length && initial ? [initial] : agents}
        save={(action) => save(action, true)}
        lab={!!d?.lab}
        opened={(id, thread) => {
          conversation.current = thread ? { ...thread, id } : undefined;
          open(id);
        }}
      />,
    );
  }
  function confirmAction(
    title: string,
    content: ReactNode,
    action: () => Promise<void>,
  ) {
    popup(
      title,
      <>
        {content}
        <button className="primary" onClick={() => save(action)}>
          {title}
        </button>
      </>,
    );
  }
  function issue() {
    popup(
      "New API key",
      <KeyForm
        issue={(f) =>
          save(async () => {
            const { key } = await api<{ key: string }>("api-keys", "POST", {
              name: f.get("name"),
              scopes: f.getAll("scopes"),
            });
            popup(
              "Save your key",
              <>
                <p>This value is only shown once. Store it securely.</p>
                <pre>{key}</pre>
              </>,
            );
          }, true)
        }
      />,
    );
  }
  function pager(size: number, more: boolean) {
    return (
      (offset > 0 || more) && (
        <div className="pager">
          <button disabled={!offset} onClick={() => move(offset - size)}>
            Previous
          </button>{" "}
          Page {offset / size + 1}{" "}
          <button disabled={!more} onClick={() => move(offset + size)}>
            Next
          </button>
        </div>
      )
    );
  }
  const alert = error && <div role="alert">{error}</div>;
  const newAgent = page === "Agents" || page === "Templates" || !agents.length;
  function openChat(agent: Agent) {
    selectAgent(agent.id);
    go("Chat");
  }
  const thread = conversation.current;
  return (
    <div className="shell">
      <aside className={mobile ? "visible" : ""}>
        {logo}
        <nav>
          {Object.entries(pages).map(([name, Icon], i) => (
            <div key={name}>
              {i === 0 && <h4>Workspace</h4>}
              {name === "Tools" && <h4>Management</h4>}
              <button
                className={page === name ? "selected" : ""}
                onClick={() => go(name)}
              >
                <Icon />
                {name}
                {name === "Approvals" && !!d?.pending && <b>{d.pending}</b>}
              </button>
            </div>
          ))}
        </nav>
        <div className="profile">
          <b>OP</b>
          <span>
            Operator<small>Local account</small>
          </span>
          <button
            title="Sign out"
            aria-label="Sign out"
            onClick={async () => {
              try {
                await api("auth/logout", "POST");
                exit();
              } catch {
                exit(
                  "Logout could not be confirmed. Reconnect and sign out again.",
                );
              }
            }}
          >
            <LogOut size={18} />
          </button>
        </div>
      </aside>
      {mobile && (
        <button
          className="shade"
          aria-label="Dismiss menu"
          onClick={() => menu(false)}
        />
      )}
      <main>
        <header>
          <button
            className="menu"
            aria-label="Open menu"
            onClick={() => menu(true)}
          >
            <Menu />
          </button>
          <Server size={17} /> Local workspace <span>/</span> <b>{page}</b>
          <small className={offline || stream === "Reconnecting" ? "bad" : ""}>
            {offline ? "Disconnected" : stream}
          </small>
          <button aria-label="Refresh" title="Refresh" onClick={refresh}>
            <RefreshCw size={16} />
          </button>
        </header>
        <article>
          <div className="row title">
            <h1>{page}</h1>
            {page === "Agents" && (
              <button
                style={{ marginLeft: "auto" }}
                onClick={() => go("Templates")}
              >
                Templates
              </button>
            )}
            {d &&
              page !== "Jarvis" &&
              page !== "Chat" &&
              page !== "Schedules" && (
                <button
                  className="primary"
                  onClick={() =>
                    page === "API keys"
                      ? issue()
                      : newAgent
                        ? agentForm()
                        : run()
                  }
                >
                  <Plus size={18} />
                  {page === "API keys"
                    ? "New API key"
                    : newAgent
                      ? "New agent"
                      : "New run"}
                </button>
              )}
          </div>
          {offline && (
            <div role="alert">{offline} Displayed data may be stale.</div>
          )}
          {!modal && alert}
          {!d || section !== loaded ? (
            !offline && <p>Loading…</p>
          ) : (
            <>
              {page === "Schedules" && (
                <Schedules {...{ api, agents, open, go }} />
              )}
              {page === "Jarvis" && <Jarvis api={api} enabled={d.desktop} />}
              {page === "Templates" && (
                <Templates
                  agents={agents}
                  busy={busy}
                  chat={openChat}
                  create={(body) =>
                    save(async () => {
                      const agent = await api<Agent>("agents", "POST", body);
                      openChat(agent);
                    })
                  }
                />
              )}
              {page === "Chat" &&
                (chatAgent && !agents.some(a => a.id === chatAgent) ? (
                  <section className="panel">
                    <p>This agent is unavailable or archived.</p>
                    <button onClick={() => {selectAgent(""); go("Agents");}}>View available agents</button>
                  </section>
                ) : agents.length ? (
                  <AgentChat
                    {...{ agents, api, token, open, go }}
                    selected={chatAgent}
                    select={selectAgent}
                  />
                ) : (
                  <button className="primary" onClick={() => agentForm()}>
                    Create your first agent
                  </button>
                ))}
              {page === "Overview" && (
                <>
                  <section className="launchpad">
                    <div className="row">
                      <h2>Quick start</h2>
                      <button className="link" onClick={() => go("Agents")}>
                        All agents <ArrowRight size={15} />
                      </button>
                    </div>
                    <div className="launch-grid">
                      {agents.slice(0, 3).map((a) => {
                        const Icon = /interview|coach|tutor/i.test(a.name)
                          ? GraduationCap
                          : /code|developer/i.test(a.name)
                            ? CodeXml
                            : Bot;
                        return (
                          <button
                            key={a.id}
                            className="launch"
                            onClick={() => run(a)}
                            aria-label={"Run " + a.name}
                          >
                            <span className="tile">
                              <Icon size={21} />
                            </span>
                            <span>
                              <b>{a.name}</b>
                              <small>{a.model_config.model} · Run task</small>
                            </span>
                            <ArrowUpRight size={17} />
                          </button>
                        );
                      })}
                      <button
                        className="launch create"
                        onClick={() => agentForm()}
                      >
                        <Plus size={18} />
                        Create agent
                      </button>
                    </div>
                  </section>
                  <Overview {...{ d, go }} />
                  <Runs
                    runs={d.runs.slice(0, 5)}
                    open={open}
                    all={() => go("Runs")}
                  />
                </>
              )}
              {page === "Runs" && (
                <>
                  <Runs runs={d.runs} open={open} />
                  {pager(50, offset + 50 < d.total)}
                </>
              )}
              {page === "Agents" && (
                <>
                  {!agents.length && (
                    <div className="panel empty">
                      Create your first agent to start a run.
                    </div>
                  )}
                  {agents.map((a) => (
                    <section className="panel" key={a.id}>
                      <div className="row">
                        <h2>{a.name}</h2>
                        <small>{a.profile ? (
                          (a.profile.route === "auto" ? "Auto" : a.profile.route === "groq" ? "Groq preferred" : "Qwen") +
                          " / T " + a.profile.temperature.toFixed(1)
                        ) : a.model_config.model}</small>
                      </div>
                      <p>{agentDescription(a)}</p>
                      <div className="actions">
                        <button className="primary" onClick={() => run(a)}>
                          Run
                        </button>
                        <button
                          onClick={() => {
                            selectAgent(a.id);
                            go("Chat");
                          }}
                        >
                          <MessagesSquare size={16} />
                          Chat
                        </button>
                        <button onClick={() => agentForm(a)}>Edit</button>
                        <button
                          onClick={() =>
                            popup(
                              "Tool permissions",
                              <Policy
                                {...{ api, save, tools }}
                                agent={a}
                                grants={d.policies[a.id] || {}}
                              />,
                            )
                          }
                        >
                          Permissions
                        </button>
                        <button
                          onClick={() =>
                            confirmAction(
                              "Archive agent",
                              <p>
                                Archive {a.name}? This removes the agent from
                                active use.
                              </p>,
                              () => api("agents/" + a.id, "DELETE"),
                            )
                          }
                        >
                          Archive
                        </button>
                      </div>
                    </section>
                  ))}
                  {pager(100, offset + 100 < d.agents)}
                </>
              )}
              {page === "Approvals" && (
                <>
                  <div className="actions">
                    <button
                      className={!history ? "selected" : ""}
                      onClick={() => {
                        toggle(false);
                        move(0);
                      }}
                    >
                      Pending
                    </button>
                    <button
                      className={history ? "selected" : ""}
                      onClick={() => {
                        toggle(true);
                        move(0);
                      }}
                    >
                      All requests
                    </button>
                  </div>
                  {!approvals.length && (
                    <div className="panel empty">No requests on this page.</div>
                  )}
                  {approvals.map((a) => {
                    const info = (
                      <>
                        <p>
                          {a.tool_name} · Run {a.run_id}
                        </p>
                        <pre>{json(a.arguments)}</pre>
                        <p>{a.evidence}</p>
                        <p>Expires {date(a.expires_at)}</p>
                      </>
                    );
                    return (
                      <section key={a.id} className="panel">
                        <div className="row">
                          <h2>{date(a.created_at)}</h2>
                          <Badge status={a.status} />
                        </div>
                        {info}
                        <div className="actions">
                          <button onClick={() => open(a.run_id)}>
                            Inspect run
                          </button>
                          {a.status === "pending" &&
                            ["deny", "approve"].map((action) => {
                              const title =
                                action === "deny" ? "Deny" : "Approve";
                              return (
                                <button
                                  key={action}
                                  className={
                                    action === "approve" ? "primary" : ""
                                  }
                                  onClick={() =>
                                    confirmAction(title, info, () =>
                                      api(
                                        "approvals/" + a.id + "/" + action,
                                        "POST",
                                      ),
                                    )
                                  }
                                >
                                  {title}
                                </button>
                              );
                            })}
                        </div>
                      </section>
                    );
                  })}
                  {pager(50, approvals.length === 50)}
                </>
              )}
              {page === "Tools" &&
                tools.map((t) => (
                  <section className="panel" key={t.name}>
                    <div className="row">
                      <h2>{t.name}</h2>
                      <Badge status={t.enabled ? "enabled" : "disabled"} />
                    </div>
                    <p>{t.description}</p>
                    <details>
                      <summary>Input schema</summary>
                      <pre>{json(t.parameters)}</pre>
                    </details>
                  </section>
                ))}
              {page === "API keys" && (
                <>
                  {!keys.length && (
                    <div className="panel empty">No API keys issued.</div>
                  )}
                  {keys.map((k) => (
                    <section className="panel" key={k.id}>
                      <div className="row">
                        <h2>{k.name}</h2>
                        {k.revoked_at ? (
                          <Badge status="revoked" />
                        ) : (
                          <button
                            onClick={() =>
                              confirmAction(
                                "Revoke key",
                                <p>Revoke {k.name} permanently?</p>,
                                () => api("api-keys/" + k.id, "DELETE"),
                              )
                            }
                          >
                            Revoke
                          </button>
                        )}
                      </div>
                      <p>{k.scopes.join(" · ")}</p>
                      <code>{k.id}</code>
                    </section>
                  ))}
                </>
              )}
              {page === "Observability" && (
                <Metrics api={api} tick={tick} queued={d.queued} />
              )}
              {page === "Models" && (
                <>
                  <Metrics api={api} tick={tick} queued={d.queued} compact />
                  <section className="panel">
                    <h2>Ollama · qwen3:4b</h2>
                    <p>
                      Default model for local tasks. The incident workflow uses
                      deterministic checks.
                    </p>
                    <h2>Groq · optional routing</h2>
                    <p>
                      Available only to opted-in workers for eligible text
                      tasks.
                    </p>
                  </section>
                  <section className="panel">
                    <h2>
                      Reported usage across the latest {d.runs.length} runs
                    </h2>
                    <p>
                      All providers combined. Runs without reported usage are
                      excluded.
                    </p>
                    <div className="row line">
                      Input tokens
                      <b>
                        {d.runs
                          .reduce((n, r) => n + (r.usage?.input_tokens ?? 0), 0)
                          .toLocaleString()}
                      </b>
                    </div>
                    <div className="row line">
                      Output tokens
                      <b>
                        {d.runs
                          .reduce(
                            (n, r) => n + (r.usage?.output_tokens ?? 0),
                            0,
                          )
                          .toLocaleString()}
                      </b>
                    </div>
                    <button onClick={() => go("Runs")}>
                      Inspect run durations
                    </button>
                  </section>
                </>
              )}
              {page === "Audit log" && (
                <section className="panel">
                  <h2>Latest security and execution events</h2>
                  <AuditList events={audit} />
                </section>
              )}
              {page === "Settings" && (
                <section className="panel">
                  <h2>Execution defaults</h2>
                  <p>
                    Ollama · qwen3:4b · local by default. Hosted inference
                    requires per-run consent and an opted-in worker.
                  </p>
                  <p>
                    Incident lab configuration · {d.lab ? "Enabled" : "Off"}
                  </p>
                  <p>Change execution limits and permissions for each agent.</p>
                  <button onClick={() => go("Agents")}>Manage agents</button>
                </section>
              )}
            </>
          )}
        </article>
      </main>
      {modal && (
        <Popup
          title={modal.title}
          busy={busy}
          close={() => {
            show(undefined);
            fail("");
          }}
        >
          {alert}
          {modal.run ? (
            <Details
              follow={
                thread && thread.id === modal.run
                  ? (answer) => {
                      const clip = (s: string, n: number) =>
                        Array.from(s).length > n
                          ? Array.from(s).slice(0, n).join("") + "…"
                          : s;
                      run(
                        agents.find((a) => a.id === thread.agent.id) ??
                          thread.agent,
                        [
                          ...thread.turns,
                          {
                            question: clip(thread.question, 160),
                            answer: clip(answer, 480),
                          },
                        ].slice(-3),
                      );
                    }
                  : undefined
              }
              key={modal.run}
              token={token}
              api={api}
              id={modal.run}
              tick={tick}
            />
          ) : (
            modal.content
          )}
        </Popup>
      )}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
