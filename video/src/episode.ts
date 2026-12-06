// Reads the command line every tool shares and resolves the episode it
// names. The engine under src/ is shared; everything about one topic
// lives in episodes/<name>/.
//   --episode registration   episodes/registration/script.ts (the default)
//   --scenes S09,S10         only these scenes (probe scenes only when named)
//   --pace speakCps=7,pause=0.5   override the episode's pace for this run
//   --voice-dir dir          recorded lines (default out/voice/<episode>); 'none'
//                            ignores every clip, so lengths come from the text
//                            alone. The clips found there set the lengths even
//                            when the voice is not mixed in.
import { join } from 'node:path';
import { resolve, type Episode, type Pace } from './timeline.ts';

export async function fromArgs(argv = process.argv.slice(2)) {
  const args = new Map<string, string>();
  // An option followed by another option, or by nothing, is a flag
  // (--suggest) and reads as 'true'.
  for (let i = 0; i < argv.length; i++) {
    const key = argv[i];
    if (!key.startsWith('--')) throw new Error(`unexpected argument ${key}`);
    const next = argv[i + 1];
    const flag = next === undefined || next.startsWith('--');
    args.set(key.slice(2), flag ? 'true' : next);
    if (!flag) i++;
  }
  const name = args.get('episode') ?? 'registration';
  const ep: Episode = (await import(`../episodes/${name}/script.ts`)).episode;
  const pace: Partial<Pace> = {};
  for (const kv of args.get('pace')?.split(',') ?? []) {
    const [k, v] = kv.split('=');
    if (!(k in ep.pace)) throw new Error(`--pace: no setting ${k}; known: ${Object.keys(ep.pace).join(', ')}`);
    const x = Number(v);
    const positive = k === 'speakCps' || k === 'maxCps';
    if (v === undefined || v === '' || !Number.isFinite(x) || x < 0 || (positive && x === 0)) {
      throw new Error(`--pace: ${k}=${v} is not a number ${positive ? 'above 0' : 'of 0 or more'}`);
    }
    pace[k as keyof Pace] = x;
  }
  const vd = args.get('voice-dir') ?? join('out/voice', name);
  const voiceDir = vd === 'none' ? '' : vd;
  const scenes = resolve(ep, { ids: args.get('scenes')?.split(','), pace, voiceDir });
  if (!scenes.length) throw new Error('no scenes selected');
  return { args, name, ep, pace: { ...ep.pace, ...pace }, voiceDir, scenes };
}
