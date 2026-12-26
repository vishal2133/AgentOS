import { useState } from "react";
import { ArrowUpRight, Monitor, Search, Youtube, Folder } from "lucide-react";
import type { RequestAPI } from "./api";
import { VoiceInput } from "./voice";

type Step = {
  app: string;
  pick?: number;
  channel?: string;
  topic?: string;
  url?: string;
  operation?:
    | "music"
    | "create"
    | "mkdir"
    | "copy"
    | "list"
    | "read"
    | "media"
    | "calculate"
    | "task"
    | "system";
  control?: string;
  path?: string;
  to?: string;
  text?: string;
};
type Preview = { ticket: string; steps: Step[] };
type Report = {
  status: string;
  results: { status: string; output?: string }[];
};
function describe(step: Step) {
  if (step.operation === "music")
    return "Play · " + step.control + " · " + step.app;
  if (step.operation === "task" || step.operation === "system")
    return step.operation + " · " + step.control;
  if (step.operation === "calculate")
    return step.app ? "Open Calculator and calculate" : "Calculate";
  if (step.operation === "media") return "Windows media · " + step.control;
  if (step.pick)
    return [
      "Open YouTube result " + step.pick + " in " + step.app,
      step.channel,
      step.topic,
    ]
      .filter(Boolean)
      .join(" · ");
  if (!step.operation) return "Open " + step.app;
  const verb = {
    create: "Create note",
    mkdir: "Create folder",
    copy: "Copy",
    list: "List",
    read: "Read",
  }[step.operation];
  return (
    verb +
    " " +
    (step.path || "JarvisWorkspace") +
    (step.to ? " → " + step.to : "")
  );
}
const examples = [
  {
    icon: Folder,
    label: "Files and sequences",
    items: [
      "List files",
      "Create note Ideas saying Review the schedule",
      "Read note Ideas",
      "Copy file Ideas.txt to Backup.txt",
      "Create folder Study then create note Study/Plan saying Practice Go then list files in Study",
      "Open Calculator then open Notepad",
    ],
  },
  {
    icon: Monitor,
    label: "Windows apps",
    items: ["Open Calculator", "Open Notepad", "Open Brave", "Open Chrome"],
  },
  {
    icon: Search,
    label: "Web",
    items: ["Open Google", "Search Google for Go tutorials"],
  },
  {
    icon: Youtube,
    label: "YouTube",
    items: [
      "Open YouTube",
      "Search YouTube for piano lessons",
      "Open YouTube channel @NASA",
      "Search channel @NASA for space walks",
      "Play the latest video from @NASA",
      "Play the second video for piano lessons on YouTube",
    ],
  },
];

