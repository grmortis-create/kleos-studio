"""Edit validation, cut math, time map and crop segments (python -m unittest)."""
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from app.services import editor  # noqa: E402
from app.services.editor import EditError  # noqa: E402


def words():
    out, t = [], 10.0
    text = "So um this is the first point. Then uh we talk about the second one. Finally the end.".split()
    for i, w in enumerate(text):
        dur = 0.3
        gap = 1.5 if w in ("point.", "one.") else 0.1
        out.append({"i": i, "word": w, "start": round(t, 3), "end": round(t + dur, 3)})
        t += dur + gap
    return out


W, H = 1920, 1080
CTX = {"duration": 120.0, "width": W, "height": H, "words": words(), "presets": ["pop", "boxed"],
       "default_split": editor.default_split(W, H)}


def base():
    st = editor.default_state({"start_sec": 9.5, "end_sec": 22.0, "title": "A title", "options": {"pacing": "natural"}})
    return st


def box916(x=0.3, y=0.0, h=1.0, t=12.0, ease="ease_in_out"):
    w = h * H * (9 / 16) / W
    return {"t": t, "x": x, "y": y, "w": w, "h": h, "ease": ease}


class Validation(unittest.TestCase):
    def err(self, edit, field):
        with self.assertRaises(EditError) as cm:
            editor.apply_edit(base(), edit, CTX)
        self.assertEqual(cm.exception.field, field, str(cm.exception))

    def test_unknown_field(self):
        self.err({"bogus": 1}, "bogus")

    def test_duration_limits(self):
        self.err({"start_sec": 10.0, "end_sec": 13.0}, "end_sec")
        with self.assertRaises(EditError) as cm:
            editor.apply_edit(base(), {"start_sec": 0.0, "end_sec": 200.0}, {**CTX, "duration": 400.0})
        self.assertEqual(cm.exception.field, "end_sec")
        self.err({"start_sec": "1"}, "start_sec")
        self.err({"start_sec": -1}, "start_sec")

    def test_crop_box_rules(self):
        self.err({"crop_keyframes": [{"t": 12, "x": 0.9, "y": 0, "w": 0.3164, "h": 1}]}, "crop_keyframes[0].w")
        self.err({"crop_keyframes": [{"t": 12, "x": 0.1, "y": 0, "w": 0.5, "h": 1}]}, "crop_keyframes[0].w")
        self.err({"crop_keyframes": [box916(h=0.1)]}, "crop_keyframes[0].h")
        self.err({"crop_keyframes": [box916(ease="bounce")]}, "crop_keyframes[0].ease")
        self.err({"crop_keyframes": [box916(t=12.0), box916(t=12.01)]}, "crop_keyframes[1].t")
        self.err({"crop_keyframes": []}, "crop_keyframes")
        self.err({"layout": "auto", "crop_keyframes": [box916()]}, "crop_keyframes")
        self.err({"split_keyframes": [[box916()]]}, "split_keyframes")

    def test_caption_rules(self):
        self.err({"captions": {"preset": "nope"}}, "captions.preset")
        self.err({"captions": {"scale": 3}}, "captions.scale")
        self.err({"captions": {"max_words_per_line": 6}}, "captions.max_words_per_line")
        self.err({"captions": {"highlight_color": "red"}}, "captions.highlight_color")
        self.err({"captions": {"word_edits": [{"i": 999, "text": "x"}]}}, "captions.word_edits[0].i")
        self.err({"captions": {"word_edits": [{"i": 2, "text": "x" * 41}]}}, "captions.word_edits[0].text")
        self.err({"captions": {"color": "#fff"}}, "captions.color")

    def test_text_limits(self):
        self.err({"title_card": {"text": "x" * 121}}, "title_card.text")
        self.err({"title_card": {"enabled": True, "text": ""}}, "title_card.text")
        self.err({"hook_text": {"enabled": True, "text": ""}}, "hook_text.text")
        self.err({"hook_text": {"enabled": True, "text": "Wait", "start_sec": 2, "end_sec": 2.1}}, "hook_text.end_sec")
        self.err({"speed": 2.0}, "speed")
        self.err({"tighten_silences": {"enabled": True, "max_pause_sec": 9}}, "tighten_silences.max_pause_sec")

    def test_cuts_rules(self):
        self.err({"cuts": [[12.0, 12.05]]}, "cuts[0].end")
        self.err({"cuts": [[12.0, 30.0]]}, "cuts[0].end")         # outside the window
        self.err({"cuts": [[9.6, 21.9]]}, "cuts")                 # leaves almost nothing
        self.err({"cut_words": [500]}, "cut_words[0]")

    def test_valid_edit(self):
        st = editor.apply_edit(base(), {
            "start_sec": 10.0, "end_sec": 20.0, "cuts": [[12.0, 13.0]], "speed": 1.25,
            "crop_keyframes": [box916(t=10.0), box916(x=0.5, h=0.8, t=15.0, ease="linear")],
            "captions": {"enabled": False, "preset": "boxed", "position": 0.7, "scale": 1.2,
                         "max_words_per_line": 2, "uppercase": False, "highlight_color": "#00ff88",
                         "emoji_free": True, "word_edits": [{"i": 3, "text": "THIS"}, {"i": 4, "text": ""}]},
            "title_card": {"enabled": True, "text": "  New   title "},
            "hook_text": {"enabled": True, "text": "Wait for it", "start_sec": 0, "end_sec": 2.5, "position": 0.25},
        }, CTX)
        self.assertEqual(st["layout"], "single")
        self.assertEqual(st["title_card"]["text"], "New title")
        self.assertEqual(st["captions"]["highlight_color"], "#00FF88")
        self.assertEqual(st["captions"]["word_edits"], {"3": "THIS", "4": ""})
        self.assertEqual([c["kind"] for c in st["cuts"]], ["user"])
        self.assertAlmostEqual(editor.output_duration(st), 9.0 / 1.25, places=3)
        # inherited: a later edit that only changes speed keeps crops and captions
        st2 = editor.apply_edit(st, {"speed": 1.0}, CTX)
        self.assertEqual(st2["crop_keyframes"], st["crop_keyframes"])
        self.assertEqual(st2["captions"], st["captions"])
        self.assertIn("speed 1x", editor.summary(st, st2))

    def test_split_defaults(self):
        st = editor.apply_edit(base(), {"layout": "split"}, CTX)
        self.assertEqual(len(st["split_keyframes"]), 2)
        for tr in st["split_keyframes"]:
            k = tr[0]
            self.assertAlmostEqual(k["w"] * W / (k["h"] * H), 1080 / 960, places=3)


