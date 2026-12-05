"""Speaks the lines of a jobs file (see tools/voice.ts) with Irodori-TTS.
Runs with the Python of an Irodori-TTS checkout, and calls its infer.py
once per line with the model kept loaded, so the defaults are those of
infer.py.

Options:
  repo        the Irodori-TTS checkout (required)
  checkpoint  Hugging Face id (default Aratako/Irodori-TTS-v4.1-Small)
  caption     a description of the voice (voice design)
  ref         WAV files, or latents (.pt) saved by Irodori, whose voice to
              follow, separated by |; without it, --no-ref.
              Use only a recording you have the right to use this way.
  seed        the sampling seed (default 1)
  args        more infer.py options, separated by spaces

The model embeds an inaudible watermark in what it writes.
"""
import json
import os
import shlex
import sys


def main():
    jobs = json.load(open(sys.argv[1], encoding="utf-8"))
    o = jobs["options"]
    sys.path.insert(0, o["repo"])
    os.chdir(o["repo"])
    import infer
    from irodori_tts.inference_runtime import get_cached_runtime

    class Cached:
        from_key = staticmethod(lambda key: get_cached_runtime(key)[0])

    infer.InferenceRuntime = Cached
    common = ["--hf-checkpoint", o.get("checkpoint", "Aratako/Irodori-TTS-v4.1-Small"), "--seed", o.get("seed", "1")]
    common += ["--caption", o["caption"]] if o.get("caption") else []
    # ref: one or more WAV files, or latents (.pt) saved by Irodori,
    # separated by |, joined in order
    refs = [r for r in o.get("ref", "").split("|") if r]
    if not refs:
        common += ["--no-ref"]
    elif all(r.endswith(".pt") for r in refs):
        common += ["--ref-latents", *refs]
    else:
        common += ["--ref-wavs", *refs]
    common += shlex.split(o.get("args", ""))
    for line in jobs["lines"]:
        sys.argv = ["infer.py", *common, "--text", line["text"], "--output-wav", line["file"]]
        infer.main()


if __name__ == "__main__":
    main()
