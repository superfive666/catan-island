#!/usr/bin/env python3
"""Synthesises every CatIsland sound effect from scratch and encodes it for the APK.

No recording, sample or third-party audio goes in: each sound is built from sine partials, seeded noise and simple
filters below, so the output is our own work (see ../CREDITS.md). The synthesis is deterministic (fixed seeds, pure
stdlib); the Ogg Opus encode is bit-exact for a given ffmpeg/libopus build.

Usage:
    python3 synth.py <out_dir> [--wav <wav_dir>]

Writes <out_dir>/sfx_<name>.ogg (mono, 48 kHz Opus) and prints each file's size and SHA-256. Needs ffmpeg with
libopus on PATH. --wav also keeps the 16-bit PCM masters (for listening; they are not committed).
"""

from __future__ import annotations

import argparse
import hashlib
import math
import random
import shutil
import struct
import subprocess
import sys
import tempfile
import wave
from pathlib import Path
from typing import Callable

SR = 48_000
OPUS_BITRATE = "40k"

Buffer = list[float]


# ---- primitives -------------------------------------------------------------------------------------------------


def silence(seconds: float) -> Buffer:
    """A buffer of [seconds] of silence."""
    return [0.0] * int(seconds * SR)


def add_partial(
    buf: Buffer,
    start: float,
    freq: float,
    amp: float,
    decay: float,
    attack: float = 0.002,
    vibrato: float = 0.0,
) -> None:
    """Adds a sine at [freq] Hz from [start] s: linear [attack], then exponential decay (time constant [decay] s)."""
    first = int(start * SR)
    length = min(len(buf) - first, int(decay * 7 * SR))
    phase = 0.0
    for i in range(max(length, 0)):
        t = i / SR
        env = min(1.0, t / attack) * math.exp(-t / decay) if attack > 0 else math.exp(-t / decay)
        f = freq * (1 + vibrato * math.sin(2 * math.pi * 5.5 * t) * min(1.0, t / 0.15))
        phase += 2 * math.pi * f / SR
        buf[first + i] += amp * env * math.sin(phase)


def add_noise(buf: Buffer, start: float, decay: float, amp: float, rng: random.Random, shape=None) -> None:
    """Adds a white-noise burst from [start] s with exponential [decay], optionally through [shape] (a filter)."""
    first = int(start * SR)
    length = min(len(buf) - first, int(decay * 7 * SR))
    burst = [amp * math.exp(-(i / SR) / decay) * rng.uniform(-1, 1) for i in range(max(length, 0))]
    if shape is not None:
        burst = shape(burst)
    for i, v in enumerate(burst):
        buf[first + i] += v


def bandpass(freq: float, q: float) -> Callable[[Buffer], Buffer]:
    """An RBJ biquad band-pass (constant 0 dB peak gain) at [freq] Hz."""
    w = 2 * math.pi * freq / SR
    alpha = math.sin(w) / (2 * q)
    b0, b2 = alpha, -alpha
    a0, a1, a2 = 1 + alpha, -2 * math.cos(w), 1 - alpha

    def run(x: Buffer) -> Buffer:
        y: Buffer = []
        x1 = x2 = y1 = y2 = 0.0
        for v in x:
            out = (b0 * v + b2 * x2 - a1 * y1 - a2 * y2) / a0
            x2, x1, y2, y1 = x1, v, y1, out
            y.append(out)
        return y

    return run


def lowpass(cutoff: float) -> Callable[[Buffer], Buffer]:
    """A one-pole low-pass at [cutoff] Hz (gentle, 6 dB/oct)."""
    a = math.exp(-2 * math.pi * cutoff / SR)

    def run(x: Buffer) -> Buffer:
        y: Buffer = []
        prev = 0.0
        for v in x:
            prev = (1 - a) * v + a * prev
            y.append(prev)
        return y

    return run


def highpass(cutoff: float) -> Callable[[Buffer], Buffer]:
    """A one-pole high-pass at [cutoff] Hz."""
    smooth = lowpass(cutoff)
    return lambda x: [v - s for v, s in zip(x, smooth(x))]


def add_brass(buf: Buffer, start: float, freq: float, length: float, amp: float) -> None:
    """A soft brass-like note: harmonics at 1/k, a slow attack and a release over the last 40 % of [length]."""
    for k in range(1, 9):
        partial = silence(length)
        add_partial(partial, 0, freq * k, amp / k ** 1.3, decay=length * 3, attack=0.03 + 0.006 * k, vibrato=0.004)
        for i in range(len(partial)):
            t = i / SR
            release = min(1.0, max(0.0, (length - t) / (0.4 * length)))
            j = int(start * SR) + i
            if j < len(buf):
                buf[j] += partial[i] * release