class CutMath(unittest.TestCase):
    def test_fillers_and_silences(self):
        ws = words()
        st = editor.apply_edit(base(), {"remove_fillers": True, "tighten_silences": {"enabled": True,
                                                                                    "max_pause_sec": 0.7}}, CTX)
        kinds = [c["kind"] for c in st["cuts"]]
        self.assertEqual(kinds.count("filler"), 2)                  # "um", "uh"
        self.assertGreaterEqual(kinds.count("silence"), 2)          # the two 1.5 s pauses
        um = next(w for w in ws if w["word"] == "um")
        cut = next(c for c in st["cuts"] if c["kind"] == "filler")
        self.assertLessEqual(cut["start"], um["start"])
        self.assertGreaterEqual(cut["end"], um["end"])
        # no kept piece contains a filler
        for a, b in editor.keeps(st):
            for w in ws:
                if editor.is_filler(w["word"]):
                    self.assertFalse(a < w["start"] < b and a < w["end"] < b)
        # turning both off removes those cuts
        st2 = editor.apply_edit(st, {"remove_fillers": False, "tighten_silences": False}, CTX)
        self.assertEqual(st2["cuts"], [])

    def test_cut_words(self):
        st = editor.apply_edit(base(), {"cut_words": [3, 4]}, CTX)   # "is the"
        (cut,) = st["cuts"]
        ws = words()
        self.assertAlmostEqual(cut["start"], ws[3]["start"] - 0.01, places=3)
        self.assertAlmostEqual(cut["end"], ws[5]["start"] - 0.03, places=3)

    def test_time_map(self):
        tm = editor.TimeMap([(10.0, 12.0), (13.0, 20.0)], speed=1.0)
        self.assertAlmostEqual(tm.to_output(11.0), 1.0)
        self.assertIsNone(tm.to_output(12.5))
        self.assertAlmostEqual(tm.to_output_clamped(12.5), 2.0)
        self.assertAlmostEqual(tm.to_output(14.0), 3.0)
        self.assertAlmostEqual(tm.to_source(3.0), 14.0)
        self.assertAlmostEqual(tm.duration, 9.0)
        tm2 = editor.TimeMap([(10.0, 12.0), (13.0, 20.0)], speed=1.5)
        self.assertAlmostEqual(tm2.to_output(14.0), 2.0)
        self.assertAlmostEqual(tm2.to_source(2.0), 14.0)
        self.assertEqual(tm.table(), [[10.0, 12.0, 0.0], [13.0, 20.0, 2.0]])

    def test_output_words_follow_cuts_and_edits(self):
        st = editor.apply_edit(base(), {"cut_words": [2], "captions": {"word_edits": {"5": "FIRST", "6": ""}}}, CTX)
        ow = editor.output_words(st, words())
        texts = [w["word"] for w in ow]
        self.assertNotIn("this", texts)        # cut word gone (its audio too)
        self.assertIn("FIRST", texts)          # edited
        self.assertNotIn("point.", texts)      # hidden word
        for a, b in zip(ow, ow[1:]):
            self.assertLessEqual(a["start"], b["start"])

    def test_track_segments(self):
        t1 = [box916(t=10.0, ease="linear"), box916(x=0.5, t=14.0, ease="hold"), box916(x=0.1, t=16.0)]
        segs = editor.track_segments([t1], 9.5, 20.0)
        self.assertEqual([s["start"] for s in segs], [9.5, 10.0, 14.0, 16.0])
        self.assertEqual(segs[0]["panels"][0]["ease"], "hold")       # before the first keyframe
        self.assertEqual(segs[1]["panels"][0]["ease"], "linear")
        self.assertEqual(segs[2]["panels"][0]["ease"], "hold")       # hold until the next keyframe
        self.assertEqual(segs[2]["panels"][0]["from"][0], 0.5)
        self.assertEqual(segs[3]["panels"][0]["from"][0], 0.1)       # after the last one
        # two tracks with different keyframe times: every boundary appears, spans stay whole
        t2 = [box916(t=11.0, ease="ease_in_out"), box916(x=0.6, t=18.0)]
        segs = editor.track_segments([t1, t2], 9.5, 20.0)
        self.assertEqual([s["start"] for s in segs], [9.5, 10.0, 11.0, 14.0, 16.0, 18.0])
        span = [s["panels"][1] for s in segs if s["start"] in (11.0, 14.0, 16.0)]
        self.assertTrue(all(p["t0"] == 11.0 and p["t1"] == 18.0 and p["ease"] == "smooth" for p in span))
        # interpolation helper agrees with the ease
        mid = editor._box_at(t1, 12.0)
        self.assertAlmostEqual(mid[0], 0.3 + (0.5 - 0.3) * 0.5, places=6)

    def test_render_plan(self):
        st = editor.apply_edit(base(), {"crop_keyframes": [box916(t=10.0)], "captions": {"scale": 1.5},
                                        "hook_text": {"enabled": True, "text": "Hook"}}, CTX)
        plan = editor.render_plan(st, words(), preset_style={"font_size": 80, "outline_width": 6,
                                                             "highlight_box_color": None})
        self.assertEqual(plan["layout"], "single")
        self.assertEqual(plan["caption_custom"]["font_size"], 120)
        self.assertEqual(plan["hook"]["text"], "Hook")
        self.assertEqual(plan["ranges"], [[9.5, 22.0]])
        self.assertTrue(plan["segments"])


class Fillers(unittest.TestCase):
    def test_matches_engine(self):
        try:
            sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "app", "vendor"))
            from clip_engine.services.clip_editor import FILLER_WORDS
        except Exception:  # noqa: BLE001 — the engine's deps are not installed here
            self.skipTest("clip engine not importable")
        self.assertTrue(set(FILLER_WORDS) <= set(editor.FILLER_WORDS))


if __name__ == "__main__":
    unittest.main()
