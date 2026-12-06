"""Speaks the lines of a jobs file (see tools/voice.ts) with a Drama 3
model on speech.cpp: starts `speech serve` with the model once, posts
each line to its HTTP API, and stops it. Needs only the Python standard
library.

Options:
  exe       path of speech.cpp's speech.exe (required)
  model     the model file (.gguf) (required)
  voice     a voice file made with `speech voice` (with the transcripts of
            its recordings); without it, the model's own voice design.
            Use only recordings you have the right to use this way.
  prefix    text put before each line, such as a bracketed description
            of the voice and the delivery
  seed      the seed of the first try (default 1)
  tries     how many seeds to try for a clip that comes out much shorter
            than its text needs (default 4)
  device    a device `speech devices` lists (default Vulkan0)
  port      the port to serve on (default 8091)
  args      more `speech serve` options, separated by spaces
  dllpath   folders put before PATH for the server, separated by ;, such
            as those of the CUDA runtime a CUDA build needs

On Vulkan, the F16 and cooperative-matrix paths are turned off, as the
model's documentation asks for this model.
"""
import json
import os
import shlex
import subprocess
import sys
import time
import urllib.error
import urllib.request


def get(url):
    try:
        with urllib.request.urlopen(url, timeout=2) as r:
            return r.read()
    except OSError:
        return None


def post(url, body):
    req = urllib.request.Request(url, data=json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json"}, method="POST")
    # The first request after the server starts has been seen to fail
    # once with 500; the same request then succeeds.
    for attempt in range(2):
        try:
            with urllib.request.urlopen(req, timeout=600) as r:
                return r.read()
        except urllib.error.HTTPError as e:
            if attempt:
                raise
            print(f"drama3: {e}; trying once more", file=sys.stderr)


def seconds(wav):
    """Length of a PCM WAV held in memory, from its fmt and data chunks."""
    if len(wav) < 12 or wav[:4] != b"RIFF":
        return 0.0
    i, rate = 12, 0
    while i + 8 <= len(wav):
        cid, size = wav[i:i + 4], int.from_bytes(wav[i + 4:i + 8], "little")
        if cid == b"fmt ":
            rate = int.from_bytes(wav[i + 16:i + 20], "little")
        if cid == b"data" and rate:
            return min(size, len(wav) - i - 8) / rate
        i += 8 + size + (size % 2)
    return 0.0


def main():
    jobs = json.load(open(sys.argv[1], encoding="utf-8"))
    o = jobs["options"]
    port = o.get("port", "8091")
    url = f"http://127.0.0.1:{port}"
    if get(f"{url}/health") is not None:
        sys.exit(f"something already answers at {url}; set the port option")
    env = {**os.environ, "GGML_VK_DISABLE_F16": "1", "GGML_VK_DISABLE_COOPMAT": "1", "GGML_VK_DISABLE_COOPMAT2": "1"}
    if o.get("dllpath"):
        env["PATH"] = o["dllpath"] + os.pathsep + env.get("PATH", "")
    cmd = [o["exe"], "serve", o["model"], "--host", "127.0.0.1", "--port", port,
           "--device", o.get("device", "Vulkan0")]
    if o.get("voice"):
        cmd += ["--add-voice", f"ref={o['voice']}", "--voice", "ref"]
    else:
        cmd += ["--voice", "none"]
    cmd += shlex.split(o.get("args", ""))
    server = subprocess.Popen(cmd, env=env)
    try:
        for _ in range(900):
            if server.poll() is not None:
                sys.exit(f"speech serve exited with {server.returncode}")
            if get(f"{url}/health") is not None:
                break
            time.sleep(1)
        else:
            sys.exit(f"speech serve did not answer at {url} within 900 s")
        model = json.loads(get(f"{url}/v1/models"))["data"][0]["id"]
        seed = int(o.get("seed", "1"))
        tries = int(o.get("tries", "4"))
        for line in jobs["lines"]:
            text = o.get("prefix", "") + line["text"]
            # The model may stop in the middle of a sentence or speak
            # nothing. A clip much shorter than the text needs is made
            # again with the next seed; after the last try the longest
            # one is kept.
            # The prefix is direction, not speech, so only the line counts.
            spoken = len(line["text"].replace(" ", ""))
            floor = max(0.6, spoken / 14)
            best = b""
            for k in range(tries):
                body = {"model": model, "input": text, "response_format": "wav", "seed": seed + k}
                audio = post(f"{url}/v1/audio/speech", body)
                if seconds(audio) > seconds(best):
                    best = audio
                if seconds(audio) >= floor:
                    break
                print(f"drama3: {seconds(audio):.2f} s for {spoken} characters with seed {seed + k}; trying the next seed", file=sys.stderr)
            with open(line["file"], "wb") as f:
                f.write(best)
    finally:
        # A server whose device was lost may not stop when asked
        server.terminate()
        try:
            server.wait(timeout=30)
        except subprocess.TimeoutExpired:
            server.kill()
            server.wait(timeout=30)


if __name__ == "__main__":
    main()
