import contextlib
import io
import os
import pathlib
import sys
import tempfile
import unittest
import unittest.mock

import check_wording

ROOT = pathlib.Path(__file__).resolve().parent.parent


def problems(text):
    return [problem for _, problem in check_wording.findings(text)]


class FindsTheReplacedTerms(unittest.TestCase):
    def test_a_word_that_is_wrong_in_every_sense_names_the_term_to_write(self):
        for text, term in [
            ("Docker の資源を片付けます。\n", "リソース"),
            ("道具の一覧に追加します。\n", "ツール"),
            ("Kubernetes の制御面です。\n", "コントロールプレーン"),
            ("私的なサブネットを作りません。\n", "プライベートサブネット"),
            ("公開サブネットだけのネットワークです。\n", "パブリックサブネット"),
            ("プロバイダーを作り物に置き換えます。\n", "モック"),
            ("Compose の上書きのファイルを重ねます。\n", "オーバーライド用のファイル"),
        ]:
            with self.subTest(text=text):
                self.assertEqual(len(problems(text)), 1)
                self.assertIn(term, problems(text)[0])

    def test_each_form_of_kobamu_but_not_kyohi(self):
        for text in ["広い範囲は拒みます。\n", "接続が拒まれました。\n", "要求を拒んでから閉じます。\n"]:
            with self.subTest(text=text):
                self.assertEqual(len(problems(text)), 1)
                self.assertIn("拒否する", problems(text)[0])
        self.assertEqual(problems("広い範囲は拒否します。\n"), [])

    def test_the_reader_is_not_addressed(self):
        self.assertEqual(len(problems("適用するかどうかは、あなたが決めます。\n")), 1)
        self.assertEqual(problems("適用するかどうかは、自分で判断します。\n"), [])

    def test_an_alternative_in_brackets_reads_matawa(self):
        self.assertEqual(len(problems("プロバイダー `aws`（か `azure`）を選びます。\n")), 1)
        self.assertEqual(problems("プロバイダー `aws`（または `azure`）を選びます。\n"), [])
        self.assertEqual(problems("両方の条件（かつ、その順序）を満たします。\n"), [])

    def test_the_line_of_a_finding(self):
        self.assertEqual([n for n, _ in check_wording.findings("一行目です。\n\nDocker の資源です。\n")], [3])


class LeavesWhatIsNotUsed(unittest.TestCase):
    def test_a_word_in_brackets_is_named(self):
        self.assertEqual(problems("「資源」ではなくリソースと書きます。「（か X）」は「（または X）」にします。\n"), [])
        self.assertEqual(len(problems("「OpenTofu が資源を作ります」は直します。\n")), 1)

    def test_code(self):
        self.assertEqual(problems("`資源` の数を数えます。\n"), [])
        self.assertEqual(problems("```text\nDocker の資源\n- [a](b)。説明\n```\n"), [])

    def test_a_word_whose_sense_tells_is_left_to_the_writer(self):
        for text in [
            "スクリプトを流します。\n",
            "網が音声を流します。\n",
            "S-CSCF が登録を保存先に置きます。\n",
            "3600 秒に 161 秒を足した値です。\n",
            "TS 24.229 が挙げる方法です。\n",
            "私的な利用者が自分のために使います。\n",
        ]:
            with self.subTest(text=text):
                self.assertEqual(problems(text), [])


class FindsAListLabelThatEndsTheSentence(unittest.TestCase):
    def test_a_link_bold_text_or_code_followed_by_maru(self):
        for text in [
            "- [docs/glossary.md](docs/glossary.md)。略語の一覧。\n",
            "- **無線接続**。端末が基地局とつながります。\n",
            "- `Public-Identity`。\n",
            "1. [手順書](guide.md)。最初に読みます。\n",
            "  * **ラベル**。説明です。\n",
        ]:
            with self.subTest(text=text):
                self.assertEqual(len(problems(text)), 1)
                self.assertIn("colon", problems(text)[0])

    def test_a_label_with_a_colon_or_a_sentence_that_ends_in_bold(self):
        for text in [
            "- [docs/glossary.md](docs/glossary.md): 略語の一覧\n",
            "- **HSS は会議の URI を 1 つの PSI ユーザーとして持ちます。** 理由は次のとおりです。\n",
            "- 詳しくは [手順書](guide.md)。\n",
            "[手順書](guide.md)。段落の中のリンクです。\n",
        ]:
            with self.subTest(text=text):
                self.assertEqual(problems(text), [])


class TheDocumentsItReads(unittest.TestCase):
    def test_each_entry_of_cleaned_names_a_tracked_document(self):
        # An entry with a typo would leave its document unread.
        cwd = os.getcwd()
        os.chdir(ROOT)
        try:
            for entry in check_wording.CLEANED:
                with self.subTest(entry=entry), unittest.mock.patch.object(check_wording, "CLEANED", (entry,)):
                    self.assertNotEqual(check_wording.cleaned(), [])
        finally:
            os.chdir(cwd)

    def test_it_fails_on_a_finding_and_passes_without_one(self):
        with tempfile.TemporaryDirectory() as directory:
            wrong = os.path.join(directory, "wrong.md")
            right = os.path.join(directory, "right.md")
            pathlib.Path(wrong).write_text("Docker の資源を片付けます。\n", encoding="utf-8")
            pathlib.Path(right).write_text("Docker のリソースを片付けます。\n", encoding="utf-8")
            for path, code in [(wrong, 1), (right, 0)]:
                with self.subTest(path=path), contextlib.redirect_stdout(io.StringIO()) as out:
                    argv, sys.argv = sys.argv, ["check_wording.py", path]
                    try:
                        self.assertEqual(check_wording.main(), code)
                    finally:
                        sys.argv = argv
                if code:
                    self.assertIn(f"{wrong}:1: 資源: write リソース", out.getvalue())


if __name__ == "__main__":
    unittest.main()
