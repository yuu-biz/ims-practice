# A kit for IMS explainer videos

[日本語](README.ja.md)

The source of explainer videos (1920×1080, 30 fps) with Japanese captions, background music and sound effects, and optional narration. Our own drawing code paints each frame on a 2D canvas, and ffmpeg encodes the frames as H.264 with AAC audio. The music and the sound effects are synthesised by a Python script too. The fonts are the only outside material.

The first episode is "What registering with IMS means" (`episodes/registration/`).

## What you need

- Node.js 24 or later (it runs the TypeScript directly)
- Python 3.10 or later with NumPy (for the sound)
- ffmpeg with libx264 and AAC
- The fonts come from the npm packages `@fontsource/biz-udpgothic` and `@fontsource/biz-udgothic` (SIL OFL 1.1), installed by `npm ci`. The BIZ UD fonts that ship with Windows are under Microsoft's product terms, so the kit does not use them.
- Windows and PowerShell 7, only to make a scratch narration

```sh
npm ci
npx tsc -p .          # type check
node tools/check.ts   # check the script
npm test              # tests of the timeline (readings, frame clock)
```

## Folders

| Path | Contents |
| --- | --- |
| `src/` | Drawing, timing and export code that every episode uses |
| `episodes/<name>/script.ts` | The episode's script: scenes and their cues, the pace settings, and a reading dictionary |
| `episodes/<name>/topology.ts` | The episode's stage: where each role sits, and the lines between roles |
| `episodes/<name>/scenes/` | The drawing code of each scene |
| `audio/make_audio.py` | Synthesis of the music, the sound effects and the narration mix |
| `tools/` | Checks and build tools |
| `out/` | Everything written out (not in Git) |

## Building

```sh
# The whole video (captions, sound, frames and the final mux in one go)
bash tools/build.sh out/registration.mp4

# Some scenes only, at another pace, with the narration mixed in
bash tools/build.sh out/clip.mp4 --scenes S09,S10 --pace speakCps=7,pause=0.5 --voice on

# Another theme
bash tools/build.sh out/registration-night.mp4 --theme night
```

Every tool accepts the arguments that follow the output file of `tools/build.sh`.

| Argument | Meaning |
| --- | --- |
| `--episode <name>` | The episode (default `registration`) |
| `--scenes S09,S10` | Choose scenes. A scene with `probe: true` is included only when named |
| `--pace speakCps=7,pause=0.5` | Override the episode's pace settings for this run only |
| `--voice-dir <dir>` | Where the narration files are (default `out/voice/<episode>`). `none` ignores the files and sets lengths from the character count alone |

If `tools/env.local.sh` exists (it is not in Git), the frame-drawing step runs inside the shared resource lock, and the start, end and exit code of each job are appended to `IMS_JOB_LOG` (default `out/resource_jobs.tsv`). `tools/env.local.sh.example` shows how to write it.

## Adjusting the pace

A cue's length is its `hold` if it has one. Otherwise it is the longest of:

- the motion minimum (`min`)
- the length of the spoken line plus `voiceLead` before it and the pause `pause` after it. The length is that of the narration file if there is one, otherwise the character count divided by `speakCps`
- the time to read the caption at 7 characters a second (`maxCps`)

When one cue's length changes, the times of all later cues move with it. The drawing code reads times by beat name, so it needs no change.

Narration files set the lengths even when `--voice on` does not mix them in. With files present, `speakCps` has no effect, so change the overall speed by recording again (for the scratch voice, `scratch_voice.ps1 -Rate 3 -All`). The files are not in Git, so keep the folder of files with a frozen video.

```sh
node tools/pace.ts            # cues with the most spare time first; every cue goes to out/pace.csv
node tools/pace.ts --suggest  # a proposed min per cue, from where its motion ends
```

## Adding narration

1. `node src/export.ts` writes the narration script `out/narration.md` and the list of voice files per cue, `out/voice.json`.
   A reading for one place is written as ruby in the caption or `say`: `網《もう》` (the run of kanji before 《 is the base) or `｜S-CSCF《エス シーエスシーエフ》` (｜ marks where the base starts). The screen and `narration.md` show the base, and speech synthesis gets the reading. The episode's `readings` dictionary applies to the rest of the text.
2. To measure lengths with a scratch voice, run `pwsh tools/scratch_voice.ps1`. Whether the Windows voices may be used in a published video has not been checked, so use them only to measure timing and to listen.
3. Put the real voice under the `file` name in `voice.json` (16-bit PCM WAV). The name is derived from the text passed to speech synthesis (with the reading dictionary applied), so only cues whose text or reading changed need recording again.
4. Export again and each cue's length fits its voice. Building with `--voice on` mixes the voice in and lowers the music under it.

## Looking at the result

```sh
# Proof sheets per scene (one frame per caption, three columns)
node src/render.ts --sheets out/sheets
node src/render.ts --sheets out/sheets --scenes S10 --theme night

# A strip of 12 frames, 0.3 s apart, from a chosen time (the middle of a message, the order of motions)
node src/render.ts --scenes S10 --strip S10@19.5

# Stills at chosen times
node src/render.ts --scenes S10 --stills S10@19.5,S10@52
```

Stills and sheets are for checking the layout. Check motion and pacing by playing the exported MP4.

## Checking

| Tool | What it checks |
| --- | --- |
| `node tools/check.ts` | That the beats the drawing reads exist in the script. Caption line count, width and reading speed. That each voice fits in its cue and caption. That the roles on the stage sit between the heading and the captions, and boxes keep apart. Voice files no line uses any more |
| `npm test` | Readings and clip names, the frame clock, and inputs the timeline refuses |
| `node tools/pace.ts` | Each cue's length against the time it needs |
| `node tools/frame_hash.ts` | A hash of the drawing per scene, to see that a code cleanup left the picture unchanged |
| `node tools/font_probe.ts` | That every character in the captions and the scene code is in the fonts |
| `bash tools/qa.sh out/x.mp4` | Decoding to the end, black frames, freezes, silence, loudness, a reduced-size view, SHA-256 |

## What gets written

`node src/export.ts --out out` writes the following. `tools/build.sh` runs it too, writing into a folder named after the output file (`out/clip/` for `out/clip.mp4`).

- `captions.srt`: the captions.
- `timeline.json`: the times of scenes, sound effects and narration. The sound synthesis reads it.
- `timeline.csv`: each cue's start, length, and what set the length (`hold`, `min`, `speech`, `reading`).
- `narration.md`: the narration script.
- `voice.json`: the narration file names, the spoken text, the text passed to speech synthesis (with the reading dictionary applied), and whether a recording exists.

## Known limits

- The captions are burnt into the picture. An SRT is written separately but is not embedded in the video file.
- At a width of about 390 px, the captions and box names stay readable, but the value chips do not.
- The sound is the same on every build (the random seed is fixed). AAC encoding differs between ffmpeg versions, though.
- The parts (`src/kit.ts`) suit subjects that show messages passing and the values inside a node. An episode that needs another kind of view draws it in its own scene files.
