import { useRef, useState, type FormEvent } from "react";
import { automaticRouting } from "./routing";
import { VoiceInput } from "./voice";
import { type Agent, type Tool, type RequestAPI } from "./api";
export function submit(fn: (data: FormData) => void) {
  return (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    fn(new FormData(e.currentTarget));
  };
}
type Save = (action: () => Promise<void>) => void;
const limits: [string, string, number, number, number][] = [
  ["max_iterations", "Iterations", 1, 10, 6],
  ["max_tool_calls", "Tool calls", 0, 15, 8],
  ["timeout_seconds", "Timeout (s)", 1, 180, 90],
  ["token_budget", "Token budget", 1, 32768, 8192],
  ["max_retries", "Retries", 0, 3, 1],
];
export function AgentForm({
  agent,
  api,
  save,
}: {
  agent?: Agent;
  api: RequestAPI;
  save: Save;
}) {
  return (
    <form
      onSubmit={submit((f) =>
        save(async () => {
          const body = {
            name: f.get("name"),
            instructions: f.get("instructions"),
            limits: Object.fromEntries(
              limits.map(([key]) => [key, Number(f.get(key))]),
            ),
          };
          await api(
            agent ? "agents/" + agent.id : "agents",
            agent ? "PATCH" : "POST",
            body,
          );
        }),
      )}
    >
      <label>
        Name
        <input name="name" defaultValue={agent?.name} required maxLength={80} />
      </label>
      <label>
        Instructions
        <textarea
          name="instructions"
          defaultValue={agent?.instructions}
          required
          maxLength={3000}
        />
      </label>
      <label>
        Model
        <select disabled>
          <option>Ollama · qwen3:4b</option>
        </select>
      </label>
      <div className="fields">
        {limits.map(([key, label, min, max, value]) => (
          <label key={key}>
            {label}
            <input
              type="number"
              required
              name={key}
              min={min}
              max={max}
              defaultValue={agent?.limits[key] ?? value}
            />
          </label>
        ))}
      </div>
      {!agent && (
        <p>
          New agents start without tool access. Configure permissions under
          Agents.
        </p>
      )}
      <button className="primary">Save agent</button>
    </form>
  );
}
export function Policy({
  agent,
  tools,
  grants,
  api,
  save,
}: {
  agent: Agent;
  tools: Tool[];
  grants: Record<string, string>;
  api: RequestAPI;
  save: Save;
}) {
  const [values, set] = useState(grants);
  const labReader = agent.name.toLowerCase() === "devops incident investigator";
  const allowed = (name: string) => !agent.profile || (labReader && [
    "get_container_status", "get_application_logs", "get_resource_metrics",
    "check_service_health", "check_dependency_health",
  ].includes(name));
  return (
    <form
      onSubmit={submit(() =>
        save(async () => {
          const names = (mode: string) =>
            tools
              .filter((t) => allowed(t.name) && values[t.name] === mode && t.enabled)
              .map((t) => t.name);
          await api("agents/" + agent.id + "/policies", "PUT", {
            allow: names("allow"),
            require_approval: names("review"),
          });
        }),
      )}
    >
      <p>
        Replace the full policy for {agent.name}. Disabled tools lose their
        grants.
      </p>
      <button
        type="button"
        disabled={!!agent.profile && !labReader}
        onClick={() =>
          set(
            Object.fromEntries(
              tools
                .filter((t) => allowed(t.name) && t.name !== "check_health")
                .map((t) => [
                  t.name,
                  t.name === "restart_test_container" ? "review" : "allow",
                ]),
            ),
          )
        }
      >
        {labReader ? "Use read-only lab diagnostics" : "Use incident lab permissions"}
      </button>
      {tools.map((t) => (
        <label className="row" key={t.name}>
          {t.name}
          <select
            disabled={!t.enabled || !allowed(t.name)}
            value={t.enabled && allowed(t.name) ? values[t.name] || "deny" : "deny"}
            onChange={(e) => set({ ...values, [t.name]: e.target.value })}
          >
            <option value="deny">Deny</option>
            {t.name !== "restart_test_container" && (
              <option value="allow">Allow</option>
            )}
            <option value="review">Approval</option>
          </select>
        </label>
      ))}
      <button className="primary">Save permissions</button>
    </form>
  );
}
export type Turn = { question: string; answer: string };
export type Conversation = { agent: Agent; turns: Turn[]; question: string };
export function RunForm({
  turns = [],
  agents,
  initial,
  lab,
  api,
  save,
  opened,
}: {
  agents: Agent[];
  initial?: Agent;
  lab: boolean;
  api: RequestAPI;
  save: Save;
  opened: (id: string, conversation?: Conversation) => void;
  turns?: Turn[];
}) {
  const [agent, set] = useState(initial || agents[0]);
  const [mode, choose] = useState(!turns.length && automaticRouting(agent) ? "profile" : "local");
  const [listening, lock] = useState(false);
  const [memory, remember] = useState(turns);
  const task = useRef<HTMLTextAreaElement>(null);
  const [key] = useState(() => crypto.randomUUID());
  return (
    <form
      onSubmit={submit(
        (f) =>
          !listening &&
          save(async () => {
            const question = String(f.get("task")).trim();
            const data = {
              task: question,
              ...(mode === "local" && memory.length
                ? { context: { conversation: memory } }
                : {}),
              ...(mode === "incident"
                ? { workflow: "incident" }
                : mode === "profile" ? {allowGroq: true} : mode === "groq"
                  ? { fallback: "groq" }
                  : {}),
            };
            if (new TextEncoder().encode(JSON.stringify(data)).length > 4096)
              throw Error(
                "Run exceeds 4096 bytes. Shorten the task or remove earlier exchanges.",
              );
            const result = await api<{ run_id: string }>(
              "agents/" + agent.id + "/runs",
              "POST",
              data,
              key,
            );
            opened(
              result.run_id,
              mode === "local" ? { agent, turns: memory, question } : undefined,
            );
          }),
      )}
    >
      <label>
        Agent
        <select
          value={agent.id}
          disabled={listening}
          onChange={(e) => {
            const next = agents.find((a) => a.id === e.target.value)!;
            set(next);
            remember([]);
            choose(automaticRouting(next) ? "profile" : "local");
          }}
        >
          {agents.map((a) => (
            <option value={a.id} key={a.id}>
              {a.name}
            </option>
          ))}
        </select>
      </label>
      <label>
        Execution
        <select
          disabled={listening}
          value={mode}
          onChange={(e) => {
            remember([]);
            choose(e.target.value);
          }}
        >
          {agent.profile && agent.profile.route !== "local" && (
            <option value="profile">{agent.profile.route === "auto" ? "Auto-select Qwen or Groq" : "Prefer Groq"}</option>
          )}
          <option value="local">Local · Qwen3 4B</option>
          <option
            value="incident"
            disabled={
              !lab ||
              (!!agent.profile && agent.name.toLowerCase() !== "devops incident investigator") ||
              agent.limits.max_tool_calls < 8 ||
              agent.limits.max_iterations < 4
            }
          >
            Incident lab · requires lab and 8 calls / 4 turns
          </option>
          <option
            value="groq"
            disabled={
              agent.limits.max_tool_calls !== 0 ||
              agent.limits.max_retries < 1 ||
              agent.limits.max_iterations < 2
            }
          >
            Allow Groq fallback · text only
          </option>
        </select>
      </label>
      {mode === "profile" && (
        <label>
          Groq may receive this task and agent instructions. Tools and history are off.
        </label>
      )}
      {mode === "groq" && (
        <label>
          <input type="checkbox" required /> I authorize sending this task and
          agent instructions to Groq if local inference fails.
        </label>
      )}
      {mode === "incident" && (
        <p>
          Check incident permissions before submitting. A restart requires
          approval.
        </p>
      )}
      {memory.length > 0 && (
        <div className="voice">
          <strong>Conversation · {memory.length}</strong>
          <button
            type="button"
            disabled={listening}
            onClick={() => remember([])}
          >
            Remove context
          </button>
          <details style={{ width: "100%", overflowWrap: "anywhere" }}>
            <summary>Review earlier text sent with this task</summary>
            {memory.map((turn, i) => (
              <div key={i}>
                <p>You · {turn.question}</p>
                <p>Agent · {turn.answer}</p>
              </div>
            ))}
          </details>
        </div>
      )}
      <label>
        Task
        <textarea
          key={mode}
          required
          name="task"
          ref={task}
          readOnly={listening || mode === "incident"}
          defaultValue={
            mode === "incident"
              ? "Investigate the demo backend HTTP 500 incident"
              : ""
          }
        />
      </label>
      {mode === "local" && (
        <VoiceInput
          key={agent.id}
          submitVoice={
            agent.limits.max_tool_calls === 0
              ? () => task.current?.form?.requestSubmit()
              : undefined
          }
          lock={lock}
          append={(text) => {
            const field = task.current!;
            field.value +=
              (field.value && !/\s$/.test(field.value) ? " " : "") + text;
            field.focus();
          }}
        />
      )}
      <button disabled={listening} className="primary">
        Submit run
      </button>
    </form>
  );
}
export function KeyForm({ issue }: { issue: (data: FormData) => void }) {
  return (
    <form onSubmit={submit(issue)}>
      <label>
        Name
        <input name="name" required maxLength={80} />
      </label>
      {[
        "identity:read",
        "agents:read",
        "agents:write",
        "runs:submit",
        "runs:read",
        "runs:result",
        "tools:read",
        "keys:read",
      ].map((s) => (
        <label key={s}>
          <input type="checkbox" name="scopes" value={s} /> {s}
        </label>
      ))}
      <p>
        Select at least one scope. Agent write access requires read access too.
      </p>
      <button className="primary">Generate key</button>
    </form>
  );
}
