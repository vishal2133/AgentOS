"""Local level check. Keep only per-frame statistics and never write audio."""
import math
import time

import numpy as np
import sounddevice as sd


def db(level):
    return 20 * math.log10(max(float(level), 1) / 32768)


def measure(seconds):
    levels = []
    clipped = 0
    lost = 0
    with sd.RawInputStream(channels=1, dtype="int16", samplerate=16000, blocksize=480) as stream:
        for _ in range(round(seconds / 0.03)):
            frame, overflow = stream.read(480)
            lost += int(overflow)
            samples = np.frombuffer(frame, dtype="<i2").astype(np.float32)
            rms = np.sqrt(np.mean(samples * samples))
            levels.append(rms)
            clipped += int(np.max(np.abs(samples)) >= 32760)
            print("\rLevel: [%-40s] %5.1f dBFS" % ("#" * max(0, int(40 + db(rms) / 2)), db(rms)),
                  end="", flush=True)
    print()
    return levels, clipped, lost


def main():
    print("Default input:", sd.query_devices(kind="input")["name"])
    print("Local microphone check. No audio is saved.")
    input("Press Enter, then stay quiet for 3 seconds. ")
    time.sleep(0.6)
    quiet, _, lost = measure(3)
    print("Speak normally for 7 seconds. Repeat: Today is a good day to study algorithms.")
    speech, clipped, dropped = measure(7)
    floor = db(np.median(quiet))
    voice = db(np.percentile(speech, 90))
    print(f"Room: {floor:.1f} dBFS | Speech: {voice:.1f} dBFS | Difference: {voice-floor:.1f} dB")
    print(f"Near-clipping frames: {clipped} | Input overflows: {lost+dropped}")
    if lost + dropped:
        print("Audio dropped out. Close other recording apps and repeat.")
    if clipped:
        print("Check for loud sounds. If your voice sounds distorted, lower input gain slightly.")
    elif voice - floor < 10:
        print("Little separation from room noise. Move closer or reduce fan noise and repeat.")
    elif voice < -42:
        print("Speech is quiet. Move closer and check that the microphone openings are clear.")
    else:
        print("Speech stands out above the room. Next check the words Jarvis hears with -TestMic.")


if __name__ == "__main__":
    main()
