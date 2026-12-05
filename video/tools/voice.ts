// Speaks the lines of an episode with a speech engine, into the clip
// files the timeline looks for. Usage (and the options of src/episode.ts):
//   node tools/voice.ts --engine voicevox [--opt speaker=2,speedScale=1.1] [--all]
// An engine is a command named in tools/voices.local.json (not in Git;
// see tools/voices.example.json), with options and environment variables
// for it. The command gets the path of a jobs
// file, {"options": {...}, "lines": [{"text", "file"}]}, and writes one
// WAV file (any rate, any sample format) for each line. This tool then
// gives every engine the same treatment, so engines can be compared on
// the same terms: silence trimmed at both ends, loudness set to the same
// level, and the result written as mono 48 kHz 16-bit PCM.
// Without --all, only lines with no clip yet are spoken. A folder holds
// the clips of one engine with one set of options; engine.json in it
// records which, and how long the engine took. Clips of another voice,
// or of a voice not recorded there, are replaced only all together.
import { spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { basename, dirname, join, resolve } from 'node:path';
import { fromArgs } from '../src/episode.ts';

const { args, scenes, voiceDir } = await fromArgs();
const engine = args.get('engine');
if (!engine || engine === 'true') throw new Error('--engine <name> is required; the engines are in tools/voices.local.json');
if (!voiceDir) throw new Error('--voice-dir none has no folder to write the clips to');

const config = 'tools/voices.local.json';
if (!existsSync(config)) throw new Error(`${config} is missing; copy tools/voices.example.json and set the paths`);
const engines: Record<string, { command: string[]; options?: Record<string, string>; env?: Record<string, string> }> = JSON.parse(readFileSync(config, 'utf8'));
const found = engine === 'asr' ? undefined : engines[engine];
if (!found) throw new Error(`no engine ${engine} in ${config}; known: ${Object.keys(engines).filter((k) => k !== 'asr').join(', ')}`);
const def = found;

const options: Record<string, string> = { ...def.options };
for (const kv of args.get('opt')?.split(',') ?? []) {
  const at = kv.indexOf('=');
  if (at < 1) throw new Error(`--opt: ${kv} is not key=value`);
  options[kv.slice(0, at)] = kv.slice(at + 1);
}

const all = args.get('all') === 'true';
const record = join(voiceDir, 'engine.json');
const same = (a: object, b: object) => JSON.stringify(a) === JSON.stringify(b);
const was = existsSync(record) ? JSON.parse(readFileSync(record, 'utf8')) : null;
const sameVoice = was !== null && was.engine === engine && same(was.options, options);
const clips = existsSync(voiceDir) ? readdirSync(voiceDir).filter((f) => f.endsWith('.wav')) : [];
// Another voice replaces a folder's clips only all at once, so that a
// video never mixes two voices.
if (clips.length && !sameVoice) {
  if (!all || args.has('scenes')) {
    const whose = was ? `${was.engine} ${JSON.stringify(was.options)}` : 'a voice it does not record (no engine.json)';
    throw new Error(`${voiceDir} holds clips of ${whose}; to replace them all, run with --all and without --scenes, or use another --voice-dir`);
  }
  for (const f of clips) rmSync(join(voiceDir, f));
  rmSync(join(voiceDir, 'reference'), { recursive: true, force: true });
}

// The same trim and level for every engine. -50 dB keeps soft consonants
// at the edges; loudnorm then sets the integrated loudness.
// The option clean adds steps for every engine alike: declick removes
// short clicks (ffmpeg's adeclick), and tail cuts what follows the last
// voiced sound, such as a breath or a stray consonant. Steps join with +.
const clean = (options.clean ?? '').split('+').filter(Boolean);
for (const c of clean) if (!['declick', 'tail'].includes(c)) throw new Error(`--opt clean: no step ${c}; known: declick, tail`);
const filter = [
  ...(clean.includes('declick') ? ['adeclick'] : []),
  'silenceremove=start_periods=1:start_threshold=-50dB',
  'areverse',
  'silenceremove=start_periods=1:start_threshold=-50dB',
  'areverse',
  'loudnorm=I=-20:TP=-2:LRA=11',
].join(',');

// Has the engine speak each text into its clip, and returns the seconds
// the engine took.
function speak(texts: { text: string; clip: string }[], opts: Record<string, string>) {
  if (!texts.length) return 0;
  const raw = join(voiceDir, '.raw');
  mkdirSync(raw, { recursive: true });
  const jobs = texts.map((t, i) => ({ ...t, file: resolve(raw, `${i}.wav`) }));
  const jobsFile = resolve(raw, 'jobs.json');
  writeFileSync(jobsFile, JSON.stringify({ options: opts, lines: jobs.map(({ text, file }) => ({ text, file })) }, null, 2), 'utf8');
  const t0 = performance.now();
  const [cmd, ...rest] = def.command;
  const run = spawnSync(cmd, [...rest, jobsFile], { stdio: 'inherit', env: { ...process.env, ...def.env } });
  if (run.status !== 0) throw new Error(`${engine} exited with ${run.status ?? run.error}`);
  const secs = (performance.now() - t0) / 1000;
  for (const j of jobs) {
    if (!existsSync(j.file)) throw new Error(`${engine} wrote no file for "${j.text}"`);
    const ff = spawnSync('ffmpeg', ['-v', 'error', '-y', '-i', j.file, '-af', filter, '-ar', '48000', '-ac', '1', '-c:a', 'pcm_s16le', j.clip], { stdio: 'inherit' });
    if (ff.status !== 0) throw new Error(`ffmpeg could not convert ${j.file}`);
    if (clean.includes('tail')) cutAfterVoice(j.clip);
  }
  rmSync(raw, { recursive: true, force: true });
  return secs;
}

// With the option reference (a text), the engine first speaks that text
// once, with the other options, into reference/reference.wav, and then
// follows that voice in every line (the option ref). A voice made from a
// description then stays the same from line to line.
const seen = new Set<string>();
const lines = scenes.flatMap((s) => s.lines).filter((l) => !seen.has(l.file) && seen.add(l.file));
const { reference, ...engineOptions } = options;
let engineSeconds = 0;
if (reference && !engineOptions.ref) {
  const refWav = resolve(voiceDir, 'reference', 'reference.wav');
  if (!existsSync(refWav)) {
    if (lines.some((l) => existsSync(l.file)) && !all) throw new Error(`${refWav} is missing but clips made with it are not; run with --all to make them again`);
    mkdirSync(dirname(refWav), { recursive: true });
    engineSeconds += speak([{ text: reference, clip: refWav }], engineOptions);
  }
  engineOptions.ref = refWav;
}

// The option text tidies what the engine reads, for engines that stumble
// on marks a person reads past: brackets reads （ ） as a pause, and
// joinkana drops the spaces inside a run of katakana (ピー シーエスシーエフ),
// which some engines read as long pauses. Steps join with +.
const steps = (options.text ?? '').split('+').filter(Boolean);
const known = ['brackets', 'joinkana'];
for (const s of steps) if (!known.includes(s)) throw new Error(`--opt text: no step ${s}; known: ${known.join(', ')}`);
const tidy = (t: string) => {
  let x = t;
  if (steps.includes('brackets')) x = x.replace(/[（(]/g, '、').replace(/[）)]/g, '、').replace(/、+/g, '、').replace(/、([。！？])/g, '$1').replace(/^、/, '');
  if (steps.includes('joinkana')) x = x.replace(/(?<=[\p{Script=Katakana}ー]) (?=[\p{Script=Katakana}ー])/gu, '');
  return x;
};
const todo = lines.filter((l) => all || !existsSync(l.file)).map((l) => ({ text: tidy(l.speak), clip: l.file, say: l.say }));

// With the option takes (a number), the engine speaks every line that
// many times, with the seeds seed, seed + 1, ..., and a speech recognizer
// picks the take whose words come closest to the line, with the fewest
// pauses the text gives no reason for, among those of a usual length for
// the voice. It cannot hear clicks or intonation; those are for a
// person. The recognizer is the entry asr of tools/voices.local.json;
// takes.json in the folder lists each take's distance and the one chosen.
const takes = Number(options.takes ?? 1);
if (!Number.isInteger(takes) || takes < 1) throw new Error(`--opt takes: ${options.takes} is not a whole number of 1 or more`);
if (takes === 1) {
  engineSeconds += speak(todo, engineOptions);
} else {
  const asr = engines.asr;
  if (!asr) throw new Error(`--opt takes needs the entry asr in ${config}`);
  const base = Number(engineOptions.seed ?? 1);
  const tmp = join(voiceDir, '.takes');
  const cand = todo.map((t) => Array.from({ length: takes }, (_, k) => resolve(tmp, String(k), basename(t.clip))));
  for (let k = 0; k < takes; k++) {
    mkdirSync(join(tmp, String(k)), { recursive: true });
    engineSeconds += speak(todo.map((t, i) => ({ text: t.text, clip: cand[i][k] })), { ...engineOptions, seed: String(base + k) });
  }
  const [cmd, ...rest] = asr.command;
  const out = spawnSync(cmd, [...rest, ...cand.flat()], { encoding: 'utf8', env: { ...process.env, ...asr.env }, maxBuffer: 1 << 26 });
  if (out.status !== 0) throw new Error(`the recognizer exited with ${out.status ?? out.error}`);
  const heard = new Map(out.stdout.trim().split('\n').map((l) => JSON.parse(l)).map((r) => [resolve(r.file), String(r.text)]));
  const perChar = cand.flat().map((f) => wavSeconds(f) / Math.max(1, plain(todo[cand.findIndex((c) => c.includes(f))].text).length)).sort((a, b) => a - b);
  const usual = perChar[Math.floor(perChar.length / 2)];
  const report = todo.map((t, i) => {
    const scored = cand[i].map((f, k) => {
      const words = heard.get(resolve(f)) ?? '';
      const dist = Math.min(distance(t.say, words), distance(t.text, words));
      const rate = wavSeconds(f) / Math.max(1, plain(t.text).length);
      const odd = rate < usual * 0.6 || rate > usual * 1.6;
      // pauses the text gives no reason for: silences inside the clip
      // beyond the number of 、 and 。 inside the line
      const extra = Math.max(0, pauses(f) - (t.text.slice(0, -1).match(/[、。，．！？]/g)?.length ?? 0));
      return { take: k, seed: base + k, distance: +dist.toFixed(3), extraPauses: extra, seconds: +wavSeconds(f).toFixed(2), odd, heard: words, score: +(dist + 0.1 * extra).toFixed(3) };
    });
    const best = [...scored].sort((a, b) => Number(a.odd) - Number(b.odd) || a.score - b.score)[0];
    copyFileSync(cand[i][best.take], t.clip);
    return { clip: basename(t.clip), say: t.say, chosen: best.take, takes: scored };
  });
  rmSync(tmp, { recursive: true, force: true });
  const old = existsSync(join(voiceDir, 'takes.json')) && sameVoice ? JSON.parse(readFileSync(join(voiceDir, 'takes.json'), 'utf8')) : [];
  const keep = old.filter((r: { clip: string }) => !report.some((x) => x.clip === r.clip));
  writeFileSync(join(voiceDir, 'takes.json'), JSON.stringify([...keep, ...report], null, 2), 'utf8');
}

const thisRun = { lines: todo.length, chars: todo.reduce((a, j) => a + [...j.text].length, 0), engineSeconds: +engineSeconds.toFixed(1) };
const runs = [...(sameVoice ? was.runs : []), ...(todo.length ? [thisRun] : [])];
writeFileSync(record, JSON.stringify({ engine, options, runs }, null, 2), 'utf8');
console.log(JSON.stringify({ engine, voiceDir, lines: lines.length, made: todo.length, engineSeconds: +engineSeconds.toFixed(1) }));


// Kana-folded text without spaces or marks, for comparing what a line
// says with what a recognizer heard.
function plain(t: string) {
  return t.normalize('NFKC').replace(/[\u30a1-\u30f6]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0x60)).replace(/[^\p{L}\p{N}]/gu, '').toLowerCase();
}

