"""Engine-side pieces that need the vendored engine (skipped without its deps):
keyframe motion in the filter graph, the manual plan from editor segments."""
import os
import sys
import unittest

HERE = os.path.dirname(__file__)
sys.path.insert(0, os.path.join(HERE, ".."))
sys.path.insert(0, os.path.join(HERE, "..", "app", "vendor"))

try:
    from clip_engine.services import layout_renderer as lr
    from clip_engine.services.layout_analyzer import LayoutType, ShotLayout
    from clip_engine.services.video_speed import speed_audio_filter, validate_video_speed
    from app.services.engine_worker import segments_plan
    HAVE = True
except Exception:  # noqa: BLE001
    HAVE = False


@unittest.skipUnless(HAVE, "clip engine deps not installed")
class Motion(unittest.TestCase):
    def test_linear_and_smooth_expressions(self):
        a, b = [0.1, 0.0, 0.3164, 1.0], [0.5, 0.1, 0.2531, 0.8]
        lin = ShotLayout(0, 4000, LayoutType.TALKING_HEAD, source="manual", manual_crops=[b],
                         manual_motion=[(a, b, 0, 4000, "linear")])
        g = lr.shot_chain(0, lin, 1920, 1080, 1080, 1920)
        self.assertIn("eval=frame", g)
        self.assertNotIn("(3-2*", g)
        smooth = ShotLayout(0, 4000, LayoutType.TALKING_HEAD, source="manual", manual_crops=[b],
                            manual_motion=[(a, b, -1000, 6000, "smooth")])
        g = lr.shot_chain(0, smooth, 1920, 1080, 1080, 1920)
        self.assertIn("(3-2*", g)
        self.assertIn("-(-1000)", g)
        hold = ShotLayout(0, 4000, LayoutType.TALKING_HEAD, source="manual", manual_crops=[a], manual_motion=[None])
        g = lr.shot_chain(0, hold, 1920, 1080, 1080, 1920)
        self.assertNotIn("eval=frame", g)
        # views follow the ease at a given time
        (src, dst), = lr.manual_views(lin, 1920, 1080, 1080, 1920, t_ms=2000)
        self.assertAlmostEqual(src[0], int(0.3 * 1920) // 2 * 2, delta=2)

    def test_split_segments_plan(self):
        box_t = [0.0, 0.1, 0.4, 0.8]
        box_b = [0.55, 0.1, 0.4, 0.8]
        segs = [{"start": 10.0, "end": 12.0, "panels": [
                    {"from": box_t, "to": box_t, "t0": 10, "t1": 12, "ease": "hold"},
                    {"from": box_b, "to": [0.5, 0.15, 0.35, 0.7], "t0": 10, "t1": 14, "ease": "linear"}]},
                {"start": 12.0, "end": 15.0, "panels": [
                    {"from": box_t, "to": box_t, "t0": 12, "t1": 15, "ease": "hold"},
                    {"from": box_b, "to": [0.5, 0.15, 0.35, 0.7], "t0": 10, "t1": 14, "ease": "linear"}]}]
        plan = segments_plan(segs, 10000, 15000, 1920, 1080)
        self.assertEqual(len(plan.shots), 2)
        self.assertEqual(plan.shots[0].layout, LayoutType.TWO_SHOT)
        self.assertIsNone(plan.shots[0].manual_motion[0])
        self.assertEqual(plan.shots[1].manual_motion[1][2], 0)          # span starts at window 0 ms
        g = lr.build_layout_graph(plan, 1080, 1920, [(0, 5000)], True)
        self.assertIn("vstack=inputs=2", g)

    def test_greek_text_fonts(self):
        from clip_engine.services import font_fallback as ff
        from clip_engine.services.caption_generator import _caption_font
        self.assertEqual(ff.greek_caps("ΚΑΙ ΈΡΧΕΤΑΙ ΠΡΩΤΑΪ́ΣΜΑ"), "ΚΑΙ ΕΡΧΕΤΑΙ ΠΡΩΤΑΪΣΜΑ")
        self.assertEqual(ff.greek_caps("HELLO"), "HELLO")
        metrics = _caption_font("Montserrat Black")
        if metrics is None:
            self.skipTest("bundled fonts missing")
        self.assertTrue(ff.covers(metrics.font.path, "Hello, world!"))
        self.assertFalse(ff.covers(metrics.font.path, "Τι έχει!"))        # Montserrat has no Greek
        alt = ff.fallback("Τι έχει!")
        if alt:                                                          # a system face exists here
            self.assertTrue(ff.covers(alt[1], "Τι έχει!"))

    def test_speed_range(self):
        self.assertEqual(validate_video_speed(0.75), 0.75)
        self.assertIn("atempo=0.75", speed_audio_filter(0.75, 10000))
        with self.assertRaises(ValueError):
            validate_video_speed(2.5)


if __name__ == "__main__":
    unittest.main()
