import { useRef, useState } from "react";
import type { RequestAPI } from "./api";
import { downloadDeliverable } from "./workflows";

export type Source = {
  title: string;
  publisher: string;
  link: string;
  text: string;
  date?: string;
  kind: string;
};
type Results = { id: string; items: Source[]; failed: string[] };
export type Selection = { id: string; picks: number[] };
function SourceLink({ item, index }: { item: Source; index?: number }) {
  return (
    <a href={item.link} rel="noopener noreferrer" target="_blank">
      {index !== undefined ? "[W" + (index + 1) + "] " : ""}
      {item.title}
    </a>
  );
}

export function Research({
  api,
  path,
  onSelect,
  blocked,
  selected,
}: {
  api: RequestAPI;
  path: string;
  onSelect: (value: Selection) => void;
  blocked: boolean;
  selected?: Selection;
}) {
  const modal = useRef<HTMLDialogElement>(null);
  const [query, type] = useState("");
  const [busy, wait] = useState(false);
  const [data, set] = useState<Results>();
  const [picks, pick] = useState<number[]>([]);
  const [error, fail] = useState("");
  async function search() {
    if (!query.trim() || busy) return;
    wait(true);
    fail("");
    set(undefined);
    pick([]);
    try {
      const res = await api<Results>(
        path.replace(/chats$/, "research"),
        "POST",
        { query: query.trim() },
      );
      set(res);
    } catch (e) {
      fail((e as Error).message);
    } finally {
      wait(false);
    }
  }
  return (
    <>
      <button className="kb-open" onClick={() => modal.current?.showModal()}>
        Research
      </button>
      <dialog className="kb-dialog research" ref={modal}>
        <button
          style={{ float: "right" }}
          onClick={() => modal.current?.close()}
        >
          Close
        </button>
        <h2>Web research</h2>
        {blocked ? (
          <p>
            Use a solo chat without attachments. Turn off Team or Workflows, or
            start a new chat.
          </p>
        ) : (
          <>
            <p>
              The public query below goes to Wikipedia, Google News, Crossref,
              Europe PMC and Brave Search if configured. Keep private details in
              your chat prompt. Select results within 30 minutes. Sent reports
              keep the selected excerpts.
            </p>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                search();
              }}
            >
              <input
                aria-label="Web search query"
                placeholder="Search a public topic"
                value={query}
                disabled={busy}
                maxLength={300}
                onChange={(e) => {
                  type(e.target.value);
                  set(undefined);
                  pick([]);
                }}
              />
              <button
                className="primary"
                disabled={busy || query.trim().length < 2}
              >
                {busy ? "Searching…" : "Search web"}
              </button>
            </form>
            {error && <p role="alert">{error}</p>}
            {data && (
              <>
                {!!data.failed.length && (
                  <p>Unavailable · {data.failed.join(", ")}</p>
                )}
                {data.items.length ? (
                  <p>
                    Choose up to four sources. Compare different publishers.
                    Headline-only results cannot verify an article’s claims.
                  </p>
                ) : (
                  <p>No results. Try a shorter query.</p>
                )}
                {data.items.map((v, i) => (
                  <div key={v.link} className="research-item">
                    <input
                      type="checkbox"
                      aria-label={"Select " + v.title}
                      checked={picks.includes(i)}
                      disabled={picks.length >= 4 && !picks.includes(i)}
                      onChange={(e) =>
                        pick(
                          e.target.checked
                            ? [...picks, i]
                            : picks.filter((n) => n !== i),
                        )
                      }
                    />
                    <div>
                      <SourceLink item={v} />
                      <div>
                        {[v.publisher, v.kind, v.date]
                          .filter(Boolean)
                          .join(" · ")}
                      </div>
                      {v.text && (
                        <details>
                          <summary>Preview evidence</summary>
                          {v.text}
                        </details>
                      )}
                    </div>
                  </div>
                ))}
                <footer>
                  <button
                    className="primary"
                    disabled={!picks.length}
                    onClick={() => {
                      onSelect({ id: data.id, picks });
                      modal.current?.close();
                    }}
                  >
                    {selected ? "Replace sources" : "Use sources"} (
                    {picks.length})
                  </button>
                </footer>
              </>
            )}
          </>
        )}
      </dialog>
    </>
  );
}

export function References({
  items,
  answer,
}: {
  items: Source[];
  answer: string;
}) {
  const report = answer.replace(/\[W(\d+)\]/g, (tag, n) =>
    items[Number(n) - 1]
      ? "[" + tag + "](<" + items[Number(n) - 1].link + ">)"
      : tag,
  );
  return (
    <section className="research-list">
      <h4>Web sources</h4>
      {!items.some((_, i) => answer.includes("[W" + (i + 1) + "]")) && (
        <p>No matched citations. Verify this report manually.</p>
      )}
      {items.map((v, i) => (
        <div key={v.link}>
          <SourceLink item={v} index={i} />
          <details>
            <summary>
              {[v.publisher, v.kind, v.date].filter(Boolean).join(" · ")}
            </summary>
            {v.text || "Only the title was available."}
          </details>
        </div>
      ))}
      <button
        className="kb-open"
        onClick={() =>
          downloadDeliverable(
            report +
              "\n\n## Sources\n" +
              items
                .map((s, i) => "- W" + (i + 1) + " · <" + s.link + ">")
                .join("\n"),
          )
        }
      >
        Download report
      </button>
    </section>
  );
}
