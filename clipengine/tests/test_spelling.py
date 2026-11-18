"""Spelling of English words and names in a Greek transcript (python -m unittest)."""
import json
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from app.services import spelling  # noqa: E402


def W(word, start, end):
    return {"word": word, "start": start, "end": end}


WORDS = [W("Είναι", 0.0, 0.3), W("κούκιντο.", 0.3, 0.9), W("Πάμε", 1.0, 1.2), W("στο", 1.2, 1.3), W("κούκι", 1.3, 1.7),
         W("για", 1.8, 1.9), W("σίναμον", 2.0, 2.4), W("ρολ,", 2.4, 2.7), W("με", 2.8, 2.9), W("σνίκερς", 2.9, 3.4),
         W("και", 3.5, 3.6), W("καφέ.", 3.6, 4.0), W("Angle", 4.1, 4.3), W("rolls", 4.3, 4.6), W("Σνίκερς!", 4.7, 5.0)]
TEXT = " ".join(w["word"] for w in WORDS)


class Sound(unittest.TestCase):
    def test_alike(self):
        for heard, write in [("κούκι", "Kuki"), ("σνίκερς", "Snickers"), ("σίναμον ρολ", "cinnamon roll"), ("μπίσκοφ", "Biscoff"),
                             ("κίντερ", "Kinder"), ("κούκιντο", "cookie dough"), ("Τζόκερ", "Joker"), ("σίζαρς", "Caesar's"),
                             ("τραφουλμάγιο", "truffle mayo")]:
            self.assertGreaterEqual(spelling.sounds_alike(heard, write), spelling.MIN_SOUND, (heard, write))

    def test_not_alike(self):
        for heard, write in [("καφέ", "coffee"), ("κούκι", "Snickers"), ("σίναμον", "apple pie"), ("τυρί", "cheese"), ("μελομακάρονο", "cookie")]:
            self.assertLess(spelling.sounds_alike(heard, write), spelling.MIN_SOUND, (heard, write))

    def test_loan_words_stay_greek(self):
        text = "μια σοκολάτα και ένα μπέργκερ και ένα βίντεο"
        answer = json.dumps({"fixes": [{"heard": "σοκολάτα", "write": "chocolate"}, {"heard": "μπέργκερ", "write": "burger"},
                                       {"heard": "βίντεο", "write": "video"}]})
        self.assertEqual(spelling.parse_fixes(answer, text), [])


class Parse(unittest.TestCase):
    def answer(self, *pairs):
        return "Here: " + json.dumps({"fixes": [{"heard": h, "write": w} for h, w in pairs]})

    def test_checks(self):
        got = spelling.parse_fixes(self.answer(
            ("κούκιντο", "cookie dough"),
            ("κούκι", "kuki"),               # a typed name keeps its spelling
            ("σίναμον ρολ", "cinnamon roll"),
            ("σνίκερς", "Snickers"),
            ("καφέ", "coffee"),              # a translation of a Greek word: it does not sound alike
            ("Angle rolls", "Ugly Rolls"),   # already Latin and not a typed name
            ("μπίσκοφ", "Biscoff"),          # not in this transcript
            ("σνίκερς", "Snickers"),         # twice
        ), TEXT, names=["Kuki"])
        self.assertEqual(dict(got), {"σιναμον ρολ": "cinnamon roll", "κουκιντο": "cookie dough", "κουκι": "Kuki", "σνικερσ": "Snickers"})
        self.assertEqual(got[0][0], "σιναμον ρολ")   # the longest first
        self.assertEqual(spelling.parse_fixes("no json", TEXT), [])


class Apply(unittest.TestCase):
    def test_words_and_times(self):
        fixes = [("σιναμον ρολ", "cinnamon roll"), ("κουκιντο", "cookie dough"), ("κουκι", "Kuki"), ("σνικερσ", "Snickers")]
        out, applied = spelling.apply_fixes(WORDS, fixes)
        words = [w["word"] for w in out]
        self.assertEqual(words, ["Είναι", "cookie dough.", "Πάμε", "στο", "Kuki", "για", "cinnamon roll,", "με", "Snickers",
                                 "και", "καφέ.", "Angle", "rolls", "Snickers!"])
        roll = out[6]
        self.assertEqual((roll["start"], roll["end"]), (2.0, 2.7))   # the times of both heard words
        self.assertEqual({a["write"]: a["count"] for a in applied}, {"cinnamon roll": 1, "cookie dough": 1, "Kuki": 1, "Snickers": 2})


class Correct(unittest.TestCase):
    def test_latin_word_broken_by_a_name(self):
        text = "πρώτο kukido, μετά kuki και angli rolls"
        answer = json.dumps({"fixes": [{"heard": "kukido", "write": "cookie dough"}, {"heard": "angli rolls", "write": "Ugly Rolls"}]})
        self.assertEqual(spelling.parse_fixes(answer, text, names=["Kuki"]), [("kukido", "cookie dough")])

    def test_typed_name_spelling(self):
        words = [W("πρώτο", 0, 1), W("kukido,", 1, 2), W("μετά", 2, 3), W("kuki", 3, 4)]
        out, applied = spelling.correct(words, lambda s, p: json.dumps({"fixes": [{"heard": "kukido", "write": "cookie dough"}]}),
                                        names=["Kuki"], language="el")
        self.assertEqual([w["word"] for w in out], ["πρώτο", "cookie dough,", "μετά", "Kuki"])

    def test_flow(self):
        asked = []

        def ask(system, prompt):
            asked.append(prompt)
            return json.dumps({"fixes": [{"heard": "σνίκερς", "write": "Snickers"}]})

        out, applied = spelling.correct(WORDS, ask, names=["Kuki"], title="Viral", language="el")
        self.assertIn("KNOWN NAMES: Kuki", asked[0])
        self.assertEqual(out[9]["word"], "Snickers")
        self.assertEqual(applied[0]["count"], 2)

    def test_failure_keeps_the_words(self):
        def broken(system, prompt):
            raise RuntimeError("no AI")

        out, applied = spelling.correct(WORDS, broken, language="el")
        self.assertIs(out, WORDS)
        self.assertIsNone(applied)      # not "nothing to correct": a later run tries again

    def test_only_greek(self):
        out, applied = spelling.correct([W("hello", 0, 1)], lambda s, p: "{}", language="en")
        self.assertEqual(applied, [])


if __name__ == "__main__":
    unittest.main()
