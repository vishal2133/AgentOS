import { useEffect, useRef, useState } from "react";
import { Pause, Play, Square, Volume2 } from "lucide-react";

const synth = window.speechSynthesis;
const supported = synth && typeof SpeechSynthesisUtterance !== "undefined";

// Keep individual utterances short and prefer natural pauses.
function* phrases(answer: string) {
  let rest = answer.trim();
  while (rest) {
    let end = Math.min(180, rest.length);
    if (end < rest.length) {
      const prefix = rest.slice(0, end);
      const sentence = prefix.search(/[.!?]\s+[^.!?]*$/);
      const space = prefix.lastIndexOf(" ");
      if (sentence >= 0) end = sentence + 1;
      else if (space > 0) end = space;
      else if (/[\uD800-\uDBFF]/.test(prefix[end - 1])) end--;
    }
    yield rest.slice(0, end);
    rest = rest.slice(end).trimStart();
  }
}

export function Playback({ answer }: { answer: string }) {
  const [voices, setVoices] = useState<SpeechSynthesisVoice[]>([]);
  const [choice, choose] = useState("");
  const [phase, setPhase] = useState("idle");
  const current = useRef<SpeechSynthesisUtterance | null>(null);
  const timeout = useRef<number | undefined>(undefined);
  const active = phase === "speaking" || phase === "paused";
  const voice = voices.find((v) => v.voiceURI === choice) ?? voices[0];

  function cancel() {
    window.clearTimeout(timeout.current);
    if (!current.current) return;
    current.current = null;
    synth.cancel();
    if (synth.paused) synth.resume();
  }
  function stop(status = "idle") {
    cancel();
    setPhase(status);
  }
  function armTimeout() {
    window.clearTimeout(timeout.current);
    timeout.current = window.setTimeout(() => stop("error"), 90000);
  }
  useEffect(() => {
    if (!supported) return;
    const refresh = () => {
      const local = synth.getVoices().filter((v) => v.localService);
      setVoices(
        local.sort(
          (a, b) =>
            Number(/^en\b/i.test(b.lang)) - Number(/^en\b/i.test(a.lang)),
        ),
      );
    };
    refresh();
    synth.addEventListener("voiceschanged", refresh);
    const hide = () => stop();
    window.addEventListener("pagehide", hide);
    return () => {
      synth.removeEventListener("voiceschanged", refresh);
      window.removeEventListener("pagehide", hide);
      cancel();
    };
  }, []);

  function play() {
    if (!voice || current.current) return;
    const parts = phrases(answer);
    function next() {
      window.clearTimeout(timeout.current);
      const part = parts.next();
      if (part.done) {
        current.current = null;
        setPhase("done");
        return;
      }
      try {
        const item = new SpeechSynthesisUtterance(part.value);
        item.voice = voice;
        item.lang = voice.lang;
        current.current = item;
        item.onend = () => {
          if (current.current === item) next();
        };
        item.onerror = () => {
          if (current.current === item) stop("error");
        };
        setPhase("speaking");
        armTimeout();
        synth.speak(item);
      } catch {
        stop("error");
      }
    }
    next();
  }

  return (
    <section className="voice" aria-label="Jarvis playback">
      <strong>Jarvis</strong>
      {!active && voice && (
        <button type="button" onClick={play}>
          <Volume2 size={16} />
          {phase === "done" ? "Play again" : "Read aloud"}
        </button>
      )}
      {active && (
        <>
          {phase === "paused" ? (
            <button
              type="button"
              onClick={() => {
                setPhase("speaking");
                armTimeout();
                synth.resume();
              }}
            >
              <Play size={16} />
              Resume
            </button>
          ) : (
            <button
              type="button"
              onClick={() => {
                window.clearTimeout(timeout.current);
                setPhase("paused");
                synth.pause();
              }}
            >
              <Pause size={16} />
              Pause
            </button>
          )}
          <button type="button" onClick={() => stop()}>
            <Square size={14} />
            Stop
          </button>
        </>
      )}
      {voices.length > 1 && (
        <select
          aria-label="On-device voice"
          disabled={active}
          value={voice.voiceURI}
          onChange={(e) => choose(e.target.value)}
        >
          {voices.map((v) => (
            <option key={v.voiceURI} value={v.voiceURI}>
              {v.name} ({v.lang})
            </option>
          ))}
        </select>
      )}
      <span role="status">
        {phase === "error"
          ? "Playback interrupted. Try another local voice or read the answer below."
          : !voice
            ? "No on-device voice available. Check browser support and installed system voices."
            : phase === "paused"
              ? "Paused"
              : phase === "speaking"
                ? "Reading aloud on this device…"
                : "On-device speech · Answer only"}
      </span>
    </section>
  );
}
