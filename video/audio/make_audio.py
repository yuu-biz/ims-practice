"""Synthesises the background music and the sound cues of the video.

Everything here is generated, so the soundtrack has no third-party
rights. It reads the scene list and cue times that src/export.ts writes,
so the music follows the same timeline as the picture.

With --voice, the recorded lines listed in timeline.json are mixed in at
their times and the music ducks under them.

Usage: python audio/make_audio.py out/timeline.json out/audio.wav [--gain-db G] [--voice]
"""
import json
import sys
import wave

import numpy as np

SR = 48000
BPM = 72
BEAT = 60 / BPM
BAR = 4 * BEAT
RNG = np.random.default_rng(20261202)


def midi_hz(m):
    return 440.0 * 2 ** ((m - 69) / 12)


# D major, slow and open: Dmaj7, Bm7, Gmaj7, Asus4 -> A, two bars each.
CHORDS = [
    [50, 57, 61, 66],   # D3 A3 C#4 F#4
    [47, 54, 57, 62],   # B2 F#3 A3 D4
    [43, 50, 54, 59],   # G2 D3 F#3 B3
    [45, 52, 57, 62],   # A2 E3 A3 D4 (sus4)
]
ARP = [  # notes for the plucked line, an octave or two above the pad
    [74, 78, 81, 85, 81, 78],
    [71, 74, 78, 81, 78, 74],
    [67, 71, 74, 78, 74, 71],
    [69, 73, 76, 81, 76, 73],
]

# How far the music drops under a spoken line, and how fast it moves.
DUCK_DB = -9.0
DUCK_RAMP = 0.25


def env_adsr(n, a, r):
    e = np.ones(n)
    na, nr = int(a * SR), int(r * SR)
    if na:
        e[:na] = np.linspace(0, 1, na) ** 2
    if nr:
        e[-nr:] *= np.linspace(1, 0, nr) ** 1.5
    return e


def add(buf, start, sig):
    i = int(start * SR)
    if i >= buf.shape[1]:
        return
    j = min(buf.shape[1], i + sig.shape[1])
    buf[:, i:j] += sig[:, : j - i]


def pad(total):
    out = np.zeros((2, int(total * SR) + SR))
    seg = 2 * BAR
    k = 0
    t0 = 0.0
    while t0 < total + seg:
        notes = CHORDS[k % len(CHORDS)]
        dur = seg + 1.6
        n = int(dur * SR)
        t = np.arange(n) / SR
        sig = np.zeros((2, n))
        for m in notes:
            f = midi_hz(m)
            for side, cents in ((0, -4), (1, 4)):
                ff = f * 2 ** (cents / 1200)
                ph = RNG.uniform(0, 2 * np.pi)
                tone = np.sin(2 * np.pi * ff * t + ph) + 0.12 * np.sin(4 * np.pi * ff * t + ph)
                # a slow swell inside each chord keeps the pad from sounding static
                tone *= 0.85 + 0.15 * np.sin(2 * np.pi * t / (dur * 1.3) + ph)
                sig[side] += tone
        bass = midi_hz(notes[0] - 12)
        b = 0.9 * np.sin(2 * np.pi * bass * t)
        sig += b
        sig *= env_adsr(n, 1.6, 1.8) / (len(notes) * 2.2)
        add(out, t0, sig)
        t0 += seg
        k += 1
    return out[:, : int(total * SR)]


def pluck(f, dur=1.4, bright=0.25):
    n = int(dur * SR)
    t = np.arange(n) / SR
    s = np.sin(2 * np.pi * f * t) + bright * np.sin(4 * np.pi * f * t) * np.exp(-t * 9)
    s *= np.exp(-t * 3.2) * np.minimum(1, t * 400)
    return s


