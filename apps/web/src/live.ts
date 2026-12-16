import { useEffect, useState, useRef } from "react";

export type Execution = {
  sequence: number;
  kind: string;
  created_at: string;
  attempt: number;
};

// Fetch supports bearer authentication without putting a token in the URL.
// The Go endpoint emits single-line JSON and LF-delimited frames.
export function useStream(
  path: string,
  token: string,
  notify: (row: Execution) => void,
) {
  const listener = useRef(notify);
  listener.current = notify;
  const [state, set] = useState("Connecting");
  useEffect(() => {
    let closed = false,
      cursor = 0,
      failures = 0,
      timer: number;
    let current: AbortController;
    async function connect() {
      current = new AbortController();
      const timeout = window.setTimeout(() => current.abort(), 9000);
      let delay = 200;
      try {
        const res = await fetch("/v1/" + path, {
          headers: {
            Authorization: "Bearer " + token,
            Accept: "text/event-stream",
            "Last-Event-ID": String(cursor),
          },
          signal: current.signal,
          cache: "no-store",
        });
        if (
          !res.ok ||
          !res.body ||
          !res.headers.get("content-type")?.startsWith("text/event-stream")
        )
          throw Error();
        if (closed) return;
        set("Live");
        const reader = res.body
          .pipeThrough(new TextDecoderStream())
          .getReader();
        let pending = "";
        while (!closed) {
          const { value, done } = await reader.read();
          if (done || closed) break;
          pending += value;
          const blocks = pending.split("\n\n");
          pending = blocks.pop()!;
          for (const block of blocks) {
            if (block.startsWith(":")) continue;
            const id = Number(/^id: (\d+)$/m.exec(block)?.[1]);
            const raw = /^data: (.+)$/m.exec(block)?.[1];
            if (!raw || !Number.isSafeInteger(id)) throw Error();
            if (id <= cursor) continue;
            const event = JSON.parse(raw) as Execution;
            listener.current(event);
            cursor = id;
            if (["completed", "failed", "cancelled"].includes(event.kind)) {
              set("Stream complete");
              await reader.cancel();
              return;
            }
          }
        }
        failures = 0;
      } catch {
        if (closed) return;
        set("Reconnecting");
        delay = Math.min(10000, 500 * 2 ** Math.min(5, failures++));
      } finally {
        window.clearTimeout(timeout);
      }
      if (!closed) timer = window.setTimeout(connect, delay);
    }
    connect();
    return () => {
      closed = true;
      window.clearTimeout(timer);
      current.abort();
    };
  }, [path, token]);
  return state;
}
