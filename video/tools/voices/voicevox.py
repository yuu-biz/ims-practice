"""Speaks the lines of a jobs file (see tools/voice.ts) with a VOICEVOX
engine over its HTTP API. Needs only the Python standard library.

Options:
  url         the engine (default http://127.0.0.1:50021)
  run         path of the engine's run.exe; when the engine does not
              answer at url, it is started for this run and stopped after
  speaker     style id (2 is 四国めたん ノーマル)
  speedScale, pitchScale, intonationScale  as in the engine's audio query

The credit and the terms of each voice are those of the voice library;
read them before publishing anything made with it.
"""
import json
import subprocess
import sys
import time
import urllib.parse
import urllib.request


def call(url, path, params, body=None):
    req = urllib.request.Request(
        f"{url}{path}?{urllib.parse.urlencode(params)}",
        data=json.dumps(body).encode() if body is not None else b"",
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=300) as r:
        return r.read()


def alive(url):
    try:
        with urllib.request.urlopen(f"{url}/version", timeout=2) as r:
            return r.read().decode()
    except OSError:
        return None


def main():
    jobs = json.load(open(sys.argv[1], encoding="utf-8"))
    o = jobs["options"]
    url = o.get("url", "http://127.0.0.1:50021").rstrip("/")
    speaker = o.get("speaker", "2")
    engine = None
    if not alive(url):
        if "run" not in o:
            sys.exit(f"no VOICEVOX engine at {url}; start it, or set the run option")
        port = urllib.parse.urlparse(url).port or 50021
        engine = subprocess.Popen([o["run"], "--host", "127.0.0.1", "--port", str(port)],
                                  stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        for _ in range(120):
            if alive(url):
                break
            time.sleep(1)
        else:
            engine.kill()
            sys.exit(f"the VOICEVOX engine did not answer at {url} within 120 s")
    try:
        print(f"voicevox {alive(url)} speaker {speaker}", file=sys.stderr)
        for line in jobs["lines"]:
            q = json.loads(call(url, "/audio_query", {"text": line["text"], "speaker": speaker}))
            for k in ("speedScale", "pitchScale", "intonationScale"):
                if k in o:
                    q[k] = float(o[k])
            q["outputSamplingRate"] = 48000
            with open(line["file"], "wb") as f:
                f.write(call(url, "/synthesis", {"speaker": speaker}, q))
    finally:
        if engine:
            engine.terminate()
            engine.wait(timeout=30)


if __name__ == "__main__":
    main()
