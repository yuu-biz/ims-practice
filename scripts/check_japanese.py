#!/usr/bin/env python3
"""Check the Japanese name for sequence diagrams outside code blocks,
and that no control character is left in the text.

Usage: check_japanese.py [path ...] (default: tracked Markdown).
"""
import re
import subprocess
import sys

CODE = re.compile(r"`[^`]*`")
# A text that names the old word, in brackets as a word, may say it.
OLD_TERM = re.compile(r"(?<!「)ラダー図(?!」)|ラダー(?=を|の|に|で|が|は)")
# A control character other than a tab is never text: a tool that set
# code spans aside under such marks and did not put them back leaves
# them where the reader expected the code.
CONTROL = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
# This script and its test spell out what they look for.
SKIPPED = re.compile(r"^scripts/check_japanese(?:_test)?\.py$")


def tracked(paths):
    if paths:
        return paths
    out = subprocess.run(["git", "ls-files", "-z", "*.md"], capture_output=True, text=True, check=True).stdout
    return [p for p in out.rstrip("\0").split("\0") if p and not SKIPPED.search(p) and not p.startswith((".agents/skills/yomiyasu/", ".agents/skills/tsuzuri/"))]


def findings(text):
    """The line numbers and the problems of one file."""
    found = []
    fenced = False
    for number, line in enumerate(text.split("\n"), 1):
        if CONTROL.search(line):
            found.append((number, "a control character: put back the text it stands for"))
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
            continue
        if fenced:
            continue
        if OLD_TERM.search(CODE.sub("", line)):
            found.append((number, "ラダー図: say シーケンス図 in Japanese"))
    return found


def main():
    problems = 0
    for path in tracked(sys.argv[1:]):
        with open(path, encoding="utf-8") as f:
            text = f.read()
        for number, problem in findings(text):
            print(f"{path}:{number}: {problem}")
            problems += 1
    print(f"{problems} problems in the Japanese text")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
