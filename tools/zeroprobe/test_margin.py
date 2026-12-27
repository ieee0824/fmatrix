"""Hold-out crossover sets and the precise one-row tie."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import inventory
from effects import bands,setup_bands
from row_compact import read
from row_margin_arm import NAMES,ROOT,TARGETS,lengths,predicted


class MarginBoard(unittest.TestCase):
    def test_inputs(self):
        cases = inventory(offline=True,suite="margin")
        self.assertEqual(Counter(bands("margin",r["case"],r["m"]) for r in cases),{t:12 for t in TARGETS})
        self.assertEqual(len(FOCUS["margin"].split()),5)
        fake = []
        for c in cases:
            self.assertEqual(c["code"],28)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            for pair in FOCUS["margin"].split():
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                fake.append(dict(case=c["case"],method=a,reference=b,speed1="1.07",speed2="1.08",
                                 result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(fake,2,"margin")),25)
        with self.assertRaises(ValueError):
            bands("margin","margin-q137-1690",1690)

    def test_prediction(self):
        rows = read(ROOT/"predictions.csv")
        self.assertEqual(len(rows),192)
        self.assertTrue(all(int(r["delta"])==0 for r in rows))
        actual = {(r["case"],r["method"]):int(r["measured"]) for r in rows}
        for tag,n in TARGETS.items():
            for m in lengths(tag):
                expect = predicted(tag,m)
                self.assertEqual({k:actual[f"margin-{tag}-{m}",k] for k in NAMES},expect)
                self.assertEqual(expect["peel16"]<expect["raw4"],m>=n)
        self.assertEqual(actual["margin-q38-1895","raw4"],130338)
        self.assertEqual(actual["margin-q38-1895","peel16"],130338)


if __name__=="__main__":
    unittest.main()
