"""Cut snapping, de-duplication and replay-peak overlap (python -m unittest)."""
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from app.services import cuts  # noqa: E402


def W(word, start, end):
    return {"word": word, "start": start, "end": end}


# "Hello there. This is a test of cuts. And it works well."  with pauses
WORDS = [
    W("Hello", 1.00, 1.30), W("there.", 1.35, 1.80),
    W("This", 2.60, 2.80), W("is", 2.85, 2.95), W("a", 3.00, 3.05), W("test", 3.10, 3.50),
    W("of", 3.55, 3.65), W("cuts.", 3.70, 4.20),
    W("And", 5.00, 5.20), W("it", 5.25, 5.35), W("works", 5.40, 5.80), W("well.", 5.85, 6.30),
    W("Next", 6.40, 6.70), W("sentence", 6.75, 7.30), W("here.", 7.35, 7.80),
]


class RefineBounds(unittest.TestCase):
    def test_never_mid_word_and_air(self):
        # window starts inside "This" and ends inside "works"
        a, b, why = cuts.refine_bounds(WORDS, 2.70, 5.60, sentence=False)
        self.assertLessEqual(a, 2.60)                        # "This" kept whole
        self.assertGreater(a, 1.80)                          # not into "there."
        self.assertAlmostEqual(2.60 - a, 0.25, places=3)     # lead air
        self.assertGreaterEqual(b, 5.80)                     # "works" kept whole (its middle is inside)
        self.assertLess(b, 5.85)                             # never the next word's onset
        self.assertIn("tight_gap_after_last_word", why["end"])

    def test_sentence_edges(self):
        # starts on the tail of a sentence ("is a test") and stops mid-sentence ("And it")
        a, b, why = cuts.refine_bounds(WORDS, 2.84, 5.30)
        self.assertAlmostEqual(a, 2.60 - 0.25, places=3)     # back to "This"
        self.assertIn("moved_back_to_sentence_start", why["start"])
        self.assertGreaterEqual(b, 6.30)                     # forward to "well."
        self.assertIn("extended_to_sentence_end", why["end"])
        self.assertTrue(why["ends_on_sentence"])

    def test_dead_air_at_start_is_trimmed(self):
        a, b, why = cuts.refine_bounds(WORDS, 4.30, 6.35)
        self.assertLessEqual(5.00 - a, cuts.MAX_LEAD)        # first word within 0.6 s
        self.assertIn("dead_air_trimmed", why["start"])
        self.assertEqual(why["first_word"]["text"], "And")

    def test_tail_air_bounded(self):
        a, b, why = cuts.refine_bounds(WORDS, 2.5, 4.3)
        self.assertAlmostEqual(b - 4.20, cuts.TAIL_AIR, places=3)
        self.assertGreaterEqual(b - 4.20, cuts.MIN_AIR)
        self.assertLessEqual(b - 4.20, cuts.MAX_AIR)

    def test_idempotent(self):
        for a0, b0 in ((2.70, 5.60), (2.84, 5.30), (4.30, 6.35), (0.0, 8.0), (1.2, 3.3)):
            for sentence in (True, False):
                a1, b1, _ = cuts.refine_bounds(WORDS, a0, b0, sentence=sentence)
                a2, b2, _ = cuts.refine_bounds(WORDS, a1, b1, sentence=sentence)
                self.assertEqual((a1, b1), (a2, b2), (a0, b0, sentence))

    def test_no_words(self):
        self.assertEqual(cuts.refine_bounds([], 3.0, 9.0)[:2], (3.0, 9.0))
        self.assertEqual(cuts.refine_bounds(WORDS, 20.0, 30.0)[:2], (20.0, 30.0))

    def test_length_limits_respected(self):
        # extending to the sentence end would break max_dur: keep word edges
        a, b, why = cuts.refine_bounds(WORDS, 2.84, 5.30, max_dur=2.5)
        self.assertLess(b - a, 3.2)
        self.assertIn("length_limit_kept_planned_end", why["end"])

    def test_greek_dangling_word(self):
        ws = [W("Πήγα", 0.5, 0.9), W("στο", 0.95, 1.1), W("σπίτι", 1.9, 2.3), W("και", 2.35, 2.5),
              W("έφαγα.", 3.4, 3.9)]
        # "και" before a long pause cannot end a sentence: extend to "έφαγα."
        a, b, why = cuts.refine_bounds(ws, 0.4, 2.6)
        self.assertGreaterEqual(b, 3.9)


class Dedupe(unittest.TestCase):
    def test_keeps_higher_score(self):
        items = [{"id": 1, "start": 10, "end": 40, "score": 60},
                 {"id": 2, "start": 30, "end": 70, "score": 80},
                 {"id": 3, "start": 70.5, "end": 90, "score": 50},     # touches #2 by < 1 s: kept
                 {"id": 4, "start": 100, "end": 120, "score": 10}]
        kept, dropped = cuts.dedupe(items)
        self.assertEqual([x["id"] for x in kept], [2, 3, 4])
        self.assertEqual([x["id"] for x in dropped], [1])

    def test_tie_keeps_first(self):
        kept, dropped = cuts.dedupe([{"start": 0, "end": 10, "score": 5}, {"start": 2, "end": 12, "score": 5}])
        self.assertEqual(kept[0]["start"], 0)
        self.assertEqual(len(dropped), 1)


class Replay(unittest.TestCase):
    def test_overlap(self):
        share, hit = cuts.replay_overlap((100, 130), [120, 300])
        self.assertEqual(share, 1.0)
        self.assertEqual(hit, [120.0])
        share, hit = cuts.replay_overlap((100, 125), [130])            # zone 122.5-137.5
        self.assertAlmostEqual(share, 2.5 / 15, places=3)
        self.assertEqual(cuts.replay_overlap((0, 10), []), (0.0, []))


if __name__ == "__main__":
    unittest.main()
