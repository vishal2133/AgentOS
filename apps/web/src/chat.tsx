import { automaticRouting } from "./routing";
import { Research, References, type Source, type Selection } from "./research";
import { Workflows, type Flow, downloadDeliverable } from "./workflows";
import { useState, useEffect, useRef } from "react";
import {
  ArrowUp,
  Bot,
  Plus,
  MessagesSquare,
  History,
  Copy,
  FileText,
  Paperclip,
  X,
  Check,
} from "lucide-react";
import { type Agent, type RequestAPI, date } from "./api";
import { AnswerText, failureHelp } from "./views";
import "./chat.css";
import { extensions, extract, type Attachment } from "./documents";

type Props = {
  agents: Agent[];
  selected: string;
  select: (id: string) => void;
  api: RequestAPI;
  token: string;
  open: (id: string) => void;
  go: (page: string) => void;
};
type Thread = { id: string; title: string; updated: string };
type Turn = {
  web?: Source[];
  workflowName?: string;
  team?: string[];
  notes?: string[];
  evidence?: { name: string; location: string; text: string }[];
  files?: string[];
  id: string;
  task: string;
  answer?: string;
  provider?: "ollama" | "groq";
  status: string;
  created: string;
  error?: string;
};
type Page<T> = { items: T[]; more: boolean };
const finished = (status: string) =>
  ["completed", "failed", "cancelled"].includes(status);

