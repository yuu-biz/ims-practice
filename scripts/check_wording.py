#!/usr/bin/env python3
"""Check Japanese documents for words that replace established terms.

The Japanese text uses the technical terms that a reader meets in the
field: リソース, not 資源; ツール, not 道具. This script lists what needs
no judgment of sense to find:

- a word that is wrong in every sense, with the term to write instead;
- a wordy phrase with a shorter form, such as することができ for できる;
- a word that leaves its sense to the reader, such as 適切に, where the
  text names the value, the condition or the object;
- あなた, since the documents do not address the reader;
- 「(か 」, which reads 「(または 」, with brackets of either width;
- a list item whose leading bold text, link or code is followed by 「。」,
  where a label takes a colon.

A word in brackets as a word, 「資源」, is named rather than used, and
passes, as do code spans and fenced code. Words such as 流す, whose
sense tells whether they are wrong, are left to the writer.

The forms of を行う are listed too, but they do not fail: a noun made
into a verb reads worse in some places (AKA を行う), so the writer
decides each one.

Only the tracked documents that CLEANED names are read by default, so
that a document whose text was not reworded yet does not fail. A path
joins CLEANED in the commit that rewords its document.

The documents that TERMS_CLEANED names are read for TERMS too: an
everyday word that stands for a term of the specifications, such as
手放す for 解放する, and full-width parentheses. Only words that were
wrong at every place they stood are there. A word such as 断る, whose
sense tells, is left to the writer. A document joins TERMS_CLEANED in
the commit that rewords it.

Usage: check_wording.py [path ...]   (default: the paths in CLEANED)
"""
import re
import subprocess
import sys

GLOSSARY = "docs/glossary.md"

# The documents that keep to TERMS as well, each a regular expression
# as in CLEANED.
TERMS_CLEANED = (
    r"docs/guide/ja/.*\.md",
    r"docs/glossary\.md",
    r"README\.ja\.md",
)

# The documents whose Japanese text was reworded under these rules, each
# a regular expression that the whole path matches, so that a directory
# can join with one line.
CLEANED = (
    r"AGENTS\.md",
    r"CONTRIBUTING\.md",
    r"docs/[a-z-]+\.md",
    r".*\.ja\.md",
    r"slides/decks/ja/.*\.md",
    r"docs/(guide/ja|background|design)/.*\.md",
)

# A match right after 「 names the word: 「資源」 or 「(か X)」.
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
        (r"することができ", "することができ", "write できる"),
        (r"において", "において", "write で"),
        (r"に関して", "に関して", "write について"),
        (r"適切[にな]", "適切", "write the value, the condition or the object"),
        (r"(?:様々|さまざま)", "さまざま", "write what differs"),
        (r"柔軟に", "柔軟に", "write what can change"),
        (r"しっかり", "しっかり", "write the condition"),
        (r"効果的に", "効果的に", "write the effect"),
        (r"あなた", "あなた", "drop the subject, or write 自分で or 利用者"),
        (r"[（(]か ", "(か", "write (または"),
    ]
]
# Listed for the writer to decide; they do not fail.
REPORTED = [
    (re.compile(NAMED + r"を行[うっい]"), "を行う", "end with the verb (登録し), unless the noun reads better"),
]
TERMS = [
    (re.compile(NAMED + pattern), term, advice)
    for pattern, term, advice in [
        (r"手放[さしすせそ]", "手放す", "write 解放する or 破棄する"),
        (r"局所的な(?:方針|ポリシー)", "局所的な方針", "write ローカルポリシー"),
        # 問い合わせ直す is another word.
        (r"(?<!問い)合わせ直", "合わせ直す", "write 再同期する"),
        (r"信頼の(?:範囲|ドメイン)", "信頼の範囲", "write 信頼ドメイン"),
        (r"自分を(?:入れ|書き込)", "自分を入れる", "write 自分の URI を入れる"),
        (r"起動し直", "起動し直す", "write 再起動する"),
        (r"見張", "見張る", "write 監視する"),
        (r"故障の監視", "故障の監視", "write 障害監視"),
        (r"静かな雑音", "静かな雑音", "write コンフォートノイズ"),
        (r"待たされ(?:る|た|ている)(?:通話|呼|着信)", "待たされる通話", "write 割込通話"),
        (r"[（）]", "a full-width parenthesis", "write ( or ), with a space outside unless punctuation is there"),
    ]
]
CODE = re.compile(r"`[^`]*`")
LABEL = re.compile(r"^\s*(?:[-*+]|\d+[.)])\s+(?:\*\*[^*]+\*\*|\[[^\]]*\]\([^)]*\)|`[^`]+`)。")


def cleaned():
    """The tracked paths that CLEANED names."""
    out = subprocess.run(["git", "ls-files", "-z"], capture_output=True, text=True, check=True).stdout
    return [p for p in out.rstrip("\0").split("\0") if any(re.fullmatch(c, p) for c in CLEANED)]


def lines(text):
    """The line numbers and the lines of one file, without fenced code."""
    fenced = False
    for number, line in enumerate(text.splitlines(), 1):
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
            continue
        if not fenced:
            yield number, line


def matches(text, words):
    """The line numbers and the advice for each of words found in prose."""
    return [
        (number, f"{term}: {advice}")
        for number, line in lines(text)
        for pattern, term, advice in words
        if pattern.search(CODE.sub("", line))
    ]


def findings(text):
    """The line numbers and the problems of one file."""
    labels = [(number, "a list label followed by 。: write a colon after the label") for number, line in lines(text) if LABEL.match(line)]
    return sorted(labels + matches(text, REPLACED), key=lambda found: found[0])


def terms(path, text):
    """The line numbers and the problems of one file that TERMS_CLEANED names."""
    if not any(re.fullmatch(c, path) for c in TERMS_CLEANED):
        return []
    if path == GLOSSARY:
        # A row holds the English text too; the Japanese one is last.
        text = "\n".join(line.rsplit(" | ", 1)[-1] for line in text.splitlines())
    return matches(text, TERMS)


def reports(text):
    """The line numbers and the phrases of one file that the writer decides."""
    return matches(text, REPORTED)


def main():
    problems = 0
    reported = 0
    for path in sys.argv[1:] or cleaned():
        with open(path, encoding="utf-8") as f:
            text = f.read()
        for number, problem in sorted(findings(text) + terms(path, text), key=lambda found: found[0]):
            print(f"{path}:{number}: {problem}")
            problems += 1
        for number, phrase in reports(text):
            print(f"{path}:{number}: (to decide) {phrase}")
            reported += 1
    print(f"{problems} replaced terms in the Japanese text")
    print(f"{reported} phrases for the writer to decide, which do not fail")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
