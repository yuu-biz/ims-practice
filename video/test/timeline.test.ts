// Tests that need no rendering: every episode's script passes the checks,
// readings and clip names, the frame clock, and inputs the resolver
// refuses. Run with npm test.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readdirSync } from 'node:fs';
import { test } from 'node:test';
import { clipName, display, frameRange, resolve, speakText, type Episode } from '../src/timeline.ts';

const episodes: [string, Episode][] = await Promise.all(
  readdirSync('episodes').map(async (name) => [name, (await import(`../episodes/${name}/script.ts`)).episode] as [string, Episode]),
);

const tiny = (cues: Episode['scenes'][number]['cues'], readings?: Record<string, string>): Episode => ({
  title: 't', chapters: ['c'], topology: { nodes: {}, links: [] } as unknown as Episode['topology'],
  pace: { speakCps: 6, pause: 0.8, gap: 0.4, lead: 0.8, voiceLead: 0.15, maxCps: 7 },
  readings, scenes: [{ id: 'S01', chapter: 0, title: 't', draw: () => {}, cues }],
});

test('a ruby reading shows its base on screen and its reading to the synthesiser', () => {
  assert.equal(display('網《もう》に登録する'), '網に登録する');
  assert.equal(speakText({}, '網《もう》に登録する'), 'もうに登録する');
  assert.equal(display('｜S-CSCF《エス シーエスシーエフ》へ'), 'S-CSCFへ');
  assert.equal(speakText({}, '｜S-CSCF《エス シーエスシーエフ》へ'), 'エス シーエスシーエフへ');
});

test('the dictionary applies outside a ruby reading, not inside it', () => {
  const ep = { readings: { 'P-CSCF': 'ピー シーエスシーエフ', 網: 'あみ' } };
  assert.equal(speakText(ep, 'P-CSCF と網《もう》'), 'ピー シーエスシーエフ ともう');
});

test('the caption and the narration script carry the base text', () => {
  const [sc] = resolve(tiny([{ text: '網《もう》の中で' }]));
  assert.equal(sc.caps[0].text, '網の中で');
  assert.equal(sc.lines[0].say, '網の中で');
  assert.equal(sc.lines[0].speak, 'もうの中で');
});

test('a clip goes stale when its reading changes, and only then', () => {
  const name = (readings: Record<string, string>, text = 'S-CSCF が選ぶ') =>
    clipName('S01', speakText({ readings }, text));
  assert.equal(name({ 'S-CSCF': 'エス' }), name({ 'S-CSCF': 'エス', HSS: 'エイチ' }));
  assert.notEqual(name({ 'S-CSCF': 'エス' }), name({ 'S-CSCF': 'エス シーエスシーエフ' }));
  assert.notEqual(name({}, '網《もう》'), name({}, '網《あみ》'));
});

for (const [name, ep] of episodes) {
  test(`${name}: the script passes tools/check.ts`, () => {
    // without the recorded clips, which are not in Git: lengths come from the text
    execFileSync(process.execPath, ['tools/check.ts', '--episode', name, '--voice-dir', 'none'], { stdio: 'pipe' });
  });

  test(`${name}: frames follow the clock of the whole video`, () => {
    const fps = 30;
    const scenes = resolve(ep, { voiceDir: '' });
    let next = 0;
    for (const sc of scenes) {
      const [first, end] = frameRange(sc, fps);
      assert.equal(first, next, `${sc.id} starts where the scene before it ends`);
      assert.ok(Math.abs(first / fps - sc.start) <= 0.5 / fps + 1e-9, `${sc.id} starts within half a frame of its time`);
      next = end;
    }
    const total = scenes.reduce((a, s) => a + s.dur, 0);
    assert.equal(next, Math.round(total * fps));
  });
}

test('the resolver refuses what it would misread', () => {
  const [, ep] = episodes[0];
  assert.throws(() => resolve(ep, { ids: [ep.scenes[0].id, 'BAD'] }), /no scene BAD/);
  assert.throws(() => resolve(tiny([{ text: 'a', beats: { x: 0 } }, { text: 'b', beats: { x: 0 } }])), /already defined/);
  assert.throws(() => resolve(tiny([{ text: 'a', sfx: [['arrive', -1]] }])), /before the scene/);
  assert.throws(() => resolve(tiny([{ text: 'a', hold: 0.2, gap: 0.4 }])), /never shows/);
});
