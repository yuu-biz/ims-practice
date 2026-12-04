// Writes what the other tools read from the timeline. Takes the options
// of src/episode.ts and --out (default out):
//   captions.srt    subtitles
//   timeline.json   scenes, sound cues and recorded lines, for the audio synth
//   timeline.csv    one row per cue: where it starts, how long, and what set the length
//   narration.md    the lines to read aloud, with times, for a reader or a review
//   voice.json      every line with its clip file, the text for a speech
//                   synthesiser (readings applied), and whether it is recorded
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fromArgs } from './episode.ts';

const { args, ep, scenes } = await fromArgs();
const out = args.get('out') ?? 'out';
mkdirSync(out, { recursive: true });

const stamp = (s: number) => {
  const ms = Math.round(s * 1000);
  const h = Math.floor(ms / 3600000), m = Math.floor((ms % 3600000) / 60000), sec = Math.floor((ms % 60000) / 1000);
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:${String(sec).padStart(2, '0')},${String(ms % 1000).padStart(3, '0')}`;
};
const mmss = (s: number) => `${Math.floor(s / 60)}:${(s % 60).toFixed(1).padStart(4, '0')}`;

const srt: string[] = [];
let n = 1;
for (const sc of scenes) {
  for (const c of sc.caps) srt.push(String(n++), `${stamp(sc.start + c.at)} --> ${stamp(sc.start + c.end)}`, c.text, '');
}
writeFileSync(join(out, 'captions.srt'), srt.join('\n'), 'utf8');

const total = scenes.reduce((a, s) => a + s.dur, 0);
writeFileSync(join(out, 'timeline.json'), JSON.stringify({
  total,
  scenes: scenes.map((s) => ({ id: s.id, chapter: s.chapter, chapterName: ep.chapters[s.chapter], title: s.title, start: s.start, dur: s.dur, music: s.music })),
  sfx: scenes.flatMap((s) => s.sfx.map((x) => ({ at: +(s.start + x.at).toFixed(3), kind: x.kind, scene: s.id }))),
  voice: scenes.flatMap((s) => s.lines.filter((l) => l.recorded).map((l) => ({ at: +(s.start + l.at).toFixed(3), file: l.file, secs: l.secs, scene: s.id }))),
}, null, 2), 'utf8');

const csv = ['scene,cue,start,length,set_by,speech,min,caption'];
for (const s of scenes) {
  s.cues.forEach((c, i) => {
    const cap = s.caps.find((x) => x.at === c.at);
    csv.push([s.id, i + 1, (s.start + c.at).toFixed(2), c.len.toFixed(2), c.by, c.speech.toFixed(2), c.min, `"${(cap?.text ?? '').replace(/\n/g, ' / ').replace(/"/g, '""')}"`].join(','));
  });
}
writeFileSync(join(out, 'timeline.csv'), csv.join('\n') + '\n', 'utf8');

const md = [`# ${ep.title}（読み上げ原稿）`, '', `${scenes.length} 場面、${mmss(total)}。時刻は動画の頭から。`, ''];
for (const s of scenes) {
  md.push(`## ${s.id} ${mmss(s.start)} ${s.title}`.trimEnd(), '');
  for (const l of s.lines) md.push(`- ${mmss(s.start + l.at)} ${l.say}${l.recorded ? '' : `（未収録、${l.secs.toFixed(1)} 秒と見積もり）`}`);
  md.push('');
}
writeFileSync(join(out, 'narration.md'), md.join('\n'), 'utf8');
const lines = scenes.flatMap((s) => s.lines.map((l) => ({ scene: s.id, file: l.file, say: l.say, speak: l.speak, recorded: l.recorded, secs: l.secs })));
writeFileSync(join(out, 'voice.json'), JSON.stringify(lines, null, 2), 'utf8');
console.log(JSON.stringify({ scenes: scenes.length, seconds: +total.toFixed(3), captions: n - 1, lines: lines.length, recorded: lines.filter((l) => l.recorded).length }));
