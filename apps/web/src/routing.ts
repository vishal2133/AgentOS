/// <reference types="vite/client" />
import type { Agent } from "./api";

// Automatic consent is scoped to this private dashboard installation.
export function automaticRouting(agent: Agent) {
  return import.meta.env.VITE_AGENTOS_AUTO_ROUTE === "1" &&
    (agent.profile?.route === "auto" || agent.profile?.route === "groq");
}
