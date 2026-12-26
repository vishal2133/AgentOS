"""Run with the companion venv. No microphone, model, network or API required."""
from types import SimpleNamespace
import unittest
import subprocess
import sys
from unittest.mock import patch

import numpy as np
import speech


class SpeechTests(unittest.TestCase):
    def test_uncertain_turn_rearms_only_with_fresh_wake(self):
        with patch.object(speech, "listen", side_effect=["retry", True, False]) as listen:
            with patch("queue.Queue.get", side_effect=[False, False]):
                speech.conversation(None, None, speech.Queue())
        self.assertEqual([call.kwargs["followup"] for call in listen.call_args_list], [False]*3)
        with patch.object(speech, "listen", return_value="retry") as listen:
            with patch("queue.Queue.get", return_value=True):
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
            for count, pause, expected in [(30, speech.TURN_PAUSE, 24), (90, speech.TURN_PAUSE, 32),
                                           (170, speech.TURN_PAUSE, 40), (30, speech.APPROVAL_PAUSE, 48)]:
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
