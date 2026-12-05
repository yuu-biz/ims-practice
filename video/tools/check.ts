// Fast checks of an episode's script, before anything is rendered. Takes
// the options of src/episode.ts. Exits 1 when an error is found.
//   - every beat the scene code reads (b.name) is defined by a cue
//   - a caption has at most two lines and fits the frame
//   - no caption is on screen for less than its characters at pace.maxCps
//   - a recorded line ends before its cue does, and before its caption leaves
//   - every node of the stage sits between the header and the caption band,
//     and nodes on one row leave room for a message between them
//   - clips in the voice folder that no line uses any more (left by edits)
import { createCanvas } from '@napi-rs/canvas';
import { existsSync, readdirSync } from 'node:fs';
import { Draw, W } from '../src/draw.ts';
import { fromArgs } from '../src/episode.ts';
import '../src/fonts.ts';
import { chars, clipName, speakText, spoken } from '../src/timeline.ts';
import { themes } from '../src/theme.ts';

const { name, ep, pace, scenes, voiceDir } = await fromArgs();
const d = new Draw(createCanvas(W, 200).getContext('2d'), themes.paper);
const errors: string[] = [];
const warnings: string[] = [];

if (pace.pause < pace.gap) warnings.push(`pace.pause ${pace.pause} < pace.gap ${pace.gap}: captions leave before the line ends`);

// The header ends near y=110 and a two-line caption starts near y=841.
// A message envelope is about 160-190 px wide and stays 70 px inside each
// box, so boxes on one row closer than STAGE.gap draw it over a box.
const STAGE = { top: 110, bottom: 830, gap: 150 };
const nodes = Object.entries(ep.topology.nodes);
for (const [id, n] of nodes) {
  if (n.y - n.h / 2 < STAGE.top || n.y + n.h / 2 > STAGE.bottom) {
    warnings.push(`topology: ${id} spans y ${n.y - n.h / 2}..${n.y + n.h / 2}, outside the stage ${STAGE.top}..${STAGE.bottom} (header above, captions below)`);
  }
}
for (const [ia, a] of nodes) {
  for (const [ib, b] of nodes) {
    if (a.y !== b.y || a.x >= b.x) continue;
    const between = nodes.some(([, c]) => c.y === a.y && c.x > a.x && c.x < b.x);
    const gap = b.x - b.w / 2 - (a.x + a.w / 2);
    if (!between && gap < STAGE.gap) warnings.push(`topology: ${ia} and ${ib} are ${gap} px apart; a message envelope between them covers the boxes (aim for 200 px)`);
  }
}

if (existsSync(voiceDir)) {
  const used = new Set(ep.scenes.flatMap((s) => s.cues.map(spoken).filter(Boolean).map((say) => clipName(s.id, speakText(ep, say)))));
  const stale = readdirSync(voiceDir).filter((f) => f.endsWith('.wav') && !used.has(f));
  if (stale.length) warnings.push(`${voiceDir}: ${stale.length} clip(s) no line uses (${stale.slice(0, 3).join(', ')}${stale.length > 3 ? ', ...' : ''}); safe to delete once the edits are final`);
}

// The drawing function is read as text: every b.<name> in it must be
// a beat that some cue of that scene defines.
for (const sc of scenes) {
  const body = sc.draw.toString();
  const used = new Set([...body.matchAll(/\bb\.(\w+)/g)].map((m) => m[1]));
  for (const u of used) if (!(u in sc.beats)) errors.push(`${sc.id}: the drawing reads beat "${u}", no cue defines it`);
  for (const b of Object.keys(sc.beats)) if (!used.has(b)) warnings.push(`${sc.id}: beat "${b}" is defined but the drawing does not read it`);

  for (const c of sc.caps) {
    const where = `${sc.id} ${c.at.toFixed(1)}s "${c.text.replace(/\n/g, ' / ')}"`;
    const lines = c.text.split('\n').length;
    if (lines > 2) errors.push(`${where}: ${lines} lines (at most 2)`);
    const w = d.measure(c.text, 50, true) + 96;
    if (w > W - 160) errors.push(`${where}: ${Math.round(w)} px wide (at most ${W - 160})`);
    // both ends are rounded to microseconds, so allow that much
    const cps = chars(c.text) / (c.end - c.at);
    if (chars(c.text) > pace.maxCps * (c.end - c.at + 2e-6)) errors.push(`${where}: ${cps.toFixed(1)} characters a second (at most ${pace.maxCps})`);
  }
  sc.cues.forEach((cue, i) => {
    const line = sc.lines.find((l) => l.cue === i);
    if (line?.recorded && line.at + line.secs > cue.at + cue.len) {
      errors.push(`${sc.id} cue ${i + 1}: the recorded line runs ${(line.at + line.secs - cue.at - cue.len).toFixed(2)} s past the cue (hold is pinned?)`);
    }
    const cap = sc.caps.find((c) => c.at === cue.at);
    if (line?.recorded && cap && line.at + line.secs > cap.end + 1e-6) {
      warnings.push(`${sc.id} cue ${i + 1}: the caption leaves ${(line.at + line.secs - cap.end).toFixed(2)} s before the line ends`);
    }
  });
}

const lines = scenes.flatMap((s) => s.lines);
for (const w of warnings) console.log(`warning: ${w}`);
for (const e of errors) console.log(`error: ${e}`);
console.log(JSON.stringify({ episode: name, scenes: scenes.length, seconds: +scenes.reduce((a, s) => a + s.dur, 0).toFixed(2), lines: lines.length, recorded: lines.filter((l) => l.recorded).length, warnings: warnings.length, errors: errors.length }));
process.exitCode = errors.length ? 1 : 0;