export function Jarvis({
  enabled,
  api,
}: {
  enabled: boolean;
  api: RequestAPI;
}) {
  const [command, write] = useState("");
  const [listening, lock] = useState(false);
  const [busy, wait] = useState(false);
  const [preview, setPreview] = useState<Preview>();
  const [message, say] = useState("");
  const [report, show] = useState<Report & { steps: Step[] }>();
  function edit(value: string) {
    show(undefined);
    write(value);
    setPreview(undefined);
    say("");
  }
  const [ai, useAI] = useState(false);
  async function review() {
    wait(true);
    show(undefined);
    say("");
    try {
      setPreview(
        ai
          ? await api<Preview>("desktop/plan", "POST", { command })
          : await api<Preview>("desktop/preview", "POST", {
              command,
              plan: true,
            }),
      );
    } catch (e) {
      say(
        (e as Error).message.startsWith("Check your inputs")
          ? "Check each step. Use up to five supported commands, 240 characters each, and simple file names."
          : (e as Error).message,
      );
    } finally {
      wait(false);
    }
  }
  async function launch() {
    if (!preview || busy) return;
    wait(true);
    try {
      const result = await api<Report>("desktop/confirm", "POST", {
        ticket: preview.ticket,
      });
      show({ ...result, steps: preview.steps });
      say(
        result.status === "stopped"
          ? "Stopped. Earlier completed steps remain in effect."
          : "Finished processing the command.",
      );
    } catch (e) {
      const msg = (e as Error).message;
      say(
        msg.startsWith("Conflict")
          ? "Review expired or replaced. Preview the command again."
          : msg.includes("(502)")
            ? "Windows could not launch the app. Check its installation."
            : "Could not confirm the outcome. Check files, windows and the audit log before retrying.",
      );
    } finally {
      wait(false);
      setPreview(undefined);
    }
  }
  return (
    <section className="panel jarvis">
      <h2>Desktop commands</h2>
      {!enabled ? (
        <p>
          Desktop actions are off. Start the Windows API with{" "}
          <code>.\\start.ps1 -Jarvis</code> and use the development dashboard.
          These actions are unavailable in Docker.
        </p>
      ) : (
        <>
          <p>
            Speak or type up to five steps separated by “then” or new lines.
            Files stay in your Windows profile’s JarvisWorkspace folder.
          </p>
          <fieldset disabled={busy}>
            <label>
              <input
                type="checkbox"
                checked={ai}
                disabled={listening || !!preview}
                onChange={(e) => {
                  useAI(e.target.checked);
                  edit(command);
                }}
              />{" "}
              Plan with local Qwen
            </label>
            {ai && (
              <p>
                Describe your goal in everyday language. Qwen can make mistakes.
                Check each proposed action before confirming.
              </p>
            )}
            <label htmlFor="desktop-command">Command</label>
            <textarea
              id="desktop-command"
              rows={3}
              value={command}
              readOnly={listening || !!preview}
              onChange={(e) => edit(e.target.value)}
              placeholder={
                ai
                  ? "Set up a Study folder with a note called Plan reminding me to revise arrays"
                  : "Open Calculator"
              }
              maxLength={ai ? 1000 : 1240}
            />
            {!preview ? (
              <>
                <VoiceInput lock={lock} append={edit} />
                <button
                  className="primary"
                  disabled={listening || !command.trim()}
                  onClick={review}
                >
                  {busy
                    ? "Preparing preview…"
                    : ai
                      ? "Generate plan"
                      : "Preview command"}
                </button>
              </>
            ) : (
              <div className="voice">
                <strong>
                  Review {preview.steps.length}{" "}
                  {preview.steps.length === 1 ? "step" : "steps"}
                </strong>
                <ol>
                  {preview.steps.map((step, i) => (
                    <li key={i}>
                      <b>{describe(step)}</b>
                      {step.url && <span>{step.url}</span>}
                      {step.text && <pre>{step.text}</pre>}
                    </li>
                  ))}
                </ol>
                <span>
                  Confirm within 60 seconds. Steps run in order until a failure.
                  Earlier changes remain. Web searches go to the selected site.
                </span>
                <button className="primary" onClick={launch}>
                  {preview.steps.length === 1 && !preview.steps[0].operation
                    ? "Confirm launch"
                    : "Confirm plan"}{" "}
                  <ArrowUpRight size={15} />
                </button>
                <button onClick={() => edit("")}>Cancel</button>
              </div>
            )}
          </fieldset>
          <p role="status">{message}</p>
          {report && (
            <>
              <ol>
                {report.steps.map((step, i) => (
                  <li key={i}>
                    <b>{describe(step)}</b> ·{" "}
                    {report.results[i]?.status ?? "skipped"}
                    {report.results[i]?.output && (
                      <pre>{report.results[i].output}</pre>
                    )}
                  </li>
                ))}
              </ol>
              <button disabled={listening} onClick={() => edit("")}>
                Clear results
              </button>
            </>
          )}
          <fieldset disabled={busy || listening || !!preview}>
            {examples.map(({ icon: Icon, label, items }) => (
              <div key={label}>
                <h3 className="row">
                  <Icon size={16} />
                  {label}
                </h3>
                <div className="row">
                  {items.map((item) => (
                    <button key={item} onClick={() => edit(item)}>
                      {item}
                    </button>
                  ))}
                </div>
              </div>
            ))}
            <p>
              For a specific video, enter <b>Play</b> followed by a YouTube
              watch link, Shorts link or youtu.be link. Brave is the default.
              Add “in Chrome” to override it. Video selection uses a temporary
              browser profile and opens the chosen result in your normal browser
              window.
            </p>
          </fieldset>
        </>
      )}
    </section>
  );
}