def plucks(total, scenes):
    out = np.zeros((2, int(total * SR) + 2 * SR))

    def density_at(time):
        for s in scenes:
            if s['start'] <= time < s['start'] + s['dur']:
                return s.get('music', 1)
        return 0

    step = BEAT / 2
    i = 0
    time = 0.0
    while time < total:
        dens = density_at(time)
        chord = int(time // (2 * BAR)) % len(ARP)
        on = (dens == 2 and i % 2 == 0) or (dens == 1 and i % 4 == 0)
        # the end of the video thins out
        if time > total - 6:
            on = on and i % 8 == 0
        if on:
            m = ARP[chord][(i // (2 if dens == 2 else 4)) % len(ARP[chord])]
            s = pluck(midi_hz(m)) * 0.11 * RNG.uniform(0.85, 1.0)
            pan = 0.5 + 0.25 * np.sin(i * 0.7)
            add(out, time, np.vstack([s * (1 - pan) * 2, s * pan * 2]) / 2)
        i += 1
        time = i * step
    return out[:, : int(total * SR)]


def sfx(kind):
    """Short cues, each tied to one kind of event in the picture."""
    if kind == 'arrive':  # a message reaches a node: a soft wooden tap
        n = int(0.35 * SR)
        t = np.arange(n) / SR
        s = np.sin(2 * np.pi * 660 * t) * np.exp(-t * 28) + 0.4 * np.sin(2 * np.pi * 1320 * t) * np.exp(-t * 40)
        return s * 0.55
    if kind == 'match':  # two values compared equal: a rising two-note chime
        a = pluck(midi_hz(88), 0.9, 0.1)
        b = pluck(midi_hz(93), 1.2, 0.1)
        s = np.zeros(int(1.4 * SR))
        s[: a.size] += a
        k = int(0.12 * SR)
        s[k : k + b.size] += b[: s.size - k]
        return s * 0.38
    if kind == 'done':  # a state is reached: a three-note major arpeggio
        s = np.zeros(int(2.0 * SR))
        for j, m in enumerate((81, 85, 88)):
            p = pluck(midi_hz(m), 1.6, 0.15)
            k = int(j * 0.11 * SR)
            s[k : k + p.size] += p[: s.size - k]
        return s * 0.32
    if kind == 'lift':  # something taken out and kept: a short upward glide
        n = int(0.45 * SR)
        t = np.arange(n) / SR
        f = 420 + 520 * (t / t[-1]) ** 1.5
        s = np.sin(2 * np.pi * np.cumsum(f) / SR) * np.sin(np.pi * t / t[-1]) ** 2
        return s * 0.22
    if kind == 'swell':  # a new stage begins: a soft airy swell
        n = int(1.6 * SR)
        t = np.arange(n) / SR
        noise = RNG.standard_normal(n)
        # three moving averages in a row: a low-pass steep enough that the
        # swell has no hiss above a few kHz
        for k in (60, 45, 30):
            noise = np.convolve(noise, np.ones(k) / k, mode='same')
        noise *= 2.2
        e = np.sin(np.pi * t / t[-1]) ** 2
        tone = 0.3 * np.sin(2 * np.pi * midi_hz(74) * t)
        return (noise * 6 + tone) * e * 0.16
    raise ValueError(kind)


def read_voice(path):
    """A recorded line as mono float at SR (16-bit PCM WAV, any rate)."""
    with wave.open(path, 'rb') as w:
        rate, ch, width = w.getframerate(), w.getnchannels(), w.getsampwidth()
        if width != 2:
            raise ValueError(f'{path}: 16-bit PCM expected')
        x = np.frombuffer(w.readframes(w.getnframes()), '<i2').astype(float) / 32768
    x = x.reshape(-1, ch).mean(axis=1)
    if rate != SR:
        t = np.arange(int(x.size * SR / rate)) / SR
        x = np.interp(t, np.arange(x.size) / rate, x)
    return x


def duck(n, spans):
    """Gain curve for the music: DUCK_DB inside each spoken span."""
    g = np.zeros(n)
    r = int(DUCK_RAMP * SR)
    for a, b in spans:
        i, j = max(0, int(a * SR) - r), min(n, int(b * SR) + r)
        g[i:j] = 1
    if r:
        # moving average by running sums: a direct convolution with a
        # quarter-second kernel takes minutes on a long track
        c = np.concatenate([[0.0], np.cumsum(np.pad(g, r, mode='edge'))])
        g = (c[2 * r + 1 :] - c[: -2 * r - 1]) / (2 * r + 1)
    return 10 ** (DUCK_DB * np.clip(g, 0, 1) / 20)


def write_wav(path, x):
    x = np.clip(x, -1, 1)
    pcm = (x.T * 32767).astype('<i2')
    with wave.open(path, 'wb') as w:
        w.setnchannels(2)
        w.setsampwidth(2)
        w.setframerate(SR)
        w.writeframes(pcm.tobytes())


def main():
    tl_path, out_path = sys.argv[1], sys.argv[2]
    gain_db = 0.0
    if '--gain-db' in sys.argv:
        gain_db = float(sys.argv[sys.argv.index('--gain-db') + 1])
    tl = json.load(open(tl_path, encoding='utf-8'))
    total = tl['total']
    music = pad(total) * 0.5 + plucks(total, tl['scenes'])
    # fade in at the start, out at the end
    n = music.shape[1]
    fade_in, fade_out = min(int(2.5 * SR), n), min(int(5 * SR), n)
    music[:, :fade_in] *= np.linspace(0, 1, fade_in)
    music[:, n - fade_out :] *= np.linspace(1, 0, fade_out) ** 1.5
    cues = np.zeros_like(music)
    for c in tl['sfx']:
        s = sfx(c['kind'])
        add(cues, c['at'], np.vstack([s, s]))
    voice = np.zeros_like(music)
    lines = tl.get('voice', []) if '--voice' in sys.argv else []
    for v in lines:
        s = read_voice(v['file'])
        add(voice, v['at'], np.vstack([s, s]) * 0.9)
    if lines:
        music *= duck(n, [(v['at'], v['at'] + v['secs']) for v in lines])
    mix = (music + cues + voice) * 10 ** (gain_db / 20)
    # a gentle soft clip instead of a hard limit
    mix = np.tanh(mix * 1.1) / 1.1
    write_wav(out_path, mix)
    print(json.dumps({'out': out_path, 'seconds': round(n / SR, 3), 'peak': float(np.abs(mix).max()), 'cues': len(tl['sfx']), 'lines': len(lines)}))


if __name__ == '__main__':
    main()