def finish(buf: Buffer, peak_db: float, fade_ms: float = 8) -> Buffer:
    """Trims trailing silence, fades the tail, and scales the peak to [peak_db] dBFS (headroom keeps it gentle)."""
    end = len(buf)
    while end > 0 and abs(buf[end - 1]) < 1e-4:
        end -= 1
    out = buf[: max(end, 1)]
    fade = min(len(out), int(fade_ms / 1000 * SR))
    for i in range(fade):
        out[len(out) - 1 - i] *= i / fade
    peak = max(abs(v) for v in out) or 1.0
    gain = 10 ** (peak_db / 20) / peak
    return [v * gain for v in out]


# ---- the sounds -------------------------------------------------------------------------------------------------


def tap() -> Buffer:
    """A light wooden tick for a button press."""
    rng = random.Random(1)
    buf = silence(0.08)
    add_noise(buf, 0, 0.004, 1.0, rng, bandpass(2400, 4))
    add_partial(buf, 0, 1900, 0.25, 0.012, attack=0.0005)
    add_partial(buf, 0, 3150, 0.08, 0.006, attack=0.0005)
    return finish(buf, peak_db=-16)


def die_click(buf: Buffer, at: float, amp: float, rng: random.Random) -> None:
    """One ivory die striking wood: a resonant click and a small table thump."""
    f = rng.uniform(2600, 3900)
    add_noise(buf, at, 0.003, amp, rng, bandpass(f, 5))
    add_partial(buf, at, f * 0.72, amp * 0.22, 0.014, attack=0.0004)
    add_partial(buf, at, f * 1.63, amp * 0.08, 0.008, attack=0.0004)
    add_partial(buf, at, rng.uniform(190, 240), amp * 0.18, 0.03, attack=0.001)


def dice() -> Buffer:
    """Two dice tumbling across the table, settling as the dice art lands (75 % of the 1.15 s throw, ~0.86 s)."""
    rng = random.Random(7)
    buf = silence(1.05)
    t, gap, amp = 0.02, 0.095, 1.0
    while t < 0.80:
        die_click(buf, t, amp, rng)
        die_click(buf, t + rng.uniform(0.012, 0.03), amp * 0.7, rng)
        t += gap * rng.uniform(0.8, 1.2)
        gap *= 0.93
        amp *= 0.92
    die_click(buf, 0.84, 0.75, rng)
    die_click(buf, 0.865, 0.55, rng)
    return finish(lowpass(9000)(buf), peak_db=-7)


def harvest() -> Buffer:
    """A soft marimba pluck (G5); the app plays it once per earning seat, stepping up a pentatonic scale."""
    rng = random.Random(11)
    buf = silence(0.6)
    f = 784.0
    add_partial(buf, 0, f, 1.0, 0.16, attack=0.003)
    add_partial(buf, 0, f * 3.93, 0.22, 0.045, attack=0.002)
    add_partial(buf, 0, f * 9.2, 0.05, 0.015, attack=0.001)
    add_noise(buf, 0, 0.004, 0.15, rng, bandpass(1800, 2))
    return finish(buf, peak_db=-11)


def build() -> Buffer:
    """A wooden piece set down on the board: a low, short thunk."""
    rng = random.Random(3)
    buf = silence(0.32)
    add_partial(buf, 0, 150, 1.0, 0.055, attack=0.002)
    add_partial(buf, 0, 310, 0.45, 0.035, attack=0.0015)
    add_partial(buf, 0, 640, 0.18, 0.02, attack=0.001)
    add_noise(buf, 0, 0.008, 0.5, rng, lowpass(1600))
    return finish(buf, peak_db=-7)


def coin(buf: Buffer, at: float, scale: float, amp: float, rng: random.Random) -> None:
    """A small brass coin: inharmonic bright partials."""
    for ratio, a, d in ((1.0, 1.0, 0.16), (1.59, 0.55, 0.11), (2.31, 0.3, 0.07), (2.97, 0.15, 0.045)):
        add_partial(buf, at, 2960 * scale * ratio, amp * a, d, attack=0.0006)
    add_noise(buf, at, 0.002, amp * 0.4, rng, highpass(4000))


def trade() -> Buffer:
    """Two coins clinking as a trade goes through."""
    rng = random.Random(5)
    buf = silence(0.7)
    coin(buf, 0.0, 1.0, 1.0, rng)
    coin(buf, 0.105, 1.06, 0.75, rng)
    return finish(lowpass(7000)(buf), peak_db=-13)


