"""SRT / VTT / JSON caption files and the features math (python -m unittest)."""
import json
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from app.services import captions, features  # noqa: E402


def W(word, start, end):
    return {"word": word, "start": start, "end": end}


WORDS = [W("Why", 0.2, 0.4), W("does", 0.45, 0.6), W("nobody", 0.65, 1.0), W("talk", 1.05, 1.3),
         W("about", 1.35, 1.6), W("this?", 1.65, 2.0), W("Because", 3.2, 3.6), W("it's", 3.65, 3.8),
         W("hard{\\b1}", 3.85, 4.1), W("to", 4.15, 4.25), W("explain", 4.3, 4.7), W("properly.", 4.75, 5.3)]


class Cues(unittest.TestCase):
    def test_breaks_and_limits(self):
        cues = captions.build_cues(WORDS, duration=6.0)
        self.assertEqual(cues[0]["text"], "Why does nobody talk about this?")   # sentence end
        for c in cues:
            self.assertLessEqual(len(c["lines"]), captions.MAX_LINES)
            for line in c["lines"]:
                self.assertLessEqual(len(line), captions.LINE_CHARS + 12)      # single long words may overflow
            self.assertLessEqual(c["end"] - c["start"], captions.MAX_CUE_S + captions.LINGER_S + 0.01)
        for a, b in zip(cues, cues[1:]):
            self.assertLessEqual(a["end"], b["start"])                          # no overlap
        self.assertNotIn("{", " ".join(c["text"] for c in cues))                 # ASS tags stripped
        self.assertLessEqual(cues[-1]["end"], 6.0)

    def test_srt_vtt(self):
        cues = captions.build_cues(WORDS, duration=6.0)
        srt = captions.to_srt(cues)
        self.assertTrue(srt.startswith("1\n00:00:00,200 --> 00:00:02,"))
        self.assertIn("\n\n2\n", srt)
        vtt = captions.to_vtt(cues, line_pct=70)
        self.assertTrue(vtt.startswith("WEBVTT\n"))
        self.assertIn("00:00:00.200 --> ", vtt)
        self.assertIn("line:70%", vtt)
        data = json.loads(captions.to_json(WORDS, cues, duration=6.0))
        self.assertEqual(len(data["words"]), len(WORDS))
        self.assertEqual(data["cues"][0]["words"], [0, 1, 2, 3, 4, 5])

    def test_wrap_and_emoji(self):
        self.assertEqual(captions.wrap("short line"), ["short line"])
        lines = captions.wrap("this is a much longer caption line here")
        self.assertEqual(len(lines), 2)
        self.assertEqual(captions.strip_emoji("Fire 🔥🔥 now 👍🏽!"), "Fire now !")
        self.assertEqual(captions.fold("Γιατί ΠΟΤΈ;"), "γιατι ποτε;")


class Features(unittest.TestCase):
    def test_word_features(self):
        f = features.word_features(WORDS, 6.0, next_source_gap=1.0, speech_sec=3.5)
        self.assertEqual(f["first_word_sec"], 0.2)
        self.assertEqual(f["hook_words"], 6)
        self.assertEqual(f["hook_text"], "Why does nobody talk about this?")
        self.assertAlmostEqual(f["words_per_sec"], 12 / 6.0, places=3)
        self.assertAlmostEqual(f["words_per_sec_hook"], 6 / 3.0, places=3)
        self.assertTrue(f["ends_on_sentence"])
        self.assertAlmostEqual(f["end_gap_sec"], 0.7, places=3)
        self.assertTrue(f["question_or_claim_in_hook"])
        self.assertIn("question_mark", f["hook_signals"])
        self.assertAlmostEqual(f["longest_gap_sec"], 1.2, places=3)
        spoken = sum(w["end"] - w["start"] for w in WORDS)
        self.assertAlmostEqual(f["caption_coverage"], round(min(1, spoken / 3.5), 3), places=3)
        self.assertEqual(features.word_features(WORDS, 6.0, captioned=False)["caption_coverage"], 0.0)

    def test_ending_rules(self):
        ws = WORDS[:-1] + [W("and", 4.75, 5.0)]
        self.assertFalse(features.word_features(ws, 6.0, next_source_gap=2.0)["ends_on_sentence"])
        ws = WORDS[:-1] + [W("properly", 4.75, 5.3)]
        self.assertTrue(features.word_features(ws, 6.0, next_source_gap=0.9)["ends_on_sentence"])
        self.assertFalse(features.word_features(ws, 6.0, next_source_gap=0.1)["ends_on_sentence"])

    def test_greek_hook(self):
        self.assertTrue(features.hook_signals("Γιατί κανείς δεν το λέει;"))
        self.assertTrue(features.hook_signals("Αυτό είναι το μεγαλύτερο λάθος"))
        self.assertEqual(features.hook_signals("Καλημέρα σε όλους"), [])

    def test_ffmpeg_report(self):
        lines = []
        for k in range(1, 101):                        # 10 s of 100 ms frames
            t = k / 10
            m = -30.0 if 4 <= t < 6 else -20.0 if t >= 0.4 else -120.7
            if 6 <= t < 6.5:
                m = -15.0
            lines.append(f"[Parsed_ebur128_0 @ 0x1] t: {t:.4f}  TARGET:-23 LUFS    M:{m:6.1f} S:-20.0     I: -21.0 LUFS")
        text = "\n".join(lines) + """
[silencedetect @ 0x2] silence_start: 4.0
[silencedetect @ 0x2] silence_end: 5.5 | silence_duration: 1.5
[silencedetect @ 0x2] silence_start: 9.2
[Parsed_showinfo_2 @ 0x3] n:   0 pts:  123 pts_time:3.2 duration: 1
[Parsed_showinfo_2 @ 0x3] n:   1 pts:  456 pts_time:7.9 duration: 1
  Integrated loudness:
    I:         -18.5 LUFS
"""
        r = features.parse_ffmpeg_report(text, 10.0)
        self.assertEqual(r["loudness_lufs"], -18.5)
        self.assertAlmostEqual(r["silence_ratio"], (1.5 + 0.8) / 10, places=3)
        self.assertAlmostEqual(r["longest_silence_sec"], 1.5, places=3)
        self.assertEqual(r["scene_cuts"], 2)
        self.assertAlmostEqual(r["cuts_per_10s"], 2.0, places=3)
        self.assertGreater(r["loudness_peak_lu"], 0.5)
        self.assertGreater(r["loudness_peak_ratio"], 1.0)

    def test_loop_hint(self):
        self.assertEqual(features.loop_hint(0.5, None), 0.5)
        self.assertAlmostEqual(features.loop_hint(0.0, 1.0), 0.6, places=3)
        self.assertAlmostEqual(features.loop_hint(1.0, 0.7), 0.4, places=3)


if __name__ == "__main__":
    unittest.main()
