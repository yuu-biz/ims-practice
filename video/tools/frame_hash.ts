// One hash per scene over frames drawn every --step seconds (default 0.5),
// captions and header included. Two runs that print the same hashes drew
// the same pixels, so a refactor of the drawing code can be checked
// without encoding a video. Takes the options of src/episode.ts.
import { createCanvas } from '@napi-rs/canvas';
import { createHash } from 'node:crypto';
import { window } from '../src/anim.ts';
import { Draw, H, W } from '../src/draw.ts';
import { fromArgs } from '../src/episode.ts';
import '../src/fonts.ts';
import { caption, header } from '../src/kit.ts';
import { themes } from '../src/theme.ts';

const { args, ep, scenes } = await fromArgs();
const step = Number(args.get('step') ?? 0.5);
if (!(step > 0)) throw new Error(`--step ${args.get('step')}: give a number of seconds above 0`);
const theme = themes[args.get('theme') ?? 'paper'];
const canvas = createCanvas(W, H);
const d = new Draw(canvas.getContext('2d'), theme, ep.topology);
const out: Record<string, string> = {};
for (const sc of scenes) {
  const h = createHash('sha256');
  for (let t = 0; t < sc.dur; t += step) {
    d.ctx.save();
    d.background();
    sc.draw({ d, t, b: sc.beats, dur: sc.dur });
    if (sc.header !== false) header(d, sc.chapter, ep.chapters, sc.title);
    for (const c of sc.caps) caption(d, c.text, window(t, c.at, c.end, 0.25));
    d.ctx.restore();
    h.update(canvas.data());
  }
  out[sc.id] = h.digest('hex').slice(0, 16);
}
console.log(JSON.stringify(out));
