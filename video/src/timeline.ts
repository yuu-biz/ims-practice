// How an episode's script becomes times. A scene is a list of cues; a
// cue is one caption, the line spoken with it, and what the picture does
// meanwhile. Authors write lengths and offsets, never absolute times, so
// changing one cue moves everything after it, and the speech (a recorded
// clip when there is one, an estimate from the text otherwise) sets how
// long each cue lasts.
import { createHash } from 'node:crypto';
import { closeSync, existsSync, openSync, readSync } from 'node:fs';
import { join } from 'node:path';
import type { Beats, SceneDraw } from './kit.ts';
import type { Topology } from './map.ts';

export type SfxKind = 'arrive' | 'match' | 'done' | 'lift' | 'swell';

export type Cue = {
  text?: string;                  // the caption; a cue without one shows no caption
  say?: string;                   // the spoken line when it differs from the caption; '' keeps the cue silent
  hold?: number;                  // a fixed length in seconds; nothing else changes it
  min?: number;                   // the picture needs at least this long
  pause?: number;                 // silence after the speech, in place of pace.pause
  gap?: number;                   // the caption leaves this long before the next cue, in place of pace.gap
  beats?: Record<string, number>; // seconds from the cue start; negative is allowed. Each name once per scene
  sfx?: [SfxKind, number][];      // [kind, seconds from the cue start]
};

export type SceneSrc = {
  id: string;
  chapter: number;
  title: string;
  header?: boolean;
  probe?: boolean;   // left out unless asked for by id
  music?: 0 | 1 | 2; // how busy the music is: pad only, sparse plucks, plucks on every beat
  lead?: number;     // seconds before the first cue, in place of pace.lead
  draw: SceneDraw;
  cues: Cue[];
};

export type Pace = {
  speakCps: number;  // characters per second, for a line with no recorded clip
  pause: number;     // silence after each line
  gap: number;       // the caption leaves this long before the next cue
  lead: number;      // before the first cue of a scene
  voiceLead: number; // the line starts this long after its cue
  maxCps: number;    // no caption stays shorter than its characters at this rate
};

export type Episode = {
  title: string;
  chapters: string[];
  topology: Topology; // the stage every scene draws on
  pace: Pace;
  readings?: Record<string, string>; // spellings for a speech synthesiser, e.g. 'S-CSCF' -> 'エス シーエスシーエフ'
  scenes: SceneSrc[];
};

export type Cap = { at: number; end: number; text: string };
export type Sfx = { at: number; kind: SfxKind };
export type Line = { cue: number; at: number; say: string; speak: string; file: string; secs: number; recorded: boolean };
// fromSpeech and fromReading are the lengths the line and the caption ask
// for, with this cue's pause and gap
export type CueTime = { at: number; len: number; by: 'hold' | 'min' | 'speech' | 'reading' | 'empty'; speech: number; min: number; fromSpeech: number; fromReading: number };

export type Placed = Omit<SceneSrc, 'cues' | 'lead'> & {
  music: 0 | 1 | 2;
  start: number;
  dur: number;
  beats: Beats;
  caps: Cap[];
  sfx: Sfx[];
  lines: Line[];
  cues: CueTime[];
};

export type Options = { ids?: string[]; pace?: Partial<Pace>; voiceDir?: string };

// Rounding to microseconds keeps sums of decimal lengths equal to the
// decimals an author would write (0.8 + 5.2 is 6, not 6.000000000000001).
const r6 = (x: number) => Math.round(x * 1e6) / 1e6;
export const chars = (s: string) => [...s.replace(/\s/g, '')].length;
export const spoken = (c: Cue) => c.say ?? (c.text ?? '').replace(/\n/g, '');

// A reading for one place, written in the caption or the line as ruby:
// 網《もう》 (the run of kanji before 《 is the base) or ｜S-CSCF《エス シーエスシーエフ》
// (｜ marks where the base starts). The screen and the narration script
// show the base; the speech synthesiser reads the reading. The episode's
// readings dictionary applies to the rest of the text.
const RUBY = /｜([^｜《》]+)《([^《》]+)》|([\p{Script=Han}々〆ヶ]+)《([^《》]+)》/gu;
export const display = (s: string) => s.replace(RUBY, (_m, b1, _r1, b2) => b1 ?? b2);
// The text a speech synthesiser reads. A clip is named after this text,
// so correcting a reading makes the clips of the lines it touches stale.
export function speakText(ep: Pick<Episode, 'readings'>, say: string) {
  const dict = (t: string) => Object.entries(ep.readings ?? {}).reduce((x, [k, v]) => x.split(k).join(v), t);
  let out = '', last = 0;
  for (const m of say.matchAll(RUBY)) {
    out += dict(say.slice(last, m.index)) + (m[2] ?? m[4]);
    last = m.index + m[0].length;
  }
  return out + dict(say.slice(last));
}
export const clipName = (sceneId: string, speak: string) => `${sceneId}-${createHash('sha1').update(speak).digest('hex').slice(0, 8)}.wav`;

