"""Synthesizes the promo soundtrack from the cue sheet (sfx.json) written by render.mjs.

usage: python audio.py <sfx.json> <out.wav>
Beat: 120 BPM, grid anchored on the dashboard drop (first 'impact' after the intro).
"""
import json
import sys
import wave

import numpy as np

SR = 48000
rng = np.random.default_rng(7)
cues_doc = json.load(open(sys.argv[1]))
DUR = cues_doc["duration"] + 0.5
CUES = cues_doc["cues"]
N = int(DUR * SR)
music = np.zeros(N)
sfx = np.zeros(N)
wet = np.zeros(N)  # sent to reverb


def env_exp(n, tau):
    return np.exp(-np.arange(n) / (tau * SR))


def put(buf, t, sig, gain=1.0):
    i = int(t * SR)
    if i >= len(buf):
        return
    j = min(len(buf), i + len(sig))
    buf[max(i, 0):j] += gain * sig[max(0, -i):j - i]


def lowpass(x, cutoff):
    """One-pole lowpass; cutoff may be an array (Hz per sample)."""
    a = 1 - np.exp(-2 * np.pi * np.broadcast_to(cutoff, x.shape) / SR)
    y = np.empty_like(x)
    acc = 0.0
    for k in range(len(x)):
        acc += a[k] * (x[k] - acc)
        y[k] = acc
    return y


def saw(freq, n, harmonics=10):
    t = np.arange(n) / SR
    return sum(np.sin(2 * np.pi * freq * h * t) / h for h in range(1, harmonics + 1))


# ---------- sound design ----------
def kick():
    n = int(.45 * SR); t = np.arange(n) / SR
    f = 45 + 110 * np.exp(-t / .03)
    return np.sin(2 * np.pi * np.cumsum(f) / SR) * env_exp(n, .16) + .3 * rng.standard_normal(n) * env_exp(n, .004)


def impact(big=False):
    n = int(2.2 * SR); t = np.arange(n) / SR
    f = 32 + 70 * np.exp(-t / .12)
    sub = np.sin(2 * np.pi * np.cumsum(f) / SR) * env_exp(n, .7 if big else .5)
    crack = lowpass(rng.standard_normal(n), 2500) * env_exp(n, .09) * 1.6
    return sub * 1.1 + crack


def whoosh(soft=False):
    n = int(.75 * SR); t = np.arange(n) / SR
    shape = np.exp(-((t - .42) / .16) ** 2)
    cut = 300 + 5000 * shape
    return lowpass(rng.standard_normal(n), cut) * shape * (.55 if soft else 1.0) * 1.3


def riser(length):
    n = int(length * SR); t = np.arange(n) / SR; x = t / length
    noise = lowpass(rng.standard_normal(n), 400 + 7000 * x ** 2) * x ** 2
    tone = np.sin(2 * np.pi * np.cumsum(180 + 900 * x ** 2) / SR) * x ** 3 * .25
    return (noise + tone) * .9


PENTA = [880, 987.8, 1108.7, 1318.5, 1480, 1760]


def tick(n_idx):
    n = int(.09 * SR); t = np.arange(n) / SR
    f = PENTA[n_idx % len(PENTA)] * 2
    return (np.sin(2 * np.pi * f * t) + .3 * np.sin(4 * np.pi * f * t)) * env_exp(n, .018) * .22


def pop(n_idx):
    n = int(.18 * SR); t = np.arange(n) / SR
    f = PENTA[n_idx % len(PENTA)] * (1 + .6 * np.exp(-t / .02))
    return np.sin(2 * np.pi * np.cumsum(f) / SR) * env_exp(n, .05) * .35


def click():
    n = int(.05 * SR); t = np.arange(n) / SR
    return (rng.standard_normal(n) * env_exp(n, .002) + np.sin(2 * np.pi * 3200 * t) * env_exp(n, .008)) * .5


def key():
    n = int(.04 * SR)
    return lowpass(rng.standard_normal(n), 3500) * env_exp(n, .006) * .35


def shimmer(soft=False):
    out = np.zeros(int(1.4 * SR))
    for i, f in enumerate([1760, 2093, 2637, 3520, 4186]):
        n = len(out) - int(i * .055 * SR); t = np.arange(n) / SR
        out[int(i * .055 * SR):] += np.sin(2 * np.pi * f * t) * env_exp(n, .35) * .12
    return out * (.5 if soft else 1)


def thud():
    n = int(.4 * SR); t = np.arange(n) / SR
    return np.sin(2 * np.pi * np.cumsum(60 + 80 * np.exp(-t / .02)) / SR) * env_exp(n, .09) * .7


