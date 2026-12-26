export type Agent = {
  profile?: {route: "auto" | "groq" | "local"; temperature: number};
  id: string;
  name: string;
  instructions: string;
  limits: Record<string, number>;
  model_config: { model: string; provider: string };
};
export type Tool = {
  name: string;
  description: string;
  enabled: boolean;
  parameters: unknown;
};
export type Run = {
  id: string;
  agent: string;
  status: string;
  created_at: string;
  started_at: string | null;
  completed_at: string | null;
  usage?: { input_tokens: number; output_tokens: number };
};
export type Approval = {
  id: string;
  run_id: string;
  tool_name: string;
  arguments: unknown;
  evidence?: string;
  status: string;
  expires_at: string;
  created_at: string;
};
export type Audit = {
  event_type: string;
  actor: string;
  created_at: string;
  metadata: unknown;
  id: number;
};
export type Key = {
  id: string;
  name: string;
  scopes: string[];
  revoked_at: string | null;
};
export type Dashboard = {
  total: number;
  agents: number;
  active: number;
  queued: number;
  pending: number;
  failed: number;
  completed: number;
  lab: boolean;
  desktop: boolean;
  runs: Run[];
  days: { day: string; total: number; completed: number }[];
  policies: Record<string, Record<string, string>>;
};
export type RequestAPI = <T>(
  path: string,
  method?: string,
  body?: unknown,
  key?: string,
) => Promise<T>;
export function client(token: string, onExpire: () => void): RequestAPI {
  return async (path, method = "GET", body, key) => {
    const response = await fetch("/v1/" + path, {
      method,
      cache: "no-store",
      signal: AbortSignal.timeout(
        path === "desktop/plan" || path === "desktop/confirm" ? 65000 : 10000,
      ),
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: "Bearer " + token } : {}),
        ...(key ? { "Idempotency-Key": key } : {}),
      },
      body: JSON.stringify(body),
    });
    if (!response.ok) {
      if (response.status === 401 && token) onExpire();
      const errors: Record<number, string> = {
        400: "Check your inputs and agent limits.",
        401: "Check your operator password.",
        403: "Access denied.",
        404: "Resource unavailable. Refresh and try again.",
        409: "Conflict. Check the name or current action status.",
        422: "No supported plan. Rephrase the request or use an exact command.",
        429: "Too many requests. Wait before trying again.",
        503: "Service unavailable. Check the API, database and selected workflow.",
      };
      throw new Error(
        errors[response.status] ||
          "Request failed. Check the local Go API (" + response.status + ").",
      );
    }
    return response.status === 204 ? undefined : response.json();
  };
}
export const date = (s: string) =>
  new Date(s).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
export const json = (v: unknown) => JSON.stringify(v, null, 2);
export const duration = (r: Run) =>
  r.started_at
    ? Math.max(
        0,
        ((r.completed_at ? Date.parse(r.completed_at) : Date.now()) -
          Date.parse(r.started_at)) /
          1000,
      ).toFixed(1) + "s"
    : "—";
