"""채점이 맞는지 보는 시험. 이 폴더에서 python -m unittest 로 돈다(numpy 와 scipy 가 있어야 한다)."""
import unittest

import der
import ko_text as k
import ocr_run
import ocr_score
import ocr_specs
import sentences


class Korean(unittest.TestCase):
    def test_numbers(self):
        for s, n in [("이천십칠", 2017), ("삼십", 30), ("3만 5천", 35000), ("십이만", 120000), ("35,000", 35000), ("백오", 105)]:
            self.assertEqual(k.parse_number(s), n, s)

    def test_both_spellings_are_equal(self):
        for a, b in [("삼월 십오일 오후 두 시 반", "3월 15일 오후 2시 반"), ("열한 시 이십 분", "11시 20분"), ("시월 삼일", "10월 3일"),
                     ("스무 명", "20명"), ("삼만 오천 원", "35,000원"), ("이천이십칠 년", "2027년"), ("열두 시간", "12시간")]:
            self.assertEqual(k.normalize(a, False), k.normalize(b, False), a)

    def test_leaves_words_alone(self):
        for s in ("사이가 좋다", "일이 많다", "이사 오는 날", "네가 말했다", "세상", "만나서 반가워"):
            self.assertEqual(k.digitize(s), s)

    def test_entities(self):
        self.assertEqual(k.entities("3월 15일 화요일 오후 2시 30분에 3명"), {"d:3/15", "k:화요일", "t:14:30", "n:3명"})
        self.assertEqual(k.entities("2027.03.15(월) 14:30 ~ 15:00"), {"d:3/15", "t:14:30", "t:15:00"})
        self.assertEqual(k.entities("3/15(월) PM 2:30 12,000원"), {"d:3/15", "t:14:30", "w:12000"})
        self.assertEqual(k.entities("두 시간 뒤"), {"n:2시간"})
        self.assertEqual(k.entities("밤 12시"), {"t:0:00"})
        self.assertEqual(k.entities("02-0000-1234"), {"p:0200001234"})

    def test_wrong_time_is_not_equal(self):
        self.assertFalse(k.entities("오후 두 시") & k.entities("오후 세 시"))
        self.assertFalse(k.entities("오후 두 시") & k.entities("오전 두 시"))

    def test_date_sentences_read_back(self):
        """읽는 글(TTS 에 넣는 것)과 적는 글(정답)에서 뽑은 날짜·시각이 같아야 채점이 공평하다."""
        rows = sentences.date_sentences(100)
        self.assertEqual(len({r["ref"] for r in rows}), 100)
        for r in rows:
            self.assertEqual(k.entities(r["say"]), k.entities(r["ref"]), r)
            self.assertEqual(k.normalize(r["say"], False), k.normalize(r["ref"], False))
            self.assertGreaterEqual(len(k.entities(r["ref"])), 2, r)

    def test_distances(self):
        self.assertEqual(k.edit_distance("가나다", "가다"), 1)
        self.assertEqual(k.substring_distance("나다", "가나다라"), 0)
        self.assertEqual(k.substring_distance("나마", "가나다라"), 1)


class Diarization(unittest.TestCase):
    REF = [(0, 5, "a"), (5, 10, "b")]

    def test_der(self):
        self.assertAlmostEqual(der.score(self.REF, [(0, 5, 1), (5, 10, 2)], 0)["der"], 0)
        self.assertAlmostEqual(der.score(self.REF, [(0, 10, 1)], 0)["confusion"], 0.5)
        self.assertAlmostEqual(der.score(self.REF, [(0, 5, 1)], 0)["miss"], 0.5)
        self.assertAlmostEqual(der.score(self.REF, [(0, 5, 1), (5, 10, 2), (0, 5, 3)], 0)["false_alarm"], 0.5)
        self.assertAlmostEqual(der.score(self.REF, [(0, 5.2, 1), (5.2, 10, 2)], 0.25)["der"], 0)
        self.assertAlmostEqual(der.score(self.REF, [], 0)["der"], 1)

    def test_overlap_counts_both(self):
        self.assertAlmostEqual(der.score([(0, 10, "a"), (0, 10, "b")], [(0, 10, 1)], 0)["der"], 0.5)