for c in CUES:
    ty, t = c["type"], c["t"]
    if ty == "impact":
        put(sfx, t, impact(c.get("big")), .9); put(wet, t, impact(c.get("big")), .25)
    elif ty == "whoosh":
        w = whoosh(c.get("soft")); put(sfx, t - .42, w, .5); put(wet, t - .42, w, .25)
    elif ty == "riser":
        put(sfx, t, riser(c["end"] - t), .45); put(wet, t, riser(c["end"] - t), .2)
    elif ty == "tick":
        put(sfx, t, tick(c.get("n", 0))); put(wet, t, tick(c.get("n", 0)), .5)
    elif ty == "pop":
        put(sfx, t, pop(c.get("n", 0))); put(wet, t, pop(c.get("n", 0)), .5)
    elif ty == "click":
        put(sfx, t, click())
    elif ty == "key":
        put(sfx, t, key())
    elif ty == "shimmer":
        s = shimmer(c.get("soft")); put(sfx, t, s, .6); put(wet, t, s, .8)
    elif ty == "thud":
        put(sfx, t, thud())

# ---------- music: 120 BPM, Am - F - C - G ----------
impacts = sorted(c["t"] for c in CUES if c["type"] == "impact")
DROP, END = impacts[1], impacts[-1]          # dashboard landing, end card
BEAT = .5
build_stop = END - 1.5                        # kicks drop out under the final riser
beats = np.arange(DROP, build_stop, BEAT)
duck = np.ones(N)
for b in beats:
    put(music, b, kick(), .95)
    i = int(b * SR); n = min(int(.4 * SR), N - i)
    duck[i:i + n] = np.minimum(duck[i:i + n], 1 - .7 * env_exp(n, .11))
for k, b in enumerate(beats):
    if b > DROP + 3.4:                        # hats + claps join a little after the drop
        hat = np.diff(rng.standard_normal(int(.05 * SR) + 1)) * env_exp(int(.05 * SR), .012)
        put(music, b + BEAT / 2, hat, .12)
        if k % 2 == 1:
            n = int(.22 * SR); clap = lowpass(rng.standard_normal(n), 2200) * env_exp(n, .05)
            put(music, b, clap, .35); put(wet, b, clap, .3)

ROOTS = [55.0, 43.65, 65.41, 49.0]  # A1 F1 C2 G1
CHORDS = [[220, 261.6, 329.6], [174.6, 220, 261.6], [196, 261.6, 329.6], [196, 246.9, 293.7]]
bar = 4 * BEAT
pad = np.zeros(N)
bass = np.zeros(N)
nbars = int(np.ceil((build_stop - DROP) / bar))
for i in range(nbars):
    t0 = DROP + i * bar; n = int(min(bar, build_stop - t0) * SR)
    fade = np.minimum(1, np.minimum(np.arange(n), n - np.arange(n)) / (.01 * SR))
    put(bass, t0, lowpass(saw(ROOTS[i % 4], n, 6), 380) * fade, .55)
    put(pad, t0, sum(saw(f * d, n, 8) for f in CHORDS[i % 4] for d in (1, 1.004)) * fade, .05)
# intro pad swell and final chord
n = int(DROP * SR); sw = (np.arange(n) / n) ** 1.5
put(pad, 0, sum(saw(f * d, n, 8) for f in CHORDS[0] for d in (1, 1.004)) * sw, .05)
n = int((DUR - END) * SR)
put(pad, END, sum(saw(f * d, n, 8) for f in CHORDS[0] + [440, 493.9] for d in (1, 1.004)) * env_exp(n, 1.6), .07)
put(bass, END, saw(55, n, 6) * env_exp(n, 1.2), .5)
pad = lowpass(pad, 1800)
music += (bass + pad) * duck
wet += pad * .6

# ---------- reverb (FFT convolution with decaying stereo noise) ----------
def reverb(x, seed):
    r = np.random.default_rng(seed); n = int(1.8 * SR)
    ir = r.standard_normal(n) * env_exp(n, .45); ir[:int(.02 * SR)] = 0
    size = 1 << int(np.ceil(np.log2(len(x) + n)))
    return np.fft.irfft(np.fft.rfft(x, size) * np.fft.rfft(ir, size), size)[:len(x)] / np.sqrt(np.sum(ir ** 2)) * .35


dry = music + sfx
L = dry + reverb(wet, 1)
R = dry + reverb(wet, 2)
mix = np.stack([L, R], 1)
mix = np.tanh(mix / np.max(np.abs(mix)) * 1.6)        # glue + soft clip
fade = int(.6 * SR); mix[-fade:] *= np.linspace(1, 0, fade)[:, None]
mix = mix / np.max(np.abs(mix)) * .89                  # ~ -1 dBFS
with wave.open(sys.argv[2], "wb") as w:
    w.setnchannels(2); w.setsampwidth(2); w.setframerate(SR)
    w.writeframes((mix * 32767).astype("<i2").tobytes())
print("wrote", sys.argv[2], f"{DUR:.1f}s")
