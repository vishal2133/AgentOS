"""Offline Jenny synthesis. Only base64 text and WAV data cross the pipes."""
import base64
import io
from pathlib import Path
import sys
import wave

from piper import PiperVoice, SynthesisConfig

MODEL = Path(__file__).parent / "data/voice/en_GB-jenny_dioco-medium.onnx"
STYLE = SynthesisConfig(length_scale=1.14, volume=0.78, noise_scale=0.5, noise_w_scale=0.333)


def render(voice, text):
    if not text.strip() or len(text) > 1600:
        raise ValueError("Invalid speech length")
    audio = io.BytesIO()
    with wave.open(audio, "wb") as out:
        rate = voice.config.sample_rate
        out.setparams((1, 2, rate, 0, "NONE", ""))
        for index, chunk in enumerate(voice.synthesize(text, syn_config=STYLE)):
            if index:
                out.writeframes(bytes(2 * int(rate * 0.24)))
            out.writeframes(chunk.audio_int16_bytes)
    return audio.getvalue()


if __name__ == "__main__":
    voice = PiperVoice.load(MODEL)
    for line in sys.stdin.buffer:
        text = base64.b64decode(line).decode("utf-8-sig")
        print(base64.b64encode(render(voice, text)).decode("ascii"), flush=True)
