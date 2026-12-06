// Where the tempo drags. Draws every scene without captions at a low
// frame rate, finds when the picture last moves inside each cue, and
// lists each cue with what it needs (the motion plus a moment to look,
// the speech, the caption reading) against how long it lasts. Takes the
// options of src/episode.ts, plus:
//   --fps 10        sampling rate for the motion
//   --look 1.0      seconds to look at the picture after it stops moving
//   --exit 0.8      motion in the last seconds of a cue is the way out to
//                   the next cue (fades keyed on the next beat), not motion
//                   this cue needs
//   --top 15        how many of the slowest cues to print
//   --suggest       also print, per cue, the min that the motion asks for
// Writes out/pace.csv with every cue.
import { createCanvas } from '@napi-rs/canvas';
import { mkdirSync, writeFileSync } from 'node:fs';
import { Draw, H, W } from '../src/draw.ts';
import { fromArgs } from '../src/episode.ts';
import '../src/fonts.ts';
import { themes } from '../src/theme.ts';

const { args, ep, scenes } = await fromArgs();
const fps = Number(args.get('fps') ?? 10);
const look = Number(args.get('look') ?? 1.0);
const exit = Number(args.get('exit') ?? 0.8);
const top = Number(args.get('top') ?? 15);
const canvas = createCanvas(W, H);
const d = new Draw(canvas.getContext('2d'), themes.paper, ep.topology);

// A cue whose picture still moves where the exit window begins is bound
// to the next cue (a fade keyed on the next beat, or motion that runs on):
// the tool cannot tell how much shorter it could be, so it reports it
// apart instead of as too short.
type Row = { scene: string; cue: number; start: number; len: number; by: string; motion: number; need: number; slack: number; bound: boolean; text: string };
const rows: Row[] = [];
for (const sc of scenes) {
  // times (from the scene start) at which the picture differs from the frame before
  const moved: number[] = [];
  let prev: Buffer | undefined;
  const n = Math.round(sc.dur * fps);
  for (let i = 0; i < n; i++) {
    const t = i / fps;
    d.ctx.save();
    d.background();
    sc.draw({ d, t, b: sc.beats, dur: sc.dur });
    d.ctx.restore();
    const px = Buffer.from(canvas.data());
    if (prev && !px.equals(prev)) moved.push(t);
    prev = px;
  }
  sc.cues.forEach((c, i) => {
    const inCue = moved.filter((t) => t >= c.at && t < c.at + c.len - exit);
    const motion = inCue.length ? inCue[inCue.length - 1] - c.at + 1 / fps : 0;
    const cap = sc.caps.find((x) => x.at === c.at);
    const bound = motion > 0 && motion >= c.len - exit - 1e-6;
    const need = Math.max(bound ? c.len : motion ? motion + look : 0, c.fromSpeech, c.fromReading);
    rows.push({ scene: sc.id, cue: i + 1, start: sc.start + c.at, len: c.len, by: c.by, motion, need, slack: c.len - need, bound, text: (cap?.text ?? '').replace(/\n/g, ' / ') });
  });
}

const f2 = (x: number) => x.toFixed(2);
const mmss = (s: number) => `${Math.floor(s / 60)}:${(s % 60).toFixed(1).padStart(4, '0')}`;
mkdirSync('out', { recursive: true });
writeFileSync('out/pace.csv', ['scene,cue,start,length,set_by,motion_end,bound_to_next,need,slack,caption',
  ...rows.map((r) => [r.scene, r.cue, f2(r.start), f2(r.len), r.by, f2(r.motion), r.bound, f2(r.need), f2(r.slack), `"${r.text.replace(/"/g, '""')}"`].join(','))].join('\n') + '\n', 'utf8');

const total = scenes.reduce((a, s) => a + s.dur, 0);
const slack = rows.reduce((a, r) => a + Math.max(0, r.slack), 0);
console.log(`slowest ${top} cues (slack = length - max(motion + ${look} s, speech, reading)):`);
for (const r of [...rows].sort((a, b) => b.slack - a.slack).slice(0, top)) {
  console.log(`  ${r.scene} cue ${r.cue} at ${mmss(r.start)}  length ${f2(r.len)}  need ${f2(r.need)}  slack ${f2(r.slack)}  ${r.text.slice(0, 40)}`);
}
if (args.has('suggest')) {
  console.log('min that the motion asks for (motion end + look, rounded up to 0.1 s):');
  for (const r of rows) if (r.motion && !r.bound) console.log(`  ${r.scene} cue ${r.cue}: min ${(Math.ceil((r.motion + look) * 10) / 10).toFixed(1)}`);
}
console.log(JSON.stringify({ cues: rows.length, seconds: +total.toFixed(1), slack: +slack.toFixed(1), tight: rows.filter((r) => r.slack < -0.05).length, boundToNext: rows.filter((r) => r.bound).length }));
