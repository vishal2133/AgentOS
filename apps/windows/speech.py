"""Local-only Jarvis listener. No credentials, transcript files or action APIs."""
import base64
from collections import deque
from concurrent.futures import Future, TimeoutError as FutureTimeout
import io
import json
import os
from pathlib import Path
from queue import Empty, Full, Queue
import re
import sys
import threading
import time

import numpy as np
import webrtcvad

RATE = 16000
FRAME = 480  # 30 ms at 16 kHz
WAKE_PAUSE = 18
COMMAND_PAUSE = 22
TURN_PAUSE = 16
APPROVAL_PAUSE = 48
FOLLOWUP_SECONDS = 120
KEY_WAKE = threading.Event()
STREAM_PCM = os.environ.get("JARVIS_STREAM_PCM") == "1" and sys.argv[1:2] in (["--conversation"], ["--listen"])
WAKE = re.compile(r"^hey[,\s-]+jar\s*vi\s*s\b[\s,.!?:-]*", re.IGNORECASE)
MODEL = Path(__file__).resolve().parent / "data" / "small"


def emit(state, text=""):
    if sys.argv[1:2] == ["--test-mic"]:
        messages = {
            "ready": "Ready for Hey Jarvis (30 seconds).",
            "listening": "Wake detected. Say your command now.",
            "partial": "Live: " + text,
            "processing": "Microphone off. Transcribing locally...",
            "draft": "Heard: " + text,
            "review": "Uncertain: " + text,
            "timeout": "No wake phrase detected. Try a different microphone.",
            "unclear": "Command unclear. Try again in a quieter room.",
        }
        print(messages.get(state, state), flush=True)
        return
    print(json.dumps({"state": state, "text": text}, ensure_ascii=True), flush=True)



# Units are 30 ms frames. Only final-quality decoding of captured audio can
# adjust timing. Caption text and partial route guesses never end a turn.
FAST_CONTROL = re.compile(
    r"(?:scroll (?:up|down)|go back|pause|resume|mute|unmute|"
    r"(?:pause|resume) (?:the )?video|volume (?:up|down)|"
    r"(?:play|open) the (?:first|second|third|fourth|fifth) one|"
    r"(?:turn|switch) (?:on|off) (?:the )?(?:captions|subtitles)|"
    r"what time is it|what(?:'s| is) the time|show my budget)", re.I)
OPEN_ENDED = re.compile(
    r"(?:^|[\s,])(?:and|then|or|but|because|if|when|while|with|without|"
    r"for|to|of|on|in|at|from|by|about|into|the|a|an|my|please open|"
    r"open|launch|play|search|find|show me|tell me|remind me|set|start|"
    r"can you|could you|i want|i need|actually|sorry|i mean|uh|um|hmm|"
    r"plus|minus|times|divided by)$", re.I)


def endpoint_frames(base, pause, length, previous_gap, candidate):
    if pause not in (TURN_PAUSE, WAKE_PAUSE):
        return base
    # A speaker who has already paused gets extra room on this turn only.
    normal = max(base, min(previous_gap + 8, 48) if previous_gap >= 9 else 0)
    if candidate is None or not candidate.done():
        return max(normal, 24)
    if candidate.cancelled() or candidate.exception() or not candidate.result():
        return normal
    text, uncertain = candidate.result()
    text = text.strip()
    if text.endswith("..."):
        return max(normal, 50)
    text = text.rstrip(".!?").strip()
    if not text:
        return normal  # wake word by itself
    if text.endswith((",", ":", "-", "…")) or OPEN_ENDED.search(text):
        return max(normal, 50)
    if uncertain:
        return max(normal, 28)
    if previous_gap < 9 and length <= 72 and FAST_CONTROL.fullmatch(text):
        return 10
    # A launch can be followed by a site, video title or another app.
    # Leave room for the continuation even when Whisper emitted a period.
    return max(normal, 24)