export function AgentChat(props: Props) {
  const agent =
    props.agents.find((a) => a.id === props.selected) ?? props.agents[0];
  return <Workspace key={agent.id} {...props} agent={agent} />;
}
function Workspace({
  agents,
  agent,
  api,
  select,
  token,
  open,
  go,
}: Props & { agent: Agent }) {
  const path = "agents/" + agent.id + "/chats";
  const [threads, setThreads] = useState<Thread[]>([]);
  const [offset, page] = useState(0);
  const [more, setMore] = useState(false);
  const [id, choose] = useState<string>();
  const [error, fail] = useState("");
  const [version, refresh] = useState(0);
  useEffect(() => {
    let alive = true;
    api<Page<Thread>>(path + "?offset=" + offset)
      .then((res) => {
        if (!alive) return;
        setThreads(res.items);
        setMore(res.more);
        fail("");
        choose((prev) => prev ?? res.items[0]?.id ?? crypto.randomUUID());
      })
      .catch((e) => {
        if (alive) fail(e.message);
      });
    return () => {
      alive = false;
    };
  }, [api, path, offset, version]);
  return (
    <section className="chat-layout">
      <div className="thread-list">
        <label>
          Agent
          <select
            aria-label="Chat agent"
            value={agent.id}
            onChange={(e) => select(e.target.value)}
          >
            {agents.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </label>
        <button
          className="primary"
          onClick={() => {
            page(0);
            choose(crypto.randomUUID());
          }}
        >
          <Plus size={16} />
          New chat
        </button>
        <h4>
          <History size={14} />
          History
        </h4>
        {error && (
          <button onClick={() => refresh((x) => x + 1)}>
            Retry loading chats
          </button>
        )}
        <div className="threads">
          {threads.map((t) => (
            <button
              key={t.id}
              title={t.title}
              aria-pressed={id === t.id}
              onClick={() => choose(t.id)}
            >
              <span>{t.title}</span>
              <small>{date(t.updated)}</small>
            </button>
          ))}
        </div>
        {!threads.length && !error && (
          <small>Chats appear here after your first message.</small>
        )}
        {(offset > 0 || more) && (
          <div className="row">
            <button disabled={!offset} onClick={() => page(offset - 40)}>
              Newer
            </button>
            <button disabled={!more} onClick={() => page(offset + 40)}>
              Older
            </button>
          </div>
        )}
      </div>
      {id !== undefined && (
        <Conversation
          key={id}
          {...{ id, agents, agent, path, api, token, open, go }}
          saved={() => {
            page(0);
            refresh((x) => x + 1);
          }}
        />
      )}
    </section>
  );
}

function Conversation({
  agents,
  id,
  agent,
  path,
  api,
  token,
  open,
  go,
  saved,
}: Pick<Props, "agents" | "api" | "token" | "open" | "go"> & {
  id: string;
  agent: Agent;
  path: string;
  saved: () => void;
}) {
  const [research, setResearch] = useState<Selection>();
  const [flow, setFlow] = useState<Flow>();
  const [team, setTeam] = useState<string[]>([]);
  const chooser = useRef<HTMLDialogElement>(null);
  const available = agents.filter((a) => a.id !== agent.id);
  const capacity = Math.min(2, Math.max(0, agent.limits.max_iterations - 1));
  const library = path.replace(/chats$/, "knowledge");
  const modal = useRef<HTMLDialogElement>(null);
  const [books, setBooks] = useState<
    { id: string; name: string; parts: number }[]
  >([]);
  const [libraryReady, ready] = useState(false);
  const [busy, saving] = useState(false);
  const [notice, notify] = useState("");
  const [skip, skipLibrary] = useState(false);
  useEffect(() => {
    let current = true;
    api<{ items: typeof books }>(library)
      .then((res) => {
        if (current) {
          setBooks(res.items ?? []);
          ready(true);
        }
      })
      .catch(() => {
        if (current) notify("Could not load knowledge base.");
      });
    return () => {
      current = false;
    };
  }, [api, library]);
  async function updateBooks(files?: File[], remove?: string) {
    saving(true);
    notify("");
    try {
      const documents = files ? await extract(files, []) : undefined;
      const res = await api<{ items: typeof books }>(library, "POST", {
        documents,
        remove,
      });
      setBooks(res.items);
      notify(
        remove ? "Removed from future searches." : "Saved for future chats.",
      );
    } catch (e) {
      notify(
        (e as Error).message +
          " Check for duplicate names and the 20-file limit.",
      );
    } finally {
      saving(false);
    }
  }
  const thread = useRef(id || crypto.randomUUID()).current;
  const [turns, set] = useState<Turn[]>([]);
  const [loading, load] = useState(true);
  const [more, setMore] = useState(false);
  const [text, edit] = useState("");
  const [error, fail] = useState("");
  const [sending, send] = useState(false);
  const [attachments, attach] = useState<Attachment[]>([]);
  const [reading, read] = useState(false);
  const [fileError, fileFail] = useState("");
  const picker = useRef<HTMLInputElement>(null);
  async function addFiles(files: File[]) {
    if (research) return;
    if (!files.length || reading || sending) return;
    read(true);
    fileFail("");
    try {
      attach(await extract(files, attachments));
      box.current?.focus();
    } catch (e) {
      fileFail((e as Error).message);
    } finally {
      read(false);
    }
  }
  const [retry, again] = useState(0);
  const [copied, copy] = useState("");
  const box = useRef<HTMLTextAreaElement>(null);
  const feed = useRef<HTMLDivElement>(null);
  const pin = useRef(true);
  const pending = useRef<{ key: string; body: string } | undefined>(undefined);
  const last = turns.at(-1);
  const [cloud, allowCloud] = useState(() => automaticRouting(agent));
  const canRoute = agent.profile && agent.profile.route !== "local" &&
    (skip || (libraryReady && !books.length)) && !busy &&
    !research && !flow && !team.length && !attachments.length && !last?.files?.length;
  const route = Boolean(canRoute && cloud);
  const active = last && !finished(last.status) ? last.id : "";
  const history = path + "?thread=" + thread;
  useEffect(() => {
    let alive = true;
    load(true);
    api<Page<Turn>>(history)
      .then((res) => {
        if (!alive) return;
        set(res.items.reverse());
        setMore(res.more);
        fail("");
        load(false);
      })
      .catch((e) => {
        if (alive) fail(e.message);
      });
    return () => {
      alive = false;
    };
  }, [api, history, retry]);
  useEffect(() => {
    if (!active) return;
    const control = new AbortController();
    let timer: number;
    let failures = 0;
    async function watch() {
      try {
        const response = await fetch("/v1/runs/" + active + "/chat", {
          headers: { Authorization: "Bearer " + token },
          signal: control.signal,
          cache: "no-store",
        });
        if (!response.ok || !response.body) throw Error();
        const reader = response.body
          .pipeThrough(new TextDecoderStream())
          .getReader();
        let partial = "";
        while (!control.signal.aborted) {
          const { done, value } = await reader.read();
          if (done) break;
          const lines = (partial + value).split("\n");
          partial = lines.pop()!;
          for (const line of lines) {
            const next: Turn = JSON.parse(line);
            if (control.signal.aborted || next.id !== active) return;
            failures = 0;
            fail("");
            set((prev) => prev.map((t) => (t.id === active ? next : t)));
            if (finished(next.status)) return;
          }
        }
      } catch {
        if (control.signal.aborted) return;
        if (++failures >= 4) {
          fail(
            "Connection interrupted. Reload this chat to recover the saved run.",
          );
          return;
        }
      }
      if (!control.signal.aborted)
        timer = window.setTimeout(watch, failures ? 1000 * failures : 200);
    }
    watch();
    return () => {
      control.abort();
      clearTimeout(timer);
    };
  }, [active, token, retry]);
  useEffect(() => {
    if (pin.current && feed.current)
      feed.current.scrollTop = feed.current.scrollHeight;
  }, [turns]);
  async function submit() {
    const task =
      text.trim() ||
      (attachments.length
        ? "Review the attached material according to your role. Cite the relevant sources."
        : "");
    if (!task || sending || active || loading || reading) return;
    const body = {
      thread,
      task,
      skipKnowledge: skip || route,
      allowGroq: route || undefined,
      research,
      workflowID: flow?.id,
      team: team.length ? team : undefined,
      parent: last?.id ?? "",
      documents: attachments.length ? attachments : undefined,
    };
    const encoded = JSON.stringify(body);
    if (new TextEncoder().encode(task).length > 2400) {
      fail("Keep your message under 2,400 UTF-8 bytes.");
      return;
    }
    if (pending.current?.body !== encoded)
      pending.current = { body: encoded, key: crypto.randomUUID() };
    send(true);
    fail("");
    try {
      const res = await api<{ run_id: string }>(
        path,
        "POST",
        body,
        pending.current.key,
      );
      pending.current = undefined;
      pin.current = true;
      edit("");
      attach([]);
      setResearch(undefined);
      fileFail("");
      set((prev) => [
        ...prev,
        {
          id: res.run_id,
          task,
          status: "queued",
          files: attachments.length
            ? attachments.map((a) => a.name)
            : last?.files,
          created: new Date().toISOString(),
        },
      ]);
      saved();
    } catch (e) {
      fail((e as Error).message);
    } finally {
      send(false);
      requestAnimationFrame(() => box.current?.focus());
    }
  }
  return (
    <div
      className="dialogue"
      onDragOver={(e) => {
        e.preventDefault();
      }}
      onDrop={(e) => {
        e.preventDefault();
        addFiles(Array.from(e.dataTransfer.files));
      }}
    >
      <div className="chat-head">
        <Bot size={21} />
        <b>{agent.name}</b>
        <Research
          api={api}
          path={path}
          selected={research}
          blocked={
            !!(
              sending ||
              reading ||
              loading ||
              active ||
              team.length ||
              flow ||
              attachments.length ||
              last?.files?.length
            )
          }
          onSelect={(value) => {
            setResearch(value);
            if (!text.trim())
              edit(
                "Compare the selected sources. Cite the evidence, identify disagreements and flag anything you cannot verify.",
              );
          }}
        />
        <Workflows
          api={api}
          lead={agent}
          others={available}
          selected={flow}
          disabled={sending || !!research}
          select={(f) => {
            setFlow(f);
            if (f) setTeam([]);
          }}
        />
        <button
          className="kb-open"
          disabled={!!flow || !!research}
          onClick={() => chooser.current?.showModal()}
        >
          Team{team.length ? " (" + (team.length + 1) + ")" : ""}
        </button>
        <dialog className="kb-dialog" ref={chooser}>
          <button
            style={{ float: "right" }}
            onClick={() => chooser.current?.close()}
          >
            Done
          </button>
          <h2>Build a team</h2>
          <p>
            <strong>{agent.name}</strong> leads this chat and combines the
            recommendations into one response.
          </p>
          <p>
            Choose up to {capacity} specialists. Each gets your current question
            and {skip ? "no saved references" : "its own saved references"}.
            Only the lead sees chat history and attachments.
          </p>
          {!available.length && (
            <p>Create another agent from Templates to collaborate.</p>
          )}
          {!capacity && (
            <p>Increase the lead's iteration limit to at least two.</p>
          )}
          {available.map((a) => (
            <label key={a.id} className="team-option">
              <input
                type="checkbox"
                checked={team.includes(a.id)}
                disabled={
                  sending || (!team.includes(a.id) && team.length >= capacity)
                }
                onChange={(e) =>
                  setTeam(
                    e.target.checked
                      ? [...team, a.id]
                      : team.filter((id) => id !== a.id),
                  )
                }
              />
              <span>{a.name}</span>
            </label>
          ))}
          <p>
            Local Qwen runs each role in sequence under the lead's shared
            budget. Tools are off. Selection lasts until you leave this chat.
          </p>
          <button
            disabled={!team.length || sending}
            onClick={() => setTeam([])}
          >
            Use lead only
          </button>
        </dialog>
        <button className="kb-open" onClick={() => modal.current?.showModal()}>
          Knowledge ({books.length})
        </button>
        <dialog
          ref={modal}
          className="kb-dialog"
          onDrop={(e) => {
            e.stopPropagation();
            e.preventDefault();
            if (!busy) updateBooks(Array.from(e.dataTransfer.files));
          }}
        >
          <button
            style={{ float: "right" }}
            onClick={() => modal.current?.close()}
          >
            Done
          </button>
          <h2>Knowledge base</h2>
          <p>
            Save reference material for {agent.name} across chats. Extracted
            text stays in local PostgreSQL. Remove secrets before adding files.
          </p>
          <label>
            <input
              type="checkbox"
              checked={!skip}
              onChange={(e) => skipLibrary(!e.target.checked)}
            />{" "}
            Search this library in this chat
          </label>
          <p>
            Drop files here or select up to 3 at once. Chat attachments take
            priority.
          </p>
          <input
            aria-label="Add knowledge files"
            type="file"
            accept={extensions}
            multiple
            disabled={busy || books.length >= 20}
            onChange={(e) => {
              const files = Array.from(e.target.files ?? []);
              e.target.value = "";
              if (files.length) updateBooks(files);
            }}
          />
          <p role="status">{busy ? "Processing files..." : notice}</p>
          {books.map((book) => (
            <div className="kb-book" key={book.id}>
              <span>
                {book.name} · {book.parts} passages
              </span>
              <button
                disabled={busy}
                onClick={() => {
                  if (
                    confirm(
                      "Remove " +
                        book.name +
                        " from future searches? Past chats keep their excerpts.",
                    )
                  )
                    updateBooks(undefined, book.id);
                }}
              >
                Remove
              </button>
            </div>
          ))}
          <p>
            {books.length} of 20 files. Removing a file leaves previously
            retrieved excerpts in chat history.
          </p>
        </dialog>
        <small>Local · {agent.model_config.model}</small>
      </div>
      {research && (
        <div className="flow-active">
          <span>
            {research.picks.length} web sources / This message only / Local
            analysis
          </span>
          <button disabled={sending} onClick={() => setResearch(undefined)}>
            Clear sources
          </button>
        </div>
      )}
      {flow && (
        <div className="flow-active">
          <span>
            <strong>{flow.name}</strong> / Draft, review and final edit on every
            message
          </span>
          <button disabled={sending} onClick={() => setFlow(undefined)}>
            Turn off
          </button>
        </div>
      )}
      <div
        className="transcript"
        ref={feed}
        onScroll={(e) => {
          const v = e.currentTarget;
          pin.current = v.scrollHeight - v.clientHeight - v.scrollTop < 90;
        }}
      >
        {more && (
          <button
            className="link"
            disabled={loading}
            onClick={async () => {
              load(true);
              const height = feed.current?.scrollHeight ?? 0;
              try {
                const res = await api<Page<Turn>>(
                  history + "&offset=" + turns.length,
                );
                pin.current = false;
                set((prev) => [...res.items.reverse(), ...prev]);
                setMore(res.more);
                requestAnimationFrame(() => {
                  if (feed.current)
                    feed.current.scrollTop = feed.current.scrollHeight - height;
                });
              } catch (e) {
                fail((e as Error).message);
              } finally {
                load(false);
              }
            }}
          >
            Load earlier messages
          </button>
        )}
        {!turns.length && !loading && (
          <div className="chat-empty">
            <MessagesSquare size={34} />
            <h2>Start a conversation</h2>
            <p>
              {agent.instructions.slice(0, 220)}
              {agent.instructions.length > 220 ? "…" : ""}
            </p>
          </div>
        )}
        {turns.map((t) => (
          <div className="turn" key={t.id}>
            <div className="question">
              {t.files?.map((f, i) => (
                <span className="chat-file" key={f}>
                  <FileText size={14} />
                  {i + 1}. {f}
                </span>
              ))}
              {t.task}
            </div>
            <div className="reply-name">
              <Bot size={17} />
              {agent.name}
              <small>{date(t.created)}</small>
            </div>
            {!!t.team?.length && (
              <details className="kb-results">
                <summary>
                  {t.workflowName
                    ? t.workflowName +
                      " / " +
                      (finished(t.status)
                        ? t.status === "completed"
                          ? "Delivered"
                          : "Stopped"
                        : ["Drafting", "Reviewing", "Finalizing"][
                            t.notes?.length ?? 0
                          ])
                    : "Team contributions (" +
                      (t.notes?.length ?? 0) +
                      "/" +
                      t.team.length +
                      ")"}
                </summary>
                {t.team.map((name, i) => (
                  <section key={name}>
                    <strong>
                      {t.workflowName
                        ? i === 0
                          ? "Draft / "
                          : "Review / "
                        : ""}
                      {name}
                    </strong>
                    {t.notes?.[i] ? (
                      <AnswerText text={t.notes[i]} />
                    ) : (
                      <p>
                        {finished(t.status)
                          ? "No contribution recorded"
                          : "Pending"}
                      </p>
                    )}
                  </section>
                ))}
              </details>
            )}
            {t.workflowName && t.answer && <h4>Final deliverable</h4>}
            {t.answer && <AnswerText text={t.answer} sources={t.web} />}
            {t.web && t.answer && t.status === "completed" && (
              <References items={t.web} answer={t.answer} />
            )}
            {t.workflowName && t.answer && t.status === "completed" && (
              <button
                className="kb-open"
                onClick={() => downloadDeliverable(t.answer!)}
              >
                Download Markdown
              </button>
            )}
            {!!t.evidence?.length && t.status === "completed" && (
              <details className="kb-results">
                <summary>Knowledge sources ({t.evidence.length})</summary>
                {t.evidence
                  .map((entry, i) => ({
                    entry,
                    id: "K" + (i + 1),
                    cited: t.answer?.includes("[K" + (i + 1) + "]"),
                  }))
                  .sort((a, b) => Number(b.cited) - Number(a.cited))
                  .map(({ entry, id, cited }) => (
                    <details key={id}>
                      <summary>
                        [{id}] {entry.name} · {entry.location}{" "}
                        {cited ? " · Cited" : ""}
                      </summary>
                      <pre>{entry.text}</pre>
                    </details>
                  ))}
              </details>
            )}
            {t.status === "waiting_approval" ? (
              <button onClick={() => go("Approvals")}>
                Review pending approval
              </button>
            ) : !finished(t.status) ? (
              <small className="generating" role="status">
                {t.status === "queued"
                  ? "Queued"
                  : t.status === "retry_wait"
                    ? "Retrying"
                    : t.answer
                      ? "Writing…"
                      : "Thinking…"}
              </small>
            ) : (
              t.status !== "completed" && (
                <p role="alert">
                  {failureHelp[t.error ?? ""] ??
                    "The run stopped. Check its details before retrying."}
                </p>
              )
            )}
            <div className="response-actions">
              {t.provider && <small>{t.provider === "groq" ? "Groq" : "Local Qwen"}</small>}
              <button className="link" onClick={() => open(t.id)}>
                Run details
              </button>
              {t.answer && t.status === "completed" && (
                <button
                  className="link"
                  onClick={async () => {
                    try {
                      await navigator.clipboard.writeText(t.answer!);
                      copy(t.id);
                      window.setTimeout(() => copy(""), 1800);
                    } catch {
                      fail("Copy unavailable. Select the answer to copy it.");
                    }
                  }}
                >
                  {copied === t.id ? <Check size={14} /> : <Copy size={14} />}
                  Copy
                </button>
              )}
            </div>
          </div>
        ))}
      </div>
      {error && (
        <div role="alert">
          {error}{" "}
          <button onClick={() => again((x) => x + 1)}>Reload chat</button>
        </div>
      )}
      <div className="file-panel">
        {reading && <small role="status">Extracting text locally…</small>}
        {fileError && (
          <div role="alert">
            {fileError}
            <button
              aria-label="Dismiss file error"
              onClick={() => fileFail("")}
            >
              <X size={14} />
            </button>
          </div>
        )}
        {attachments.map((file, i) => (
          <div key={file.name} className="file-row">
            <details>
              <summary>
                {file.name} ·{" "}
                {file.pages.length > 1 ? file.pages.length + " pages · " : ""}
                Preview text
              </summary>
              {file.pages.some((p) => !p.trim()) && (
                <p>Some pages contain no readable text.</p>
              )}
              <pre>
                {file.pages
                  .map((p, n) =>
                    file.pages.length > 1 ? "Page " + (n + 1) + "\n" + p : p,
                  )
                  .join("\n\n")}
              </pre>
            </details>
            <button
              type="button"
              aria-label={"Remove " + file.name}
              disabled={reading || sending}
              onClick={() => attach(attachments.filter((_, j) => j !== i))}
            >
              <X size={15} />
            </button>
          </div>
        ))}
        {!attachments.length && !!last?.files?.length && (
          <small>
            Using {last.files.join(", ")}. Attach new files to replace them, or
            start a new chat.
          </small>
        )}
      </div>
      <form
        className="composer"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <input
          ref={picker}
          type="file"
          hidden
          multiple
          accept={extensions}
          onChange={(e) => {
            addFiles(Array.from(e.target.files ?? []));
            e.target.value = "";
          }}
        />
        <button
          type="button"
          className="attach-button"
          aria-label="Attach files"
          title="Attach PDF, DOCX, text or code (up to 3 files, 10 MB each)"
          disabled={!!research || reading || sending || attachments.length >= 3}
          onClick={() => picker.current?.click()}
        >
          <Paperclip size={19} />
        </button>
        <textarea
          ref={box}
          aria-label="Message agent"
          value={text}
          readOnly={sending}
          rows={2}
          maxLength={2400}
          placeholder={
            attachments.length
              ? "Ask about your files or send for a review…"
              : "Message " + agent.name + "…"
          }
          onChange={(e) => edit(e.target.value)}
          onKeyDown={(e) => {
            if (
              e.key === "Enter" &&
              !e.shiftKey &&
              !e.nativeEvent.isComposing
            ) {
              e.preventDefault();
              submit();
            }
          }}
        />
        <button
          className="primary"
          aria-label="Send message"
          disabled={
            loading ||
            sending ||
            reading ||
            !!active ||
            (!text.trim() && !attachments.length)
          }
        >
          <ArrowUp size={19} />
        </button>
      </form>
      <small className="chat-hint">
        {canRoute && (
          <label>
            <select aria-label="Chat routing" value={cloud ? "profile" : "local"}
              disabled={sending || !!active} onChange={(event) => allowCloud(event.target.value === "profile")}>
              <option value="profile">{agent.profile?.route === "groq" ? "Prefer Groq" : "Auto-select Qwen or Groq"}</option>
              <option value="local">Local Qwen with history</option>
            </select>{" "}
            {route && "Groq may receive this message and agent instructions. History stays local."}
          </label>
        )}
        {route ? "" : research
          ? "Web report / Tools and knowledge base off"
          : attachments.length || last?.files?.length
            ? "Extracted text saved locally · Tools off · Long files use selected excerpts"
            : team.length
              ? "Working with " +
                team
                  .map((id) => available.find((a) => a.id === id)?.name)
                  .join(", ") +
                " / Tools off"
              : books.length && !skip
                ? "Searching agent knowledge · Local only · Tools off"
                : "Attach PDF, DOCX, text or code · Shift + Enter for a new line"}
      </small>
    </div>
  );
}
