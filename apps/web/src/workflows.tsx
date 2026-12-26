import { useRef, useState } from "react";
import type { Agent, RequestAPI } from "./api";

export type Flow = {
  id: string;
  name: string;
  author: string;
  reviewer: string;
};
type Library = { items: Flow[]; created?: string };

export function Workflows({
  api,
  lead,
  others,
  selected,
  select,
  disabled,
}: {
  api: RequestAPI;
  lead: Agent;
  others: Agent[];
  selected?: Flow;
  select: (f?: Flow) => void;
  disabled: boolean;
}) {
  const modal = useRef<HTMLDialogElement>(null);
  const [flows, list] = useState<Flow[]>([]);
  const [name, rename] = useState("");
  const [author, write] = useState("");
  const [reviewer, review] = useState("");
  const [busy, wait] = useState(false);
  const [error, fail] = useState("");
  const label = (id: string) => others.find((a) => a.id === id)?.name;
  const ready = others.length >= 2 && lead.limits.max_iterations >= 3;
  function useFlow(f?: Flow) {
    select(f);
    modal.current?.close();
  }
  async function sync(body?: object) {
    wait(true);
    fail("");
    try {
      const response = await api<Library>(
        "agents/" + lead.id + "/workflows",
        body ? "POST" : "GET",
        body,
      );
      list(response.items);
      if (selected && !response.items.some((f) => f.id === selected.id))
        select();
      if (response.created) {
        rename("");
        useFlow(response.items.find((f) => f.id === response.created));
      }
    } catch (e) {
      fail((e as Error).message);
    } finally {
      wait(false);
    }
  }
  return (
    <>
      <button
        className="kb-open"
        aria-pressed={!!selected}
        disabled={disabled || busy}
        onClick={() => {
          modal.current?.showModal();
          sync();
        }}
      >
        Workflows
      </button>
      <dialog className="kb-dialog flow" ref={modal}>
        <button
          style={{ float: "right" }}
          disabled={busy}
          onClick={() => modal.current?.close()}
        >
          Close
        </button>
        <h2>Workflows</h2>
        <p>
          One request runs three stages. Only the final editor sees your chat
          history and attachments. The reviewer receives the draft. Each stage
          can use its own knowledge base. Tools stay off.
        </p>
        {busy && <p>Loading…</p>}
        {error && <p role="alert">{error}</p>}
        {flows.map((f) => (
          <div className="kb-book" key={f.id}>
            <span>
              <strong>{f.name}</strong>
              <br />
              {label(f.author) ?? "Unavailable"} →{" "}
              {label(f.reviewer) ?? "Unavailable"} → {lead.name}
            </span>
            <button
              disabled={
                busy || !ready || !label(f.author) || !label(f.reviewer)
              }
              onClick={() => useFlow(f)}
            >
              Use
            </button>
            <button
              disabled={busy}
              onClick={() => {
                if (
                  confirm(
                    "Delete this workflow? Previous runs will remain saved.",
                  )
                )
                  sync({ remove: f.id });
              }}
            >
              Delete
            </button>
          </div>
        ))}
        {selected && (
          <button disabled={busy} onClick={() => useFlow()}>
            Turn off workflow
          </button>
        )}
        {ready ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!busy) sync({ name: name.trim(), author, reviewer });
            }}
          >
            <h3>New workflow</h3>
            <label>
              Workflow name
              <input
                required
                maxLength={80}
                value={name}
                placeholder="Interview prep plan"
                onChange={(e) => rename(e.target.value)}
              />
            </label>
            <label>
              1. Draft
              <select
                required
                value={author}
                onChange={(e) => write(e.target.value)}
              >
                <option value="">Choose an author</option>
                {others.map((a) => (
                  <option key={a.id} value={a.id} disabled={reviewer === a.id}>
                    {a.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              2. Review
              <select
                required
                value={reviewer}
                onChange={(e) => review(e.target.value)}
              >
                <option value="">Choose a reviewer</option>
                {others.map((a) => (
                  <option key={a.id} value={a.id} disabled={author === a.id}>
                    {a.name}
                  </option>
                ))}
              </select>
            </label>
            <p>
              3. Final edit · <strong>{lead.name}</strong>
            </p>
            <button
              className="primary"
              disabled={
                busy ||
                !name.trim() ||
                !author ||
                !reviewer ||
                flows.length >= 20
              }
            >
              Save and use
            </button>
          </form>
        ) : (
          <p>
            Create three distinct agents and set the editor's iteration limit to
            at least three.
          </p>
        )}
      </dialog>
    </>
  );
}

export function downloadDeliverable(text: string) {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(
    new Blob([text], { type: "text/markdown;charset=utf-8" }),
  );
  link.download = "deliverable.md";
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}
