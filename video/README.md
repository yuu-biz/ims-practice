# A kit for IMS explainer videos

[日本語](README.ja.md)

The source of explainer videos (1920×1080, 30 fps) with Japanese captions, background music and sound effects, and optional narration. Our own drawing code paints each frame on a 2D canvas, and ffmpeg encodes the frames as H.264 with AAC audio. The music and the sound effects are synthesised by a Python script too. The fonts are the only outside material.

The first episode is "What registering with IMS means" (`episodes/registration/`).

## What you need

- Node.js 24 or later (it runs the TypeScript directly)
- Python 3.10 or later with NumPy (for the sound)
- ffmpeg with libx264 and AAC
- The fonts come from the npm packages `@fontsource/biz-udpgothic` and `@fontsource/biz-udgothic` (SIL OFL 1.1), installed by `npm ci`. The BIZ UD fonts that ship with Windows are under Microsoft's product terms, so the kit does not use them.
- a speech synthesiser, to make the narration with one (see Adding narration)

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

Narration files set the lengths even when `--voice on` does not mix them in. With files present, `speakCps` has no effect, so change the overall speed by speaking the lines again (`node tools/voice.ts --engine <name> --opt <speed setting> --all`). The files are not in Git, so keep the folder of files with a frozen video.

```sh
node tools/pace.ts            # cues with the most spare time first; every cue goes to out/pace.csv
node tools/pace.ts --suggest  # a proposed min per cue, from where its motion ends
```

## Adding narration

1. `node src/export.ts` writes the narration script `out/narration.md` and the list of voice files per cue, `out/voice.json`.
   A reading for one place is written as ruby in the caption or `say`: `網《もう》` (the run of kanji before 《 is the base) or `｜S-CSCF《エス シーエスシーエフ》` (｜ marks where the base starts). The screen and `narration.md` show the base, and speech synthesis gets the reading. The episode's `readings` dictionary applies to the rest of the text.
2. To make the voice with a speech synthesiser, run `node tools/voice.ts --engine <name>`. It speaks only the lines that have no voice file yet; `--all` speaks them all again. The engines are listed in `tools/voices.local.json` (not in Git; copy `tools/voices.example.json` and fill in where the engines are) with their command, options and environment variables. `--opt speaker=2` changes an option for one run.
3. To record a person, put each recording under the `file` name in `voice.json` (16-bit PCM WAV). The name is derived from the text passed to speech synthesis (with the reading dictionary applied), so only cues whose text or reading changed need recording again.
4. Export again and each cue's length fits its voice. Building with `--voice on` mixes the voice in and lowers the music under it.

### Connecting a speech synthesiser

An engine can be any command that is called in one fixed way. `tools/voice.ts` calls the command with the path of a jobs file at the end. The jobs file is `{"options": {...}, "lines": [{"text": "the text to speak", "file": "the WAV to write"}]}`, and the command writes a WAV (any sample rate and format) to `file` for each of `lines`. `tools/voice.ts` then treats every engine the same way. It trims the silence at both ends, sets every clip to the same loudness, and puts it in the voice folder as mono 48 kHz 16-bit PCM. `engine.json` in the folder records the engine, its options and how long the synthesis took. One folder holds the voice of one engine with one set of options.

`tools/voices/` has commands that connect these engines. None of them contains the engine itself. Before publishing, check the terms of the voice you use and how it must be credited.

| Command | Engine | Main options |
| --- | --- | --- |
| `voicevox.py` | VOICEVOX (its HTTP API; needs only the standard library) | `url`, `run` (the engine's `run.exe`, started for this run when nothing answers), `speaker` (style id), `speedScale` |
| `irodori.py` | Irodori-TTS (runs with the Python of its checkout) | `repo`, `checkpoint`, `caption` (a description of the voice), `ref` (a WAV of the voice to follow), `seed`, `args` |
| `voxcpm2.py` | VoxCPM2 (voxcpm) | `control` (a description of the voice), `ref` (a WAV of the voice to follow), `seed`, `cfg`, `steps` |
| `drama3.py` | Drama-3-Japanese on speech.cpp (starts `speech serve` once and sends each line to its HTTP API; needs only the standard library) | `exe`, `model`, `voice` (a voice file made with `speech voice`), `prefix` (a bracketed direction put before each line), `seed`, `tries`, `device`, `args`, `dllpath`. The model's licence allows only non-commercial research and personal use, so do not use it in a published video |
| `windows.ps1` | Windows voices | `voice`, `rate`. Whether they may be used in a published video has not been checked, so use them only to measure timing and to listen |

Give `ref` only a recording you may use this way, such as your own voice or a voice made with the same engine.

An engine that makes a voice from a description may change the voice a little from line to line. To keep it the same, write one sentence in the option `reference`. `tools/voice.ts` first has the engine speak that sentence once, into `reference/reference.wav`, and then passes that voice as `ref` for every line. The voice is still the one the description made, and it stays the same across lines. Changing the `reference` sentence makes a different voice, so every line is made again.

`tools/voice.ts` itself handles these options, so they work the same for every engine.

| Option | What it does |
| --- | --- |
| `text` | Tidies what the engine reads. `brackets` reads （ ） as a pause. `joinkana` drops the spaces inside a run of katakana (`ピー シーエスシーエフ`), which some engines read as long pauses. Steps join with `+` |
| `takes` | Speaks every line this many times, with the seeds `seed`, `seed + 1`, and so on. A speech recognizer writes down each take, and the take closest to the line, with the fewest pauses the text gives no reason for, is kept. `takes.json` in the folder lists every take and the one kept |
| `clean` | `declick` removes short clicks. `tail` cuts what follows the last voiced sound, such as a breath or a stray consonant. Steps join with `+` |

The recognizer for `takes` is the entry `asr` in `tools/voices.local.json`. It is a command that gets the WAV files at the end and prints one JSON line per file, with `file` and `text`. A recognizer hears the words but not clicks, unnatural pauses or intonation, so a person still listens to the result.

To hear the same lines in several voices, make each voice in its own `--voice-dir` and write a page that compares them.

```sh
node tools/voice.ts --engine voicevox --scenes S09 --voice-dir out/voice/compare/voicevox
node tools/voice.ts --engine irodori --scenes S09 --voice-dir out/voice/compare/irodori
node tools/voice_compare.ts --scenes S09 --dirs voicevox=out/voice/compare/voicevox,irodori=out/voice/compare/irodori --out out/compare/index.html
```

The page plays the voices side by side for each line, and lists each voice's length, characters per second, the scene lengths that voice gives, and how long the synthesis took. Whether a voice is easy to listen to and reads the terms right is for a person to hear.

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