class Ocr(unittest.TestCase):
    PAIRS = [["3/15(월)", "치과 예약"], ["3/16(화)", "팀 회의"]]

    def item(self, layout):
        return {"kind": "timetable", "lines": [x for p in self.PAIRS for x in p], "pairs": self.PAIRS, "layout": layout}

    def test_box_rows(self):
        def lines(*rows):
            return {"lines": [{"text": t, "box": [x, y, 0.2, 0.05]} for t, x, y in rows]}
        good = lines(("3/15(월)", 0, .1), ("치과 예약", .5, .1), ("3/16(화)", 0, .3), ("팀 회의", .5, .31))
        s = ocr_score.score(self.item("row"), good)
        self.assertEqual((s["pairs_ok"], s["line_ok"], s["char_errors"], s["date_ok"]), (2, 4, 0, 2))
        swapped = lines(("3/15(월)", 0, .1), ("치과 예약", .5, .3), ("3/16(화)", 0, .3), ("팀 회의", .5, .1))
        self.assertEqual(ocr_score.score(self.item("row"), swapped)["pairs_ok"], 0)

    def test_tilted_paper(self):
        """오른쪽으로 갈수록 0.3만큼 내려가는 종이. 기울기를 되돌려야 짝이 맞는다."""
        rows = [("3/15(월)", 0, .1), ("치과 예약", .8, .1), ("3/16(화)", 0, .3), ("팀 회의", .8, .3)]
        out = {"lines": [{"text": t, "slope": .3, "box": [x, y + .3 * x, .1, .05]} for t, x, y in rows]}
        s = ocr_score.score(self.item("row"), out)
        self.assertEqual((s["pairs_ok"], s["pairs_level_ok"]), (1, 2))

    def test_text_tables(self):
        row = {"text": "| 3/15(월) | 치과 예약 |\n|---|---|\n| 3/16(화) | 팀 회의 |"}
        col = {"text": "<table>\n<tr><td>3/15(월)</td><td>3/16(화)</td></tr>\n<tr><td>치과 예약</td><td>팀 회의</td></tr>\n</table>"}
        self.assertEqual(ocr_score.score(self.item("row"), row)["pairs_ok"], 2)
        self.assertEqual(ocr_score.score(self.item("col"), col)["pairs_ok"], 2)
        self.assertEqual(ocr_score.score(self.item("col"), {"text": "3/15(월) 3/16(화)\n치과 예약 팀 회의"})["pairs_ok"], 0)
        self.assertEqual(ocr_score.score(self.item("row"), {"text": "3/15(월)\n3/16(화)\n치과 예약\n팀 회의"})["pairs_ok"], 1)

    def test_spotting(self):
        got = ocr_run.spots("팀 회의" + "".join(f"<|LOC_{n}|>" for n in (100, 200, 300, 220, 300, 260, 100, 240)) + "\n</s>")["lines"]
        self.assertEqual(got, [{"text": "팀 회의", "slope": 0.1, "box": [0.1, 0.2, 0.2, 0.06]}])
        self.assertEqual(ocr_run.spots("팀 회의</s>"), {"text": "팀 회의"})

    def test_photo_specs(self):
        items = ocr_specs.build(100)
        self.assertEqual(len(items), 100)
        for it in items:
            perfect = {"text": "\n".join(it["lines"])}
            s = ocr_score.score(it, perfect)
            self.assertEqual((s["char_errors"], s["line_ok"], s["when_all_ok"]), (0, s["lines"], 1), it["id"])
            self.assertGreater(s["date"] + s["time"], 0)


if __name__ == "__main__":
    unittest.main()
