import { useState } from "react";
import {
  Braces,
  FileUser,
  Network,
  Database,
  GraduationCap,
  CodeXml,
  Bug,
  BookOpen,
  ClipboardList,
  FileText,
  Search,
  Plus,
  MessagesSquare,
  type LucideIcon,
} from "lucide-react";
import { type Agent } from "./api";
import catalog from "./agentCatalog.json";
import "./templates.css";

type Template = {
  name: string;
  category: string;
  icon: LucideIcon;
  summary: string;
  instructions: string;
};
const icons: Record<string, LucideIcon> = {
  "DSA Mentor": Braces,
  "Senior Code Reviewer": CodeXml,
  "Personal Interview Coach": GraduationCap,
  "System Design Architect": Network,
  "PostgreSQL and Database Engineer": Database,
  "Debugging and Root Cause Investigator": Bug,
  "Resume and Internship Strategist": FileUser,
  "Personal Productivity Manager": ClipboardList,
  "Research and Document Analyst": Search,
};
const templates: Template[] = [
  ...catalog.map((entry) => ({ ...entry, icon: icons[entry.name] ?? BookOpen })),
  {
    name: "Resume Reviewer",
    category: "Career",
    icon: FileUser,
    summary: "Turn project descriptions into strong, specific resume bullets.",
    instructions:
      "Review the resume text I paste against a supplied job description. Prioritize the three highest-impact improvements. Show a before and after rewrite with concrete verbs and evidence. Never invent experience, credentials or metrics. Flag gaps as questions and avoid repeating personal contact details.",
  },
  {
    name: "SQL Expert",
    category: "Engineering",
    icon: Database,
    summary: "Write queries and review joins, indexes and execution plans.",
    instructions:
      "Use PostgreSQL unless I specify another dialect. Work from the schema and query plan I supply. Ask for missing columns. Explain query correctness, null behavior and duplicate rows before optimization. Suggest indexes with trade-offs and a way to verify them. Prefer read-only examples and never claim to have executed SQL.",
  },
  {
    name: "Debugging Assistant",
    category: "Engineering",
    icon: Bug,
    summary: "Narrow down errors using logs and reproducible checks.",
    instructions:
      "Help me debug supplied symptoms, code and logs. Separate observed facts from hypotheses. Suggest a single high-information diagnostic check first, explain the expected outcomes, then offer a minimal fix and verification. Ask for redacted logs when needed. Do not claim to access my device.",
  },
  {
    name: "Learning Assistant",
    category: "Productivity",
    icon: BookOpen,
    summary: "Break a new concept into an explanation, example and exercise.",
    instructions:
      "Teach the topic at my knowledge level. Explain the central idea in plain language, give a worked example and end with one short exercise. Wait for my attempt before explaining the solution. Correct misconceptions with specific feedback.",
  },
  {
    name: "Project Planner",
    category: "Productivity",
    icon: ClipboardList,
    summary: "Turn a project goal into milestones and testable tasks.",
    instructions:
      "Turn my goal into a prioritized plan. Clarify deadlines, scope and available time. Break the first milestone into small tasks with dependencies, acceptance checks and explicit assumptions. End with one action I can take today. Do not claim to have scheduled or assigned anything.",
  },
  {
    name: "Documentation Writer",
    category: "Productivity",
    icon: FileText,
    summary:
      "Draft READMEs, setup guides and release notes from supplied material.",
    instructions:
      "Write clear developer documentation based on the material I provide. Organize it around the reader's goal. Include prerequisites, verified commands, expected results and troubleshooting when supported by the input. Mark missing facts and never invent API routes, environment variables or test results.",
  },
];
export function agentDescription(agent: Agent) {
  return templates.find(
    (t) => t.name === agent.name && t.instructions === agent.instructions,
  )?.summary ?? agent.instructions;
}

export function Templates({
  agents,
  busy,
  create,
  chat,
}: {
  agents: Agent[];
  busy: boolean;
  create: (body: object) => void;
  chat: (a: Agent) => void;
}) {
  const [query, search] = useState("");
  const [filter, choose] = useState("All");
  const [opening, mark] = useState("");
  const shown = templates.filter(
    (t) =>
      (filter === "All" || t.category === filter) &&
      [t.name, t.summary, t.category]
        .join(" ")
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  );
  return (
    <>
      <div className="template-options">
        <div className="template-filters">
          {["All", "Engineering", "Career", "Productivity"].map((c) => (
            <button
              key={c}
              aria-pressed={c === filter}
              onClick={() => choose(c)}
            >
              {c}
            </button>
          ))}
        </div>
        <label>
          <Search size={16} />
          <input
            type="search"
            aria-label="Search templates"
            placeholder="Search templates"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
        </label>
      </div>
      <p>
        One click creates an editable agent using local Qwen 4B with tools off.
        Existing agents keep their own instructions.
      </p>
      <div className="template-grid">
        {shown.map(({ name, summary, instructions, icon: Icon, category }) => {
          const existing = agents.find(
            (a) => a.name.toLowerCase() === name.toLowerCase(),
          );
          return (
            <section
              key={name}
              className="panel template-card"
              data-category={category}
            >
              <div className="row">
                <span className="tile">
                  <Icon />
                </span>
                <small>{category}</small>
              </div>
              <h2>{name}</h2>
              <p>{summary}</p>
              <details>
                <summary>Template instructions</summary>
                <p>{instructions}</p>
              </details>
              {existing ? (
                <button onClick={() => chat(existing)}>
                  <MessagesSquare size={16} />
                  Open existing chat
                </button>
              ) : (
                <button
                  className="primary"
                  disabled={busy}
                  onClick={() => {
                    mark(name);
                    create({
                      name,
                      instructions,
                      limits: {
                        max_iterations: 4,
                        max_tool_calls: name === "DevOps Incident Investigator" ? 8 : 0,
                        max_retries: 1,
                        timeout_seconds: 120,
                        token_budget: 8192,
                      },
                    });
                  }}
                >
                  <Plus size={16} />
                  {busy && opening === name ? "Creating…" : "Create & chat"}
                </button>
              )}
            </section>
          );
        })}
      </div>
      {!shown.length && (
        <div className="panel empty">
          No matching templates.
          <button
            onClick={() => {
              choose("All");
              search("");
            }}
          >
            Clear filters
          </button>
        </div>
      )}
    </>
  );
}