def phrase(frames, pause_frames):
    """Keep pre-roll and wait for sustained speech, not a click or short breath."""
    vad = webrtcvad.Vad(2)
    pre = deque(maxlen=12)
    recent = deque(maxlen=8)
    noise = deque(maxlen=60)
    parts = []
    quiet = voiced = previous_gap = 0
    for frame in frames:
        samples = np.frombuffer(frame, dtype="<i2").astype(np.float32)
        level = float(np.sqrt(np.mean(samples * samples)))
        speech = vad.is_speech(frame, RATE)
        if not parts and not speech:
            noise.append(level)
        floor = min(450, max(40, 1.65 * float(np.median(noise)))) if noise else 40
        audible = speech and level > floor
        if not parts:
            pre.append(frame)
            recent.append(audible)
            if sum(recent) < 5:
                continue
            parts.extend(pre)
            voiced = sum(recent)
            if isinstance(frames, LiveFrames):
                frames.send(parts)
        else:
            parts.append(frame)
            voiced += int(audible)
            if audible:
                previous_gap = max(previous_gap, quiet)
            quiet = 0 if audible else quiet + 1
            # Count 30 ms frames, excluding trailing silence. Give longer
            # utterances more room to breathe without delaying short replies.
            threshold = pause_frames
            if pause_frames == WAKE_PAUSE and len(parts) - quiet > 56:
                threshold = COMMAND_PAUSE
            elif pause_frames == TURN_PAUSE:
                length = len(parts) - quiet
                threshold = 36 if length > 160 else 30 if length > 72 else TURN_PAUSE
            if isinstance(frames, LiveFrames):
                frames.send([frame])
                if audible or speech or level > floor:
                    frames.candidate = None
                if quiet == 0 and voiced >= 15 and not STREAM_PCM and not frames.waiting:
                    frames.preview(parts)
                elif (4 <= quiet < threshold and not speech and level <= floor
                      and voiced >= 8 and frames.candidate is None):
                    frames.speculate(parts, threshold - quiet)
                if quiet >= 10:
                    threshold = endpoint_frames(threshold, pause_frames, len(parts) - quiet,
                                                previous_gap, frames.candidate)
            if quiet >= threshold:
                break
            if len(parts) >= 800:
                return None
    if voiced < 8:
        return None
    return normalized(parts)


def normalized(parts):
    audio = np.frombuffer(b"".join(parts), dtype="<i2").astype(np.float32) / 32768
    # Lift quiet voices without amplifying an already loud signal.
    return audio * min(4.0, 0.85 / max(0.01, float(np.abs(audio).max())))


LAUNCH = re.compile(
    r"(?:please )?(?:open|launch|start) (?:my )?"
    r"(?:you ?tube|google|brave|chrome|calculator|notepad|vs code|chess|net ?mirror|"
    r"git ?hub|leeet ?code|leet ?code|g ?mail|mails?|anime)"
    r"(?: in (?:brave|chrome))?(?: please)?", re.I)


def catalog_launches():
    catalog = Path(__file__).resolve().parents[1] / "web" / "src" / "agentCatalog.json"
    try:
        names = [entry["name"] for entry in json.loads(catalog.read_text(encoding="utf-8"))]
    except (OSError, ValueError, TypeError, KeyError):
        names = []
    return {name.lower() for name in names if isinstance(name, str)} | {
        "agentos", "agent os", "interview coach", "code reviewer", "d s a mentor",
        "data structures and algorithms mentor",
    }


AGENT_NAMES = catalog_launches()


def agent_launch(text):
    match = re.fullmatch(r"(?:please )?(?:open|launch) (?:my |the )?(?:agent )?(.+?)"
                         r"(?: agent)?(?: in (?:brave|chrome))?", text)
    return bool(match and match[1] in AGENT_NAMES)


def launch_text(text):
    name = " ".join(text.lower().strip(" .!?,").split())
    return re.sub(r"\bd[. ]*s[. ]*a\.? +mentor\b", "dsa mentor", name)