def knight() -> Buffer:
    """A short, warm brass call (G4 to C5) for a knight."""
    buf = silence(0.85)
    add_brass(buf, 0.0, 392.0, 0.2, 0.8)
    add_brass(buf, 0.2, 523.25, 0.6, 1.0)
    return finish(lowpass(2600)(buf), peak_db=-14, fade_ms=60)


def robber() -> Buffer:
    """Two low log-drum strokes falling a major third (E3, C3), with a hush of rumble: the robber moves."""
    rng = random.Random(13)
    buf = silence(1.0)
    for at, f, amp, d in ((0.0, 164.8, 0.8, 0.16), (0.22, 130.8, 1.0, 0.24)):
        add_partial(buf, at, f, amp, d, attack=0.004)
        add_partial(buf, at, f * 2.0, amp * 0.3, d * 0.6, attack=0.003)
        add_partial(buf, at, f * 3.02, amp * 0.1, d * 0.3, attack=0.002)
        add_noise(buf, at, 0.05, amp * 0.25, rng, lowpass(280))
    return finish(buf, peak_db=-8, fade_ms=40)


def bell(buf: Buffer, at: float, f: float, amp: float, decay: float) -> None:
    """A soft mallet bell."""
    add_partial(buf, at, f, amp, decay, attack=0.004)
    add_partial(buf, at, f * 2.0, amp * 0.25, decay * 0.5, attack=0.003)
    add_partial(buf, at, f * 3.01, amp * 0.08, decay * 0.3, attack=0.002)
    add_partial(buf, at, f * 1.003, amp * 0.3, decay, attack=0.004)


def victory() -> Buffer:
    """A rising C major arpeggio and a held chord for a win."""
    buf = silence(2.2)
    notes = (523.25, 659.25, 783.99, 1046.5)
    for i, f in enumerate(notes):
        bell(buf, 0.12 * i, f, 0.7, 0.22)
    for f in notes:
        bell(buf, 0.6, f, 0.45, 0.45)
    return finish(buf, peak_db=-8, fade_ms=120)


def defeat() -> Buffer:
    """A gentle falling line (A4, F4, D4) for a loss: soft, never harsh."""
    buf = silence(1.8)
    for at, f, d in ((0.0, 440.0, 0.2), (0.26, 349.23, 0.22), (0.52, 293.66, 0.38)):
        add_partial(buf, at, f, 0.8, d, attack=0.012)
        add_partial(buf, at, f * 2, 0.15, d * 0.5, attack=0.01)
    return finish(lowpass(2400)(buf), peak_db=-11, fade_ms=120)


SOUNDS: dict[str, Callable[[], Buffer]] = {
    "tap": tap,
    "dice": dice,
    "harvest": harvest,
    "build": build,
    "trade": trade,
    "knight": knight,
    "robber": robber,
    "victory": victory,
    "defeat": defeat,
}


# ---- output -----------------------------------------------------------------------------------------------------


def write_wav(path: Path, buf: Buffer) -> None:
    """Writes [buf] as 16-bit mono PCM."""
    frames = b"".join(struct.pack("<h", max(-32767, min(32767, round(v * 32767)))) for v in buf)
    with wave.open(str(path), "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(SR)
        w.writeframes(frames)


def encode(wav: Path, ogg: Path) -> None:
    """Encodes [wav] to mono Ogg Opus; bitexact flags make the container (serial numbers, tags) reproducible."""
    subprocess.run(
        [
            "ffmpeg", "-v", "error", "-y", "-i", str(wav),
            "-c:a", "libopus", "-b:a", OPUS_BITRATE, "-application", "audio", "-ac", "1",
            "-map_metadata", "-1", "-fflags", "+bitexact", "-flags:a", "+bitexact",
            str(ogg),
        ],
        check=True,
    )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("out_dir", type=Path, help="where the sfx_*.ogg files go (android/app/src/main/res/raw)")
    parser.add_argument("--wav", type=Path, help="also keep the PCM masters here")
    args = parser.parse_args()
    if shutil.which("ffmpeg") is None:
        print("ffmpeg (with libopus) is required", file=sys.stderr)
        return 1
    args.out_dir.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        wav_dir = args.wav or Path(tmp)
        wav_dir.mkdir(parents=True, exist_ok=True)
        for name, make in SOUNDS.items():
            buf = make()
            wav = wav_dir / f"sfx_{name}.wav"
            ogg = args.out_dir / f"sfx_{name}.ogg"
            write_wav(wav, buf)
            encode(wav, ogg)
            data = ogg.read_bytes()
            sha = hashlib.sha256(data).hexdigest()
            print(f"sfx_{name}.ogg\t{len(buf) / SR:.2f} s\t{len(data)} B\t{sha}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