// Edit distance between two texts over the length of the first.
function distance(a: string, b: string) {
  const x = [...plain(a)], y = [...plain(b)];
  let row = Array.from({ length: y.length + 1 }, (_, j) => j);
  for (let i = 1; i <= x.length; i++) {
    const next = [i];
    for (let j = 1; j <= y.length; j++) next[j] = Math.min(row[j] + 1, next[j - 1] + 1, row[j - 1] + (x[i - 1] === y[j - 1] ? 0 : 1));
    row = next;
  }
  return row[y.length] / Math.max(1, x.length);
}

// The data chunk of a 16-bit mono PCM WAV file: where it starts, how many
// samples, and the rate.
function pcm(file: string) {
  const b = readFileSync(file);
  let i = 12, rate = 0;
  while (i + 8 <= b.length) {
    const id = b.toString('ascii', i, i + 4), size = b.readUInt32LE(i + 4);
    if (id === 'fmt ') rate = b.readUInt32LE(i + 12);
    if (id === 'data') return { b, at: i + 8, n: Math.floor(Math.min(size, b.length - i - 8) / 2), rate, sizeAt: i + 4 };
    i += 8 + size + (size % 2);
  }
  throw new Error(`${file}: no data chunk`);
}

// Silences of 0.25 s or more between the first and the last sound.
function pauses(file: string) {
  const { b, at, n, rate } = pcm(file);
  const hop = Math.round(rate * 0.01);
  const level: number[] = [];
  for (let s = 0; s + hop <= n; s += hop) {
    let e = 0;
    for (let k = 0; k < hop; k++) e += (b.readInt16LE(at + 2 * (s + k)) / 32768) ** 2;
    level.push(Math.sqrt(e / hop));
  }
  const peak = Math.max(...level), quiet = level.map((v) => v < peak * 0.03);
  const first = quiet.indexOf(false), last = quiet.lastIndexOf(false);
  let count = 0, run = 0;
  for (let i = first; i <= last; i++) {
    run = quiet[i] ? run + 1 : 0;
    if (run === 25) count++;
  }
  return count;
}

