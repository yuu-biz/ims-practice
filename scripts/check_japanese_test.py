import unittest

import check_japanese


class FindsTheRules(unittest.TestCase):
    def test_a_heading_can_explain_a_condition(self):
        self.assertEqual(check_japanese.findings("## 488 が届く。アンサーは成立済みか\n"), [])

    def test_the_old_name_of_a_sequence_diagram(self):
        self.assertEqual(len(check_japanese.findings("手順書のラダー図を見ます。\n")), 1)
        self.assertEqual(check_japanese.findings("手順書のシーケンス図を見ます。`ladder` の行。\n"), [])
        self.assertEqual(check_japanese.findings("「ラダー図」とは呼びません。\n"), [])

    def test_a_control_character_left_for_a_code_span(self):
        self.assertEqual(len(check_japanese.findings("P-Served-User に \x000\x01 を入れます。\n")), 1)
        self.assertEqual(len(check_japanese.findings("```\n\x000\x01\n```\n")), 1)
        self.assertEqual(check_japanese.findings("表\tの中のタブ。\n"), [])


if __name__ == "__main__":
    unittest.main()