// The frames [first, end) of a scene in the whole video. Frames sit on the
// clock of the whole video, as the sound and the captions do; rounding
// each scene to whole frames instead adds up to frames of drift by the end.
export const frameRange = (sc: { start: number; dur: number }, fps: number) => [Math.round(sc.start * fps), Math.round((sc.start + sc.dur) * fps)] as const;

export function resolve(ep: Episode, o: Options = {}): Placed[] {
  const pace = { ...ep.pace, ...o.pace };
  const unknown = (o.ids ?? []).filter((id) => !ep.scenes.some((sc) => sc.id === id));
  if (unknown.length) throw new Error(`no scene ${unknown.join(', ')}; known: ${ep.scenes.map((sc) => sc.id).join(', ')}`);
  const out: Placed[] = [];
  let start = 0;
  for (const sc of ep.scenes) {
    if (o.ids ? !o.ids.includes(sc.id) : sc.probe) continue;
    const { cues: src, lead: _lead, ...rest } = sc;
    const p: Placed = { ...rest, music: sc.music ?? 1, start, dur: 0, beats: {}, caps: [], sfx: [], lines: [], cues: [] };
    let at = sc.lead ?? pace.lead;
    src.forEach((c, i) => {
      const where = `${sc.id} cue ${i + 1}`;
      const raw = spoken(c);
      const say = display(raw);
      const speak = speakText(ep, raw);
      const text = c.text && display(c.text);
      const file = say && o.voiceDir ? join(o.voiceDir, clipName(sc.id, speak)) : '';
      const clip = file && existsSync(file) ? wavSeconds(file) : undefined;
      const speech = say ? clip ?? chars(say) / pace.speakCps : 0;
      const gap = c.gap ?? pace.gap;
      const fromSpeech = say ? pace.voiceLead + speech + (c.pause ?? pace.pause) : 0;
      const fromReading = text ? chars(text) / pace.maxCps + gap : 0;
      const min = c.min ?? 0;
      const len = c.hold ?? Math.max(min, fromSpeech, fromReading);
      const by = c.hold !== undefined ? 'hold' : len === 0 ? 'empty' : len === min ? 'min' : len === fromSpeech ? 'speech' : 'reading';
      p.cues.push({ at: r6(at), len: r6(len), by, speech: r6(speech), min, fromSpeech: r6(fromSpeech), fromReading: r6(fromReading) });
      for (const [name, off] of Object.entries(c.beats ?? {})) {
        if (name in p.beats) throw new Error(`${where}: beat "${name}" is already defined in this scene`);
        p.beats[name] = r6(at + off);
      }
      for (const [kind, off] of c.sfx ?? []) {
        if (at + off < 0) throw new Error(`${where}: sound "${kind}" at ${off} s starts before the scene does`);
        p.sfx.push({ at: r6(at + off), kind });
      }
      if (text && len <= gap) throw new Error(`${where}: the cue lasts ${len} s, no longer than its gap ${gap} s, so the caption never shows`);
      if (text) p.caps.push({ at: r6(at), end: r6(at + len - gap), text });
      if (say) p.lines.push({ cue: i, at: r6(at + pace.voiceLead), say, speak, file, secs: r6(speech), recorded: clip !== undefined });
      at += len;
    });
    p.dur = r6(at);
    out.push(p);
    start += p.dur;
  }
  return out;
}

// Length of a PCM WAV file from its header: the data chunk size over the
// byte rate in the fmt chunk.
function wavSeconds(file: string): number {
  const fd = openSync(file, 'r');
  try {
    const head = Buffer.alloc(16);
    const at = (pos: number, len: number) => readSync(fd, head, 0, len, pos) === len;
    if (!at(0, 12) || head.toString('ascii', 0, 4) !== 'RIFF' || head.toString('ascii', 8, 12) !== 'WAVE') throw new Error(`${file}: not a WAV file`);
    let byteRate = 0;
    for (let i = 12; at(i, 8);) {
      const id = head.toString('ascii', 0, 4);
      const size = head.readUInt32LE(4);
      if (id === 'fmt ' && at(i + 8, 16)) byteRate = head.readUInt32LE(8);
      if (id === 'data') {
        if (!byteRate) throw new Error(`${file}: data chunk before the fmt chunk`);
        return size / byteRate;
      }
      i += 8 + size + (size % 2);
    }
    throw new Error(`${file}: no data chunk`);
  } finally {
    closeSync(fd);
  }
}
