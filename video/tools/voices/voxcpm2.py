"""Speaks the lines of a jobs file (see tools/voice.ts) with VoxCPM2,
through the voxcpm package, torch and soundfile.

Options:
  control  a description of the voice (voice design), put before each line
  ref      a WAV file whose voice to follow instead of, or with, control.
           Use only a recording you have the right to use this way.
  seed     the random seed, set again before each line (default 1)
  cfg, steps  guidance scale and inference steps (default 2.0 and 10)
  model    Hugging Face id or local folder (default openbmb/VoxCPM2)
"""
import json
import sys

import soundfile as sf
import torch
from voxcpm import VoxCPM


def main():
    jobs = json.load(open(sys.argv[1], encoding="utf-8"))
    o = jobs["options"]
    model = VoxCPM.from_pretrained(o.get("model", "openbmb/VoxCPM2"), load_denoiser=False, optimize=False)
    sr = model.tts_model.sample_rate
    control = o.get("control", "").strip()
    for line in jobs["lines"]:
        torch.manual_seed(int(o.get("seed", "1")))
        text = f"({control}){line['text']}" if control else line["text"]
        wav = model.generate(
            text=text,
            reference_wav_path=o.get("ref"),
            cfg_value=float(o.get("cfg", "2.0")),
            inference_timesteps=int(o.get("steps", "10")),
        )
        sf.write(line["file"], wav, sr, subtype="FLOAT")


if __name__ == "__main__":
    main()
