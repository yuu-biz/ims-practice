// Draws every frame and pipes it to ffmpeg, or writes chosen frames as
// PNG. Usage (and the options of src/episode.ts):
//   node src/render.ts [--theme paper|night] [--out out/x.mp4] [--fps 30]
//   node src/render.ts --stills S10@20,S10@45.5 [--stills-dir out/stills]
//   node src/render.ts --sheets out/sheets
//   node src/render.ts --strip S10@19.5 [--every 0.3] [--count 12]
import { createCanvas } from '@napi-rs/canvas';
import { spawn } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { window } from './anim.ts';
import { Draw, H, W } from './draw.ts';
import { caption, header } from './kit.ts';
import { fromArgs } from './episode.ts';
import './fonts.ts';
import { frameRange, type Placed } from './timeline.ts';
import { themes } from './theme.ts';


const { args, ep, scenes } = await fromArgs();
const theme = themes[args.get('theme') ?? 'paper'];
const fps = Number(args.get('fps') ?? 30);

const canvas = createCanvas(W, H);
const d = new Draw(canvas.getContext('2d'), theme, ep.topology);

export function frame(sc: Placed, t: number) {
  d.ctx.save();
  d.background();
  sc.draw({ d, t, b: sc.beats, dur: sc.dur });
  if (sc.header !== false) header(d, sc.chapter, ep.chapters, sc.title);
  for (const c of sc.caps) caption(d, c.text, window(t, c.at, c.end, 0.25));
  d.ctx.restore();
}

// --sheets: one proof sheet per scene, a frame at the middle of every
// caption (or every 3 s for a scene without captions), for reviewing
// the layout of a whole scene at once.
const sheets = args.get('sheets');
const stills = args.get('stills');
if (sheets) {
  const dir = sheets;
  mkdirSync(dir, { recursive: true });
  const cw = 640, ch = 360, cols = 3;
  for (const sc of scenes) {
    const times = sc.caps.length ? sc.caps.map((c) => (c.at + c.end) / 2) : Array.from({ length: Math.ceil(sc.dur / 3) }, (_, i) => i * 3 + 1.5);
    const rows = Math.ceil(times.length / cols);
    const sheet = createCanvas(cw * cols, ch * rows);
    const sctx = sheet.getContext('2d');
    sctx.fillStyle = '#000';
    sctx.fillRect(0, 0, sheet.width, sheet.height);
    for (const [i, at] of times.entries()) {
      frame(sc, at);
      sctx.drawImage(canvas, (i % cols) * cw, Math.floor(i / cols) * ch, cw - 4, ch - 4);
    }
    const file = join(dir, `${theme.name}-${sc.id}.png`);
    writeFileSync(file, await sheet.encode('png'));
    console.log(file);
  }
} else if (args.get('strip')) {
  // --strip S10@19.5 [--every 0.3] [--count 12]: frames from that time on,
  // four to a row, for checking the order of a motion (an arrow arrives
  // before its result shows) and overlaps in the middle of a hop
  const [id, at] = args.get('strip')!.split('@');
  const sc = scenes.find((s) => s.id === id);
  if (!sc) throw new Error(`no scene ${id}`);
  const every = Number(args.get('every') ?? 0.3), count = Number(args.get('count') ?? 12);
  const cw = 480, ch = 270, cols = 4;
  const strip = createCanvas(cw * cols, ch * Math.ceil(count / cols));
  const sctx = strip.getContext('2d');
  sctx.fillStyle = '#000';
  sctx.fillRect(0, 0, strip.width, strip.height);
  sctx.font = 'bold 22px "IMS UD"';
  for (let i = 0; i < count; i++) {
    const t = Number(at) + i * every;
    frame(sc, t);
    const x = (i % cols) * cw, y = Math.floor(i / cols) * ch;
    sctx.drawImage(canvas, x, y, cw - 3, ch - 3);
    sctx.fillStyle = '#000';
    sctx.fillRect(x, y, 86, 28);
    sctx.fillStyle = '#fff';
    sctx.fillText(t.toFixed(1), x + 6, y + 21);
  }
  const dir = args.get('stills-dir') ?? 'out/strips';
  mkdirSync(dir, { recursive: true });
  const file = join(dir, `${theme.name}-${id}-${Number(at).toFixed(2)}.png`);
  writeFileSync(file, await strip.encode('png'));
  console.log(file);
} else if (stills) {
  const dir = args.get('stills-dir') ?? 'out/stills';
  mkdirSync(dir, { recursive: true });
  for (const spec of stills.split(',')) {
    const [id, at] = spec.split('@');
    const sc = scenes.find((s) => s.id === id);
    if (!sc) throw new Error(`no scene ${id}`);
    frame(sc, Number(at));
    const file = join(dir, `${theme.name}-${id}-${Number(at).toFixed(2)}.png`);
    writeFileSync(file, await canvas.encode('png'));
    console.log(file);
  }
} else {
  const out = args.get('out') ?? 'out/video.mp4';
  mkdirSync(dirname(out), { recursive: true });
  const ff = spawn('ffmpeg', ['-v', 'error', '-y', '-f', 'rawvideo', '-pix_fmt', 'rgba', '-s', `${W}x${H}`, '-r', String(fps), '-i', '-',
    '-c:v', 'libx264', '-preset', 'medium', '-crf', '16', '-pix_fmt', 'yuv420p', '-movflags', '+faststart', out], { stdio: ['pipe', 'inherit', 'inherit'] });
  const t0 = performance.now();
  let frames = 0;
  for (const sc of scenes) {
    const [first, end] = frameRange(sc, fps);
    for (let k = first; k < end; k++) {
      frame(sc, k / fps - sc.start);
      if (!ff.stdin.write(canvas.data())) await new Promise((r) => ff.stdin.once('drain', r));
      frames++;
    }
  }
  ff.stdin.end();
  const code = await new Promise<number>((r) => ff.on('close', r));
  const secs = (performance.now() - t0) / 1000;
  console.log(JSON.stringify({ out, frames, seconds: +(frames / fps).toFixed(2), renderSeconds: +secs.toFixed(1), ffmpegExit: code, theme: theme.name }));
  if (code !== 0) process.exit(1);
}
