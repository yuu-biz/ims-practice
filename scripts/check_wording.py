#!/usr/bin/env python3
"""Check Japanese documents for words that replace established terms.

The Japanese text uses the technical terms that a reader meets in the
field: リソース, not 資源; ツール, not 道具. This script lists what needs
no judgment of sense to find:

- a word that is wrong in every sense, with the term to write instead;
- あなた, since the documents do not address the reader;
- 「（か 」, which reads 「（または 」;
- a list item whose leading bold text, link or code is followed by 「。」,
  where a label takes a colon.

A word in brackets as a word, 「資源」, is named rather than used, and
passes, as do code spans and fenced code. Words such as 流す, whose
sense tells whether they are wrong, are left to the writer.

Only the tracked documents that CLEANED names are read by default, so
that a document whose text was not reworded yet does not fail. A path
joins CLEANED in the commit that rewords its document.

Usage: check_wording.py [path ...]   (default: the paths in CLEANED)
"""
import re
import subprocess
import sys

# The documents whose Japanese text was reworded under these rules, each
# a regular expression that the whole path matches, so that a directory
# can join with one line.
CLEANED = (
    r"AGENTS\.md",
    r"CONTRIBUTING\.md",
    r"docs/[a-z-]+\.md",
    r".*\.ja\.md",
    r"slides/decks/ja/.*\.md",
    # The table that maps the old decks quotes them word for word, so it
    # stays out.
    r"docs/(book/ja|guide/ja|background|design)/(?!book-mig).*\.md",
)

# A match right after 「 names the word: 「資源」 or 「（か X）」.
NAMED = r"(?<!「)"
REPLACED = [
    (re.compile(NAMED + pattern), term, advice)
    for pattern, term, advice in [
        (r"資源", "資源", "write リソース"),
        (r"道具", "道具", "write ツール"),
        (r"制御面", "制御面", "write コントロールプレーン"),
        (r"私的な?サブネット", "私的なサブネット", "write プライベートサブネット"),
        (r"公開サブネット", "公開サブネット", "write パブリックサブネット"),
        # 拒む in each of its forms; 拒否 and 拒絶 are other words.
        (r"拒[まみむめもん]", "拒む", "write 拒否する"),
        (r"作り物", "作り物", "write モック"),
        (r"上書きのファイル", "上書きのファイル", "write オーバーライド用のファイル"),
        (r"あなた", "あなた", "drop the subject, or write 自分で or 利用者"),
        (r"（か ", "（か", "write （または"),
    ]
]
CODE = re.compile(r"`[^`]*`")
LABEL = re.compile(r"^\s*(?:[-*+]|\d+[.)])\s+(?:\*\*[^*]+\*\*|\[[^\]]*\]\([^)]*\)|`[^`]+`)。")


def cleaned():
    """The tracked paths that CLEANED names."""
    out = subprocess.run(["git", "ls-files", "-z"], capture_output=True, text=True, check=True).stdout
    return [p for p in out.rstrip("\0").split("\0") if any(re.fullmatch(c, p) for c in CLEANED)]


def findings(text):
    """The line numbers and the problems of one file."""
    found = []
    fenced = False
    for number, line in enumerate(text.splitlines(), 1):
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
            continue
        if fenced:
            continue
        if LABEL.match(line):
            found.append((number, "a list label followed by 。: write a colon after the label"))
        prose = CODE.sub("", line)
        for pattern, term, advice in REPLACED:
            if pattern.search(prose):
                found.append((number, f"{term}: {advice}"))
    return found


def main():
    problems = 0
    for path in sys.argv[1:] or cleaned():
        with open(path, encoding="utf-8") as f:
            text = f.read()
        for number, problem in findings(text):
            print(f"{path}:{number}: {problem}")
            problems += 1
    print(f"{problems} replaced terms in the Japanese text")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