def decode(model, audio, waiting):
    if audio is None:
        return None
    segments, _ = model.transcribe(
        audio, language="en", beam_size=3 if waiting or len(audio) <= RATE * 4 else 5, temperature=0.0,
        condition_on_previous_text=False, without_timestamps=True,
        hotwords=("AgentOS, DSA Mentor, Interview Coach, Code Reviewer, System Design Architect, YouTube, Ludwig, LeetCode, GitHub"
                  + ("" if waiting else ", Calculator, Notepad, Brave, Chrome, Google, Jarvis, Sidemen, pause, resume, skip, volume, mute, unmute")),
    )
    rows = list(segments)
    if not rows or any(s.no_speech_prob > 0.8 or s.avg_logprob < -1.25 for s in rows):
        return None
    text = " ".join(s.text.strip() for s in rows).strip()
    if not text or len(text) > 1000:
        return None
    if waiting:
        hit = WAKE.match(text)
        if not hit or rows[0].avg_logprob < -0.9:
            return None
        text = text[hit.end():].strip()
    uncertain = any(s.avg_logprob < -0.65 or s.no_speech_prob > 0.45 for s in rows)
    # Recheck only bounded, fixed launches. Never promote free-form or compound
    # requests. The companion still requires Quick Launch and a validated plan.
    name = launch_text(text)
    if (uncertain and (LAUNCH.fullmatch(name) or agent_launch(name)) and len(audio) <= 8 * RATE
            and all(s.avg_logprob >= -0.95 and s.no_speech_prob <= 0.6 for s in rows)):
        retry, _ = model.transcribe(
            np.pad(audio, (RATE // 5, RATE // 4)), language="en", beam_size=1,
            temperature=0.0, condition_on_previous_text=False, without_timestamps=True)
        second = list(retry)
        heard = " ".join(s.text.strip() for s in second).strip()
        if waiting:
            if not WAKE.match(heard):
                return text, True
            heard = WAKE.sub("", heard, count=1)
        if (launch_text(heard) == name and
                all(s.avg_logprob >= -0.9 and s.no_speech_prob <= 0.45 for s in second)):
            uncertain = False
    return text, uncertain


def microphone(frames, lost, duration):
    end = time.monotonic() + duration
    while time.monotonic() < end:
        if lost.is_set():
            raise RuntimeError("input overflow")
        try:
            yield frames.get(timeout=1)
        except Empty as exc:
            raise RuntimeError("input disconnected") from exc


def speech_buffered(frames):
    """Do not talk over a command that began while Whisper was decoding."""
    with frames.mutex:
        queued = list(frames.queue)
    vad = webrtcvad.Vad(2)
    for frame in queued:
        # A single sharp sample can exceed the peak threshold in a quiet room.
        samples = np.frombuffer(frame, "<i2").astype(np.float32)
        if (vad.is_speech(frame, RATE) and np.max(np.abs(samples)) > 180
                and np.sqrt(np.mean(samples * samples)) > 40):
            return True
    return False


def acknowledge(stream, frames, reply):
    if reply is None or speech_buffered(frames):
        return False
    stream.stop()
    try:
        # Check once more after capture stops, including the final callback.
        if speech_buffered(frames):
            return False
        while not frames.empty():
            frames.get_nowait()
        emit("wake_ack")
        if reply.get(timeout=5) != "ack":
            raise RuntimeError("Wake playback interrupted")
        return True
    finally:
        stream.start()


def early_reply(audio, stream, frames, reply):
    # The local grammar is only a latency hint. It never approves speech
    # or commands. Whisper still validates the original utterance below.
    if reply is None or audio is None or len(audio) > RATE * 2 or speech_buffered(frames):
        return False
    emit("wake_probe", base64.b64encode((audio * 32767).astype("<i2")).decode("ascii"))
    decision = reply.get(timeout=5)
    if decision not in ("match", "miss"):
        raise RuntimeError("Unexpected wake response")
    return decision == "match" and acknowledge(stream, frames, reply)


class KeyWake(Exception):
    """Discard audio captured before the shortcut was pressed."""


def wake_frames(frames, lost, duration):
    for frame in microphone(frames, lost, duration):
        if KEY_WAKE.is_set():
            KEY_WAKE.clear()
            raise KeyWake
        yield frame


class LiveFrames:
    """At most one speculative decode. Only the capture thread publishes text."""
    def __init__(self, frames, model, waiting=False):
        self.waiting = waiting
        self.frames = iter(frames)
        self.model = model
        self.pending = Queue(maxsize=1)
        self.candidate = None
        self.worker = None
        self.packet = bytearray()
        self.next_frame = 19
        self.last = ""

    def __iter__(self):
        return self

    def __next__(self):
        frame = next(self.frames)
        if not self.pending.empty():
            text = self.pending.get_nowait()
            if text and text != self.last and not KEY_WAKE.is_set():
                self.last = text
                emit("partial", text)
        return frame

    def send(self, frames):
        # One local pipe packet every 120 ms after the speech gate opens.
        if STREAM_PCM and not self.waiting:
            self.packet.extend(b"".join(frames))
            if len(self.packet) >= FRAME * 2 * 4:
                emit("pcm", base64.b64encode(self.packet).decode("ascii"))
                self.packet.clear()

    def speculate(self, parts, padding):
        # Run full-quality final decoding during the silence window. Any new
        # speech discards this result. No action is sent before the endpoint.
        if self.model is None or (self.worker and self.worker.is_alive()):
            return
        candidate = self.candidate = Future()
        audio = np.pad(normalized(parts), (0, padding * FRAME))

        def finish():
            try:
                candidate.set_result(decode(self.model, audio, self.waiting))
            except Exception as error:
                candidate.set_exception(error)

        self.worker = threading.Thread(target=finish, daemon=True)
        self.worker.start()

    def preview(self, parts):
        if self.model is None or len(parts) < self.next_frame or (self.worker and self.worker.is_alive()):
            return
        self.next_frame = len(parts) + 18
        # Bound CPU on long turns. A rolling caption is never a command.
        self.worker = threading.Thread(target=self._decode, args=(b"".join(parts[-240:]),), daemon=True)
        self.worker.start()

    def _decode(self, raw):
        try:
            audio = np.frombuffer(raw, dtype="<i2").astype(np.float32) / 32768
            rows, _ = self.model.transcribe(audio, language="en", beam_size=1,
                temperature=0.0, condition_on_previous_text=False, without_timestamps=True,
                max_new_tokens=100)
            text = " ".join(s.text.strip() for s in rows if s.no_speech_prob <= 0.45
                            and s.avg_logprob >= -0.9).strip()
            if text:
                self.pending.put_nowait(text[:500])
        except Exception:
            # Optional captions must never abort or replace final recognition.
            return


def command_audio(frames, lost, seconds, pause, model=None):
    # F8 during an open turn resets capture without a spoken acknowledgement.
    end = time.monotonic() + seconds
    while True:
        try:
            live = LiveFrames(wake_frames(frames, lost, end - time.monotonic()), model)
            audio = phrase(live, pause)
            return audio, live.candidate if audio is not None else None
        except KeyWake:
            with frames.mutex:
                frames.queue.clear()
            emit("listening")
            end = time.monotonic() + 25


def listen(model, device, seconds=3600, followup=False, reply=None):
    import sounddevice as sd

    candidate = None

    def final_decode(audio, waiting=False):
        if candidate is not None:
            try:
                return candidate.result(timeout=12)
            except FutureTimeout:
                raise RuntimeError("Transcription timed out")
            except Exception:
                pass
        return decode(model, audio, waiting)

    # Retain the beginning of a command spoken while the wake phrase is decoding.
    frames = Queue(maxsize=250)
    lost = threading.Event()

    def capture(data, count, timing, status):
        if status.input_overflow or count != FRAME:
            lost.set()
        try:
            frames.put_nowait(bytes(data))
        except Full:
            lost.set()

    with sd.RawInputStream(samplerate=RATE, channels=1, dtype="int16",
                           blocksize=FRAME, device=device, callback=capture) as stream:
        KEY_WAKE.clear()
        emit("listening" if followup else "ready")
        until = time.monotonic() + seconds
        while time.monotonic() < until:
            if followup:
                pause = TURN_PAUSE if seconds == FOLLOWUP_SECONDS else APPROVAL_PAUSE
                if seconds == FOLLOWUP_SECONDS:
                    audio, candidate = command_audio(frames, lost, seconds, pause, model)
                else:
                    audio = phrase(microphone(frames, lost, seconds), pause)
                result = None
                if audio is not None and reply is not None and seconds == FOLLOWUP_SECONDS:
                    result = final_decode(audio)
                    if result and WAKE.fullmatch(result[0]):
                        acknowledge(stream, frames, reply)
                        emit("listening")
                        audio, candidate = command_audio(frames, lost, 25, TURN_PAUSE, model)
                        result = None
                    elif result is None:
                        emit("unclear")
                        return "retry"
                break
            try:
                source = wake_frames(frames, lost, until - time.monotonic())
                # Standby stays private: no caption packets or route preparation.
                # Overlap wake validation with the end pause for inline commands.
                wake = LiveFrames(source, model, waiting=True) if STREAM_PCM else source
                audio = phrase(wake, WAKE_PAUSE)
                candidate = wake.candidate if STREAM_PCM and audio is not None else None
            except KeyWake:
                # Discard buffered pre-key audio, without playing a voice greeting.
                with frames.mutex:
                    frames.queue.clear()
                emit("listening")
                audio, candidate = command_audio(frames, lost, 25, TURN_PAUSE, model)
                result = None
                break
            greeted = early_reply(audio, stream, frames, reply)
            result = final_decode(audio, waiting=True)
            if result is None:
                if greeted:
                    emit("ready")
                continue
            if result[0]:
                break
            if lost.is_set():
                raise RuntimeError("audio was interrupted")
            if not greeted:
                acknowledge(stream, frames, reply)
            emit("listening")
            audio, candidate = command_audio(frames, lost, 25, TURN_PAUSE, model)
            result = None
            break
        else:
            emit("timeout")
            return
    if lost.is_set():
        raise RuntimeError("audio was interrupted")
    if result is None:
        if followup and audio is None:
            emit("idle")
            return "idle"
        emit("processing")
        result = final_decode(audio)
    if not result or not result[0]:
        emit("unclear")
        return "retry"
    text, uncertain = result
    if followup:
        text = WAKE.sub("", text, count=1)
        if not text:
            emit("unclear")
            return "retry"
    emit("review" if uncertain else "draft", text)
    return "retry" if uncertain else True


def check(model):
    from faster_whisper.audio import decode_audio

    passed = []
    for index, line in enumerate(sys.stdin.buffer):
        audio = decode_audio(io.BytesIO(base64.b64decode(line)), sampling_rate=RATE)
        padded = np.pad(audio, (RATE // 2, RATE * 2))
        if index == 4:
            padded = padded * 0.18 + np.random.default_rng(41).normal(0, 0.001, len(padded))
        raw = (padded * 32767).astype("<i2").tobytes()
        frames = (raw[i:i + 960] for i in range(0, len(raw) - 959, 960))
        if index == 7:
            def realtime(source):
                for frame in source:
                    time.sleep(0.03)
                    yield frame
            live = LiveFrames(realtime(frames), model)
            sample = phrase(live, TURN_PAUSE)
            if not live.last or sample is None:
                raise RuntimeError("No live caption before final decoding")
            result = live.candidate.result(timeout=12) if live.candidate else decode(model, sample, False)
            passed.append(bool(result and "computer" in result[0].lower()))
            continue
        sample = phrase(frames, WAKE_PAUSE)
        result = decode(model, sample, index != 1)
        print(json.dumps(result), flush=True)
        text = result[0].lower() if result else None
        passed.append([
            text == "",
            "calculator" in (text or ""),
            "notepad" in (text or ""),
            text is None,
            "calculator" in (text or ""),
            "youtube" in (text or "").replace(" ", "") and not result[1],
            bool(text and launch_text(text) == "open dsa mentor" and not result[1]),
        ][index])
    if len(passed) != 8 or not all(passed):
        sys.exit(1)
    print("Local speech checks passed (synthetic audio, no microphone).")


def parent_guard(resume=None):
    # Closing the pipe ends capture even if the Windows launcher disappears.
    while resume is not None:
        signal = sys.stdin.buffer.readline(16).removeprefix(b"\xef\xbb\xbf").rstrip(b"\r\n")
        if signal == b"hotkey":
            KEY_WAKE.set()
            continue
        if signal not in (b"next", b"wake", b"ack", b"match", b"miss", b"approval"):
            break
        try:
            resume.put_nowait(signal == b"next" if signal in (b"next", b"wake") else signal.decode("ascii"))
        except Full:
            break
    if resume is None:
        sys.stdin.buffer.read(1)
    os._exit(0)


def conversation(model, device, resume):
    # Never open a follow-up stream before the companion finishes speaking.
    followup = False
    while True:
        seconds = 15 if followup == "approval" else FOLLOWUP_SECONDS if followup else 3600
        result = listen(model, device, seconds, followup=bool(followup), reply=resume)
        if not result:
            return
        try:
            # Agent workflows can take two minutes before a long spoken report.
            followup = resume.get(timeout=480)
            if not isinstance(followup, bool) and followup != "approval":
                return
        except Empty:
            return
        # Only a fresh utterance may follow unclear audio, never an approval.
        if followup and (result == "idle" or (result == "retry" and followup == "approval")):
            return



def load_recognizer(device="auto"):
    """Use only installed CUDA libraries. Always keep a CPU path."""
    from faster_whisper import WhisperModel
    if device not in ("auto", "cpu", "cuda"):
        raise ValueError("Invalid speech device")
    if device != "cpu":
        try:
            import ctranslate2
            if not ctranslate2.get_cuda_device_count():
                raise RuntimeError("No GPU")
            lib = Path(os.environ["LOCALAPPDATA"]) / "Programs/Ollama/lib/ollama/cuda_v12"
            if (lib / "cublas64_12.dll").is_file():
                # Only this isolated speech process sees the runtime directory.
                if str(lib) not in os.environ.get("PATH", "").split(os.pathsep):
                    os.environ["PATH"] = str(lib) + os.pathsep + os.environ.get("PATH", "")
            gpu = WhisperModel(str(MODEL), device="cuda", compute_type="int8_float16",
                               local_files_only=True)
            # Exercise actual kernels, not just driver detection.
            decode(gpu, np.zeros(RATE, dtype=np.float32), False)
            return gpu, "cuda"
        except (RuntimeError, ValueError, OSError, KeyError) as exc:
            if device == "cuda":
                raise
            print("Speech GPU unavailable:", type(exc).__name__, file=sys.stderr)
    return WhisperModel(str(MODEL), device="cpu", compute_type="int8",
                        cpu_threads=6, local_files_only=True), "cpu"


class LocalRecognizer:
    """Retry a failed CUDA decode once locally, then stay on CPU for this session."""
    def __init__(self, device="auto"):
        self.model, self.device = load_recognizer(device)
        self.lock = threading.Lock()

    def transcribe(self, audio, **options):
        with self.lock:
            try:
                segments, info = self.model.transcribe(audio, **options)
                # Whisper defers inference until its segment generator is consumed.
                return list(segments), info
            except (RuntimeError, OSError):
                if self.device != "cuda":
                    raise
                print("GPU speech interrupted. Switching to CPU.", file=sys.stderr)
                self.model, self.device = load_recognizer("cpu")
                segments, info = self.model.transcribe(audio, **options)
                return list(segments), info


def benchmark():
    from faster_whisper.audio import decode_audio
    samples = []
    for line in sys.stdin.buffer:
        text, encoded = line.decode("utf-8-sig").strip().split("|", 1)
        audio = decode_audio(io.BytesIO(base64.b64decode(encoded)), sampling_rate=RATE)
        samples.append((text, np.pad(audio, (FRAME * 5, FRAME * TURN_PAUSE))))
    if len(samples) != 30:
        raise ValueError("Expected 30 synthetic phrases")
    for device in ("cpu", "cuda"):
        try:
            model, _ = load_recognizer(device)
        except (RuntimeError, OSError, ValueError, KeyError):
            if device == "cpu":
                raise
            print("CUDA unavailable")
            return
        decode(model, samples[0][1], False)
        times, correct, accepted = [], 0, 0
        def normalize(s):
            return re.sub(r"[^a-z0-9]", "", s.lower())
        for expected, audio in samples:
            start = time.perf_counter()
            result = decode(model, audio, False)
            times.append((time.perf_counter() - start) * 1000)
            if result and normalize(result[0]) == normalize(expected):
                correct += 1
                accepted += int(not result[1])
        print(f"{device} warm decode p50={np.median(times):.0f} ms "
              f"p95={np.percentile(times, 95):.0f} ms "
              f"matched={correct}/30 confident matches={accepted}/30", flush=True)
        del model

if __name__ == "__main__":
    if sys.argv[1:2] == ["--benchmark"]:
        benchmark()
        sys.exit(0)
    if sys.argv[1] == "--devices":
        import sounddevice as sd
        for i, entry in enumerate(sd.query_devices()):
            if entry["max_input_channels"]:
                print(i, entry["name"], sd.query_hostapis(entry["hostapi"])["name"])
        sys.exit(0)
    if sys.argv[1] in ("--listen", "--conversation"):
        resume = Queue(maxsize=1)
        threading.Thread(target=parent_guard, args=(resume,), daemon=True).start()
    try:
        model = LocalRecognizer(os.environ.get("JARVIS_SPEECH_DEVICE", "auto").lower())
        if sys.argv[1] in ("--check", "--test-mic"):
            print("Speech device:", model.device, file=sys.stderr, flush=True)
    except Exception:
        emit("model_error")
        sys.exit(1)
    if sys.argv[1] == "--check":
        check(model)
    elif sys.argv[1] in ("--listen", "--test-mic", "--conversation"):
        try:
            device = int(sys.argv[2])
            device = None if device == -1 else device
            if sys.argv[1] == "--conversation":
                conversation(model, device, resume)
            else:
                if sys.argv[1] == "--test-mic":
                    listen(model, device, 30)
                else:
                    listen(model, device, reply=resume)
        except Exception:
            emit("audio_error")
            sys.exit(1)