function wavSeconds(file: string) {
  const { n, rate } = pcm(file);
  return n / rate;
}

// Cuts a clip 60 ms after its last voiced frame (a frame loud enough,
// whose autocorrelation shows a pitch between 70 and 400 Hz), with a
// 20 ms fade, so that a breath or a stray consonant after the words goes.
function cutAfterVoice(file: string) {
  const { b, at, n, rate, sizeAt } = pcm(file);
  const x = (k: number) => b.readInt16LE(at + 2 * k) / 32768;
  const win = Math.round(rate * 0.03), hop = Math.round(rate * 0.01);
  const lo = Math.round(rate / 400), hi = Math.round(rate / 70);
  let peak = 0;
  for (let k = 0; k < n; k++) peak = Math.max(peak, Math.abs(x(k)));
  let last = -1;
  for (let s = 0; s + win + hi < n; s += hop) {
    let e = 0;
    for (let k = 0; k < win; k++) e += x(s + k) ** 2;
    if (Math.sqrt(e / win) < peak * 0.05) continue;
    let best = 0;
    for (let lag = lo; lag <= hi; lag += 2) {
      let c = 0;
      for (let k = 0; k < win; k++) c += x(s + k) * x(s + k + lag);
      best = Math.max(best, c / e);
    }
    if (best > 0.5) last = s + win;
  }
  if (last < 0) return;
  const end = Math.min(n, last + Math.round(rate * 0.06)), fade = Math.round(rate * 0.02);
  if (end >= n - 1) return;
  for (let k = Math.max(0, end - fade); k < end; k++) b.writeInt16LE(Math.round(x(k) * 32768 * ((end - k) / fade)), at + 2 * k);
  b.writeUInt32LE(end * 2, sizeAt);
  b.writeUInt32LE(at + end * 2 - 8, 4);
  writeFileSync(file, b.subarray(0, at + end * 2));
}
