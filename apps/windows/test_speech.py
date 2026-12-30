"""Run with the companion venv. No microphone, model, network or API required."""
from types import SimpleNamespace
import unittest
import subprocess
import sys
from unittest.mock import patch

import numpy as np
import speech


class SpeechTests(unittest.TestCase):
    def test_gpu_fallback_in_lazy_decode(self):
        def broken():
            raise RuntimeError("out of memory")
            yield None
        gpu = SimpleNamespace(transcribe=lambda *a, **kw: (broken(), None))
        cpu = SimpleNamespace(transcribe=lambda *a, **kw: (["ok"], None))
        with patch.object(speech, "load_recognizer", side_effect=[(gpu, "cuda"), (cpu, "cpu")]) as load:
            model = speech.LocalRecognizer()
            for _ in range(2):
                self.assertEqual(model.transcribe(None)[0], ["ok"])
            self.assertEqual(load.call_count, 2)
            self.assertEqual(model.device, "cpu")

    def test_only_confident_simple_controls_finish_early(self):
        sound = bytes([16])*960
        for result, expected in [(("Scroll down.", False),10), (("Pause",True),28),
                                 (("Open YouTube",False),24), (("Pause and wait",False),24)]:
            live = speech.LiveFrames([sound]*28 + [bytes(960)]*60, None)
            def finish(parts, padding):
                live.candidate = speech.Future()
                live.candidate.set_result(result)
            live.speculate = finish
            with patch.object(speech.webrtcvad, "Vad") as vad:
                vad.return_value.is_speech.side_effect = lambda frame, rate: frame==sound
                audio = speech.phrase(live,speech.TURN_PAUSE)
                self.assertEqual(len(audio), (28+expected)*speech.FRAME)

    def test_pause_then_correction_replaces_candidate(self):
        sound, silence = bytes([16])*960, bytes(960)
        for first, gap in [("Search YouTube for...", 40), ("Open YouTube.", 21),
                           ("Open Gmail and", 45), ("Actually", 39)]:
            frames = [sound]*25 + [silence]*gap + [sound]*20 + [silence]*65
            live = speech.LiveFrames(frames, None)
            results = iter([(first, False), ("Open Gmail and Calendar", False)])
            def finish(parts, padding):
                live.candidate = speech.Future()
                live.candidate.set_result(next(results))
            live.speculate = finish
            with patch.object(speech.webrtcvad, "Vad") as vad, patch.object(speech, "emit"):
                vad.return_value.is_speech.side_effect = lambda frame, rate: frame==sound
                audio = speech.phrase(live, speech.TURN_PAUSE)
                self.assertEqual(live.candidate.result()[0], "Open Gmail and Calendar")
                self.assertGreaterEqual(len(audio)//speech.FRAME, 45+gap+min(48,gap+8))

    def test_endpoint_guards(self):
        def threshold(text, gap=0, pause=speech.TURN_PAUSE):
            pending = speech.Future()
            pending.set_result((text, False))
            return speech.endpoint_frames(pause,pause,30,gap,pending)
        self.assertEqual(threshold("Open the third one."),10)
        self.assertEqual(threshold("Scroll down",18),26)
        self.assertEqual(threshold("Pause",pause=speech.APPROVAL_PAUSE),48)
        self.assertEqual(threshold("",pause=speech.WAKE_PAUSE),18)
        self.assertEqual(threshold("Search for",pause=speech.WAKE_PAUSE),50)
        self.assertEqual(threshold("Open YouTube and then"),50)
        self.assertEqual(threshold("Resume",pause=speech.WAKE_PAUSE),10)
        self.assertEqual(speech.endpoint_frames(16,16,40,0,speech.Future()),24)
        self.assertEqual(speech.endpoint_frames(16,16,40,0,None),24)

    def test_stream_packets_preserve_audio_and_never_publish_standby(self):
        blocks = [bytes([index])*960 for index in range(12)]
        with patch.object(speech, "STREAM_PCM", True), patch.object(speech, "emit") as emit:
            wake = speech.LiveFrames([], None, waiting=True)
            wake.send(blocks)
            emit.assert_not_called()
            live = speech.LiveFrames([], None)
            for block in blocks:
                live.send([block])
            self.assertEqual([call.args[0] for call in emit.call_args_list], ["pcm"]*3)
            self.assertEqual(b"".join(speech.base64.b64decode(call.args[1])
                                      for call in emit.call_args_list), b"".join(blocks))

    def test_streamed_followup_only_dispatches_once_after_silence(self):
        sound = bytes([16])*960
        frames = [sound]*28 + [bytes(960)]*speech.TURN_PAUSE
        seen = []
        def source(*args):
            for frame in frames:
                seen.append(frame)
                yield frame
        events = []
        def record(state, text=""):
            events.append((state, len(seen), text))
        with patch("sounddevice.RawInputStream"), patch.object(speech, "STREAM_PCM", True), \
                patch.object(speech, "microphone", source), patch.object(speech, "emit", record), \
                patch.object(speech.webrtcvad, "Vad") as vad, \
                patch.object(speech, "decode", return_value=("Open chess", False)) as decode:
            vad.return_value.is_speech.side_effect = lambda frame, rate: frame == sound
            self.assertTrue(speech.listen(object(), None, speech.FOLLOWUP_SECONDS,
                                          followup=True, reply=speech.Queue()))
        self.assertTrue(any(state=="pcm" and n<28 for state,n,_ in events))
        self.assertEqual([e for e in events if e[0] in ("draft","review")],
                         [("draft",len(frames),"Open chess")])
        decode.assert_called_once()

    def test_wake_candidate_requires_wake_validation(self):
        model = object()
        with patch.object(speech, "decode", return_value=None) as decode:
            wake = speech.LiveFrames([], model, waiting=True)
            wake.speculate([bytes(960)]*12, 4)
            self.assertIsNone(wake.candidate.result(timeout=2))
            self.assertTrue(decode.call_args.args[2])

    def test_live_caption_never_becomes_a_command(self):
        row = SimpleNamespace(text="Open chess", avg_logprob=-0.2, no_speech_prob=0.01)
        model = SimpleNamespace(transcribe=lambda *args, **kwargs: ([row], None))
        sound = b"\x10\x10" * speech.FRAME
        live = speech.LiveFrames([sound] * 4, model)
        with patch.object(speech, "emit") as emit:
            live.preview([sound] * 40)
            live.worker.join(2)
            next(live)
            live.preview([sound] * 90)
            live.worker.join(2)
            next(live)
            emit.assert_called_once_with("partial", "Open chess")
            self.assertIsNone(live.candidate)

    @patch.object(speech, "STREAM_PCM", True)
    def test_resume_speaking_discards_early_result(self):
        sound = b"\x10\x10" * speech.FRAME
        silence = bytes(2 * speech.FRAME)
        for resumed in (False, True):
            frames = [sound] * 15 + [silence] * 10
            if resumed:
                frames += [sound] * 10
            live = speech.LiveFrames(frames + [silence] * 25, object())
            with patch.object(speech.webrtcvad, "Vad") as vad, patch.object(
                    speech, "decode", return_value=("Open", False)), patch.object(speech, "emit") as emit:
                vad.return_value.is_speech.side_effect = lambda frame, rate: frame == sound
                first = []
                original = live.speculate
                def record(parts, padding):
                    original(parts, padding)
                    live.worker.join(2)
                    first.append(live.candidate)
                live.speculate = record
                audio = speech.phrase(live, speech.TURN_PAUSE)
                self.assertIsNotNone(audio)
                self.assertEqual(len(first), 2 if resumed else 1)
                self.assertIs(live.candidate, first[-1])
                if resumed:
                    self.assertIsNot(live.candidate, first[0])
                self.assertEqual({c.args[0] for c in emit.call_args_list}, {"pcm"})

    def test_approval_audio_has_no_live_decode(self):
        sound = b"\x10\x10" * speech.FRAME
        with patch.object(speech.webrtcvad, "Vad") as vad, patch.object(speech, "emit") as emit:
            vad.return_value.is_speech.side_effect = lambda frame, rate: frame == sound
            with patch.object(speech.LiveFrames, "speculate") as early:
                speech.phrase([sound]*90 + [bytes(960)]*50, speech.APPROVAL_PAUSE)
                early.assert_not_called()
                emit.assert_not_called()

    def test_uncertain_turn_accepts_rephrase_but_never_approval(self):
        with patch.object(speech, "listen", side_effect=["retry", True, False]) as listen:
            with patch("queue.Queue.get", side_effect=[False, False]):
                speech.conversation(None, None, speech.Queue())
        self.assertEqual([call.kwargs["followup"] for call in listen.call_args_list], [False]*3)
        with patch.object(speech, "listen", side_effect=["retry", True, False]) as listen:
            with patch("queue.Queue.get", side_effect=[True, True]):
                speech.conversation(None, None, speech.Queue())
        self.assertEqual([call.kwargs["followup"] for call in listen.call_args_list], [False, True, True])
        with patch.object(speech, "listen", return_value="retry") as listen:
            with patch("queue.Queue.get", return_value="approval"):
                speech.conversation(None, None, speech.Queue())
        self.assertEqual(listen.call_count, 1)

    def test_idle_and_commands_require_fresh_wake(self):
        with patch.object(speech, "listen", side_effect=[True, "idle", True, False]) as listen:
            with patch("queue.Queue.get", side_effect=[True, False, False]):
                speech.conversation(None, None, speech.Queue())
        self.assertEqual([call.kwargs["followup"] for call in listen.call_args_list],
                         [False, True, False, False])

    def test_idle_cannot_resume_without_wake(self):
        with patch.object(speech, "listen", side_effect=[True, "idle"]) as listen:
            with patch("queue.Queue.get", return_value=True):
                speech.conversation(None, None, speech.Queue())
        self.assertEqual(listen.call_count, 2)

    def test_conversation_requires_resume_and_stops_on_uncertainty(self):
        with patch.object(speech, "listen", side_effect=[True, False]) as listen:
            with patch("queue.Queue.get", return_value=True) as resume:
                speech.conversation(None, None, speech.Queue())
                resume.assert_called_once_with(timeout=480)
                self.assertEqual(listen.call_count, 2)
                self.assertTrue(listen.call_args.kwargs["followup"])
                self.assertEqual(listen.call_args.args[2], 120)

    def test_mic_stays_off_if_no_resume(self):
        with patch.object(speech, "listen", return_value=True) as listen:
            with patch("queue.Queue.get", side_effect=speech.Empty):
                speech.conversation(None, None, speech.Queue())
                self.assertEqual(listen.call_count, 1)
                self.assertFalse(listen.call_args.kwargs["followup"])
                self.assertEqual(listen.call_args.args[2], 3600)

    def test_conversation_continues_past_ten_turns(self):
        with patch.object(speech, "listen", side_effect=[True]*10+[False]) as listen:
            with patch("queue.Queue.get", return_value=True):
                speech.conversation(None, None, speech.Queue())
                self.assertEqual(listen.call_count, 11)
                self.assertTrue(listen.call_args.kwargs["followup"])

    def test_calendar_approval_keeps_short_window(self):
        replies = speech.Queue()
        replies.put("approval")
        replies.put(True)
        with patch.object(speech, "listen", side_effect=[True, True, False]) as listen:
            speech.conversation(None, None, replies)
        self.assertEqual([c.args[2] for c in listen.call_args_list], [3600, 15, 120])

    def test_keyboard_wake_discards_old_audio_and_requires_new_command(self):
        events = []
        class Input:
            def __init__(self, **kw): pass
            def __enter__(self): return self
            def __exit__(self, *args): pass
            def stop(self): events.append("off")
            def start(self): events.append("on")
        replies = speech.Queue()
        def emit(state, text=""):
            events.append(state)
            if state=="ready":
                speech.KEY_WAKE.set()
            if state=="wake_ack":
                replies.put("ack")
        with patch("sounddevice.RawInputStream",Input), patch.object(speech,"microphone",side_effect=[iter([b"before"]),iter([b"after"])]), \
             patch.object(speech,"phrase",lambda frames, _: next(frames)), patch.object(speech,"emit",emit), \
             patch.object(speech,"decode",return_value=("Read my tasks",False)) as decode:
            speech.listen(None,None,2,reply=replies)
            decode.assert_called_once_with(None,b"after",False)
        self.assertFalse(speech.KEY_WAKE.is_set())
        self.assertEqual(events,["ready","listening","processing","draft"])
        self.assertTrue(replies.empty())

    def test_f8_resets_followup_silently(self):
        events = []
        def emit(state, text=""):
            events.append(state)
            if len(events) == 1:
                speech.KEY_WAKE.set()
        with patch("sounddevice.RawInputStream"), patch.object(speech, "emit", emit), \
                patch.object(speech, "microphone", side_effect=[iter([b"old"]), iter([b"fresh"])]), \
                patch.object(speech, "phrase", lambda frames, _: next(frames)), \
                patch.object(speech, "decode", return_value=("Open YouTube", False)) as decode:
            speech.listen(None, None, speech.FOLLOWUP_SECONDS, followup=True, reply=speech.Queue())
        decode.assert_called_once_with(None, b"fresh", False)
        self.assertEqual(events, ["listening", "listening", "draft"])

    def test_parent_shutdown_stops_child(self):
        # Exercise the pipe guard alone, without loading a model or opening audio.
        child = subprocess.run(
            [sys.executable, "-c", "from speech import parent_guard; parent_guard(); exit(1)"],
            cwd=speech.MODEL.parents[1], input=b"", timeout=15, check=False,
        )
        self.assertEqual(child.returncode, 0)

    def test_silence_and_click_do_not_trigger(self):
        silence = bytes(960)
        self.assertIsNone(speech.phrase([silence] * 100, 27))
        self.assertIsNone(speech.phrase([silence] * 20 + [b"\x7f" * 960] + [silence] * 40, 27))

    def test_pause_and_pre_roll(self):
        speech_frame = np.full(480, 2000, dtype="<i2").tobytes()
        silent = bytes(960)
        frames = [silent] * 16 + [speech_frame] * 15 + [silent] * 35 + [speech_frame] * 12 + [silent] * 50
        with patch.object(speech.webrtcvad, "Vad") as vad:
            vad.return_value.is_speech.side_effect = lambda frame, rate: frame == speech_frame
            audio = speech.phrase(frames, 48)
        self.assertEqual(np.count_nonzero(audio), 27 * 480)
        self.assertEqual(audio[0], 0)

    def test_adaptive_turn_timing(self):
        sound = np.full(480, 2000, dtype="<i2").tobytes()
        silence = bytes(960)
        with patch.object(speech.webrtcvad, "Vad") as vad:
            vad.return_value.is_speech.side_effect = lambda frame, rate: frame == sound
            for count, pause, expected in [(30, speech.TURN_PAUSE, 16), (90, speech.TURN_PAUSE, 30),
                                           (170, speech.TURN_PAUSE, 36), (30, speech.APPROVAL_PAUSE, 48)]:
                audio = speech.phrase([sound] * count + [silence] * 60, pause)
                self.assertEqual(len(audio), (count + expected) * speech.FRAME)
            audio = speech.phrase([sound]*90 + [silence]*28 + [sound]*20 + [silence]*60, speech.TURN_PAUSE)
            self.assertEqual(np.count_nonzero(audio), 110 * speech.FRAME)

    def test_strict_wake_and_uncertain_command(self):
        def run(text, score=-0.4, waiting=True):
            row = SimpleNamespace(text=text, avg_logprob=score, no_speech_prob=0.1)
            model = SimpleNamespace(transcribe=lambda *a, **kw: ([row], None))
            return speech.decode(model, np.zeros(16000), waiting)
        for text in ["Hey Jarvison", "I said hey Jarvis", "Jarvis", "Hey Travis", "Open Chrome"]:
            self.assertIsNone(run(text))
        self.assertIsNone(run("Hey Jarvis", -1.1))
        self.assertEqual(run("Hey, Jarvis!"), ("", False))
        self.assertEqual(run("Hey Jarvi s."), ("", False))
        self.assertEqual(run("Hey Jar vis!"), ("", False))
        self.assertEqual(run("HEY JARVIS, Open Chrome"), ("Open Chrome", False))
        self.assertEqual(run("Read note Ideas", -0.8, False), ("Read note Ideas", True))

    def test_short_launch_needs_matching_second_pass(self):
        def check(first, second, waiting=False):
            texts = iter([first, second])
            def transcribe(*args, **kwargs):
                return [SimpleNamespace(text=next(texts), avg_logprob=-0.75, no_speech_prob=0.1)], None
            return speech.decode(SimpleNamespace(transcribe=transcribe), np.zeros(16000), waiting)[1]
        self.assertFalse(check("Open YouTube.", "open youtube"))
        self.assertFalse(check("Hey Jarvis, open chess", "Hey Jarvis open chess.", True))
        self.assertTrue(check("Hey Jarvis open chess", "open chess", True))
        self.assertTrue(check("Open YouTube", "Open Chrome"))
        self.assertTrue(check("Open YouTube and delete a file", "Open YouTube and delete a file"))
        self.assertTrue(check("Cancel meeting", "Cancel meeting"))
        self.assertFalse(check("Open D.S.A. Mentor.", "Open DSA Mentor"))
        self.assertFalse(check("Hey Jarvis open code reviewer", "Hey Jarvis open code reviewer", True))
        self.assertFalse(check("Open System Design Architect", "Open System Design Architect"))
        self.assertTrue(check("Open DSA Mentor", "Open Code Reviewer"))
        self.assertTrue(check("Open DSA Mentor then open Gmail", "Open DSA Mentor then open Gmail"))

    def test_followup_wake_replies_and_accepts_command(self):
        replies = speech.Queue()
        replies.put("ack")
        with patch("sounddevice.RawInputStream"), patch.object(speech, "phrase", return_value=np.zeros(16000)), \
             patch.object(speech, "decode", side_effect=[("Hey Jarvis!", False), ("Open chess", False)]), \
             patch.object(speech, "emit") as emit:
            self.assertTrue(speech.listen(None, None, 120, followup=True, reply=replies))
            self.assertEqual([c.args[0] for c in emit.call_args_list],
                             ["listening", "wake_ack", "listening", "processing", "draft"])
            emit.assert_called_with("draft", "Open chess")

    def test_audio_during_wake_decode_is_preserved(self):
        events = []
        stream = SimpleNamespace()
        class Input:
            def __init__(self, **kw):
                stream.push = lambda data: kw["callback"](data, 480, None, SimpleNamespace(input_overflow=False))
            def __enter__(self):
                stream.push(b"a" * 960)
            def __exit__(self, *args):
                pass
        def decode(model, audio, waiting):
            if waiting:
                stream.push(b"b" * 960)
                return "", False
            self.assertEqual(audio, b"b" * 960)
            return "Open Calculator", False
        with patch("sounddevice.RawInputStream", Input), patch.object(speech, "decode", decode), \
             patch.object(speech, "phrase", lambda frames, _: next(frames)), \
             patch.object(speech, "emit", lambda *args: events.append(args)):
            speech.listen(None, None, 1)
        self.assertEqual(events, [("ready",), ("listening",), ("processing",), ("draft", "Open Calculator")])

    def test_reply_stops_capture_until_ack(self):
        events = []
        frames = speech.Queue()
        frames.put(bytes(960))
        stream = SimpleNamespace(stop=lambda: events.append("off"), start=lambda: events.append("on"))
        replies = speech.Queue()
        def respond(state):
            events.append(state)
            replies.put("ack")
        with patch.object(speech, "emit", respond):
            speech.acknowledge(stream, frames, replies)
        self.assertEqual(events, ["off", "wake_ack", "on"])
        self.assertTrue(frames.empty())
        self.assertTrue(replies.empty())

    def test_skip_reply_when_command_has_started(self):
        frames = speech.Queue()
        frames.put(np.full(480, 1500, dtype="<i2").tobytes())
        with patch.object(speech.webrtcvad, "Vad") as vad, patch.object(speech, "emit") as emit:
            vad.return_value.is_speech.return_value = True
            speech.acknowledge(None, frames, speech.Queue())
            emit.assert_not_called()
        self.assertEqual(frames.qsize(), 1)

    def test_inline_command_does_not_get_wake_reply(self):
        with patch("sounddevice.RawInputStream"), patch.object(speech,"phrase",return_value=np.zeros(48000)), \
             patch.object(speech,"decode",return_value=("Open Calculator",False)), \
             patch.object(speech,"acknowledge") as reply, patch.object(speech,"emit") as emit:
            speech.listen(None, None, 1, reply=speech.Queue())
            reply.assert_not_called()
            emit.assert_called_with("draft","Open Calculator")

    def test_fast_greeting_still_requires_whisper(self):
        events = []
        class Input:
            def __init__(self, **kw): pass
            def __enter__(self): return self
            def __exit__(self, *args): pass
            def stop(self): events.append("off")
            def start(self): events.append("on")
        replies = speech.Queue()
        def emit(state, text=""):
            events.append(state)
            if state == "wake_probe":
                replies.put("match")
            if state == "wake_ack":
                replies.put("ack")
        with patch("sounddevice.RawInputStream", Input), patch.object(speech,"phrase",side_effect=[np.zeros(16000), np.zeros(48000)]), \
             patch.object(speech,"decode",side_effect=[None,("Open Calculator",False)]), patch.object(speech,"emit",emit):
            speech.listen(None, None, 2, reply=replies)
        self.assertEqual(events[:6], ["ready","wake_probe","off","wake_ack","on","ready"])
        self.assertEqual(events.count("draft"), 1)

    def test_standalone_wake_greets_once_before_command(self):
        events = []
        class Input:
            def __init__(self, **kw): pass
            def __enter__(self): return self
            def __exit__(self, *args): pass
            def stop(self): events.append("off")
            def start(self): events.append("on")
        for decision in ("match","miss"):
            events.clear()
            replies = speech.Queue()
            def emit(state, text=""):
                events.append(state)
                if state=="wake_probe":
                    replies.put(decision)
                if state=="wake_ack":
                    replies.put("ack")
            with patch("sounddevice.RawInputStream",Input), patch.object(speech,"phrase",return_value=np.zeros(16000)), \
                 patch.object(speech,"decode",side_effect=[("",False),("Read my tasks",False)]), patch.object(speech,"emit",emit):
                speech.listen(None,None,2,reply=replies)
            self.assertEqual(events,["ready","wake_probe","off","wake_ack","on","listening","processing","draft"])


if __name__ == "__main__":
    unittest.main()
