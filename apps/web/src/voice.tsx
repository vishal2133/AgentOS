import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Mic, Download, Square } from "lucide-react";

type Options = { langs: string[]; processLocally: true };
type Recognizer = {
  processLocally: boolean;
  lang: string;
  interimResults: boolean;
  continuous: boolean;
  start(): void;
  stop(): void;
  abort(): void;
  onresult?: (event: {
    results: ArrayLike<{ isFinal: boolean; 0: { transcript: string } }>;
  }) => void;
  onerror?: (event: { error: string }) => void;
  onend?: () => void;
  onstart?: () => void;
};
type Speech = {
  new (): Recognizer;
  available(options: Options): Promise<string>;
  install(options: Options): Promise<boolean>;
};
const host = window as Window & {
  SpeechRecognition?: Speech;
  webkitSpeechRecognition?: Speech;
};
const SpeechAPI = host.SpeechRecognition ?? host.webkitSpeechRecognition;
const options: Options = { langs: ["en-US"], processLocally: true };
const unavailable =
  "On-device dictation unavailable. Try desktop Chrome or type your task.";
const retry = "Dictation stopped. Try again or type your task.";

export function VoiceInput({
  append,
  lock,
  submitVoice,
}: {
  submitVoice?: () => void;
  append: (text: string) => void;
  lock: (busy: boolean) => void;
}) {
  const [phase, setPhase] = useState("check");
  const [message, say] = useState("Checking on-device English…");
  const active = useRef<Recognizer | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const mounted = useRef(false);
  const [handsFree, allowSubmit] = useState(false);

  async function check() {
    try {
      if (!SpeechAPI?.available || !("processLocally" in new SpeechAPI()))
        throw Error();
      const state = await SpeechAPI.available(options);
      if (!mounted.current) return;
      if (state === "available") {
        setPhase("ready");
        say("English (US) · On device · 30 seconds per phrase");
      } else if (
        state === "downloadable" &&
        typeof SpeechAPI.install === "function"
      ) {
        setPhase("install");
        say("Download Chrome’s English (US) pack once for local dictation.");
      } else if (state === "downloading") {
        setPhase("retry");
        say("Language pack downloading. Check again shortly.");
      } else throw Error();
    } catch {
      if (mounted.current) {
        setPhase("unavailable");
        say(unavailable);
      }
    }
  }

  useEffect(() => {
    mounted.current = true;
    void check();
    const hide = () => {
      if (document.hidden && active.current) finish(active.current, retry);
    };
    document.addEventListener("visibilitychange", hide);
    return () => {
      mounted.current = false;
      document.removeEventListener("visibilitychange", hide);
      window.clearTimeout(timer.current);
      const rec = active.current;
      active.current = null;
      rec?.abort();
    };
  }, []);

  async function install() {
    setPhase("check");
    say("Installing English dictation…");
    try {
      if (!(await SpeechAPI!.install(options))) throw Error();
      if (mounted.current) await check();
    } catch {
      if (mounted.current) {
        setPhase("install");
        say("Download failed. Check your connection and try again.");
      }
    }
  }

  function finish(rec: Recognizer, message: string, text = "") {
    if (active.current !== rec) return;
    active.current = null;
    window.clearTimeout(timer.current);
    lock(false);
    setPhase("ready");
    say(message);
    if (text) append(text);
    rec.abort();
  }

  function stop(rec: Recognizer) {
    if (active.current !== rec) return;
    setPhase("stopping");
    say("Finishing dictation…");
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => finish(rec, retry), 4000);
    try {
      rec.stop();
    } catch {
      finish(rec, retry);
    }
  }

  function start(wake = false) {
    if (!SpeechAPI || active.current) return;
    try {
      const rec = new SpeechAPI();
      rec.processLocally = true;
      if (rec.processLocally !== true) throw Error();
      rec.lang = options.langs[0];
      rec.interimResults = true;
      rec.continuous = wake;
      let stage = wake ? "waiting" : "command";
      let consumed = 0;
      const prompt = "Listening locally for “Hey Jarvis” · 2 minutes";
      function wakeTimeout(ms: number) {
        window.clearTimeout(timer.current);
        timer.current = window.setTimeout(
          () => finish(rec, "Listening ended. Review your task."),
          ms,
        );
      }
      rec.onstart = () => {
        if (active.current === rec)
          say(wake ? prompt : "Listening… Pause to finish.");
      };
      rec.onresult = ({ results }) => {
        if (active.current !== rec || !results.length) return;
        if (wake) {
          // Chrome returns the cumulative list. Consume each final segment once.
          while (consumed < results.length && results[consumed].isFinal) {
            let phrase = results[consumed++][0].transcript.trim();
            if (!phrase) continue;
            if (stage === "confirm") {
              if (
                /^jarvis[ ,]+submit run[.!?]*$/i.test(phrase) &&
                submitVoice
              ) {
                flushSync(() => finish(rec, "Voice confirmation received."));
                submitVoice();
              } else finish(rec, "No confirmation. Review your draft.");
              return;
            }
            const prefix = /^hey[ ,]+jarvis\b[\s,.:!?-]*/i;
            if (stage === "waiting" && !prefix.test(phrase)) continue;
            phrase = phrase.replace(prefix, "").trim();
            if (/^cancel[.!?]*$/i.test(phrase))
              return finish(rec, "Listening cancelled.");
            if (!phrase) {
              if (stage === "command") continue;
              stage = "command";
              setPhase("command");
              say("Go ahead. Say your task or say cancel.");
              wakeTimeout(30000);
              continue;
            }
            if (handsFree && submitVoice) {
              append(phrase);
              stage = "confirm";
              setPhase("confirm");
              say(
                "Review the task. Say “Jarvis submit run” within 15 seconds to send it.",
              );
              wakeTimeout(15000);
              // Confirmation must arrive in a later event.
              consumed = results.length;
              return;
            }
            return finish(
              rec,
              "Added to task. Review before submitting.",
              phrase,
            );
          }
          return;
        }
        const text = Array.from(results, (r) => r[0].transcript.trim())
          .join(" ")
          .trim();
        if (results[results.length - 1].isFinal && text)
          finish(rec, "Added to task. Review before submitting.", text);
        else say(text || "Listening…");
      };
      rec.onerror = ({ error }) =>
        finish(
          rec,
          error === "not-allowed" || error === "service-not-allowed"
            ? "Check microphone access in Chrome and Windows settings."
            : error === "audio-capture"
              ? "No microphone available. Check your input device."
              : error === "no-speech"
                ? "No speech detected. Try again."
                : retry,
        );
      rec.onend = () => finish(rec, "No speech detected. Try again.");
      active.current = rec;
      lock(true);
      setPhase(wake ? "waiting" : "listening");
      say("Waiting for microphone…");
      if (wake) wakeTimeout(120000);
      else timer.current = window.setTimeout(() => stop(rec), 30000);
      rec.start();
    } catch {
      if (active.current) finish(active.current, retry);
      else say(unavailable);
    }
  }

  return (
    <section className="voice" aria-label="Jarvis voice input">
      <strong>Jarvis</strong>
      {phase === "ready" && (
        <button type="button" onClick={() => start()}>
          <Mic size={16} />
          Dictate
        </button>
      )}
      {phase === "ready" && (
        <>
          <button type="button" onClick={() => start(true)}>
            Enable Hey Jarvis
          </button>
          {submitVoice && (
            <label>
              <input
                type="checkbox"
                checked={handsFree}
                onChange={(e) => allowSubmit(e.target.checked)}
              />{" "}
              Allow a second spoken phrase to submit this task
            </label>
          )}
        </>
      )}
      {phase === "install" && (
        <button type="button" onClick={install}>
          <Download size={16} />
          Install English
        </button>
      )}
      {phase === "retry" && (
        <button type="button" onClick={check}>
          Check again
        </button>
      )}
      {phase === "listening" && (
        <button type="button" onClick={() => stop(active.current!)}>
          <Square size={14} />
          Stop
        </button>
      )}
      {["listening", "stopping", "waiting", "command", "confirm"].includes(
        phase,
      ) && (
        <button
          type="button"
          onClick={() => finish(active.current!, "Dictation cancelled.")}
        >
          Cancel
        </button>
      )}
      <span role="status">{message}</span>
    </section>
  );
}
