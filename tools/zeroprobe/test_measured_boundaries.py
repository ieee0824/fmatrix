"""Cross-case assertions made in specific completed board reports."""
from collections import Counter
import unittest

from schedule import BASE
from row_compact import read
from row_margin_arm import TARGETS, lengths


class MeasuredBoundaries(unittest.TestCase):
    def test_first_measured_suffix(self):
        rows = read(BASE/"margin/paired.csv")
        expected = dict(q28=2560,q38=2560,q136=2048,parity=3057)
        for tag,target in TARGETS.items():
            points = lengths(tag)
            selected = [r for r in rows if r["case"].startswith(f"margin-{tag}-") and
                        r["method"]=="peel16" and r["reference"]=="raw4"]
            self.assertEqual(sorted(int(r["m"]) for r in selected),points)
            state = {int(r["m"]):r["result"] for r in selected}
            wins = [m for m in points if all(state[u]=="faster" for u in points if u>=m)]
            self.assertEqual(wins[0],expected[tag])
            self.assertFalse(any(state[u]=="faster" for u in points if u<expected[tag]))
            self.assertEqual([state[target+i] for i in (-1,0,1)],
                             ["faster" if tag=="parity" else "held"]*3)

    def test_intersection_on_identical_inputs(self):
        rows = read(BASE/"shift48/paired.csv")
        for candidate in ("shift48","chain48"):
            by_case = {}
            for r in rows:
                if r["method"]!=candidate or r["reference"] not in ("lane1","lane2","lane4","tri21"):
                    continue
                key = int(r["m"]),r["case"]
                d = by_case.setdefault(key,{})
                self.assertNotIn(r["reference"],d)
                d[r["reference"]] = r["result"]
            self.assertEqual(len(by_case),93)
            self.assertTrue(all(len(d)==4 for d in by_case.values()))
            subset = {key:d for key,d in by_case.items() if 45<=key[0]<=148}
            self.assertEqual(len(subset),54)
            wins = Counter(m for (m,_),d in subset.items()
                           if all(d[ref]=="faster" for ref in ("lane1","lane2","lane4")))
            self.assertEqual(wins,dict.fromkeys((45,46,47,48,56),3) if candidate=="chain48" else {})
            self.assertTrue(all("faster"!=d["tri21"] for d in subset.values()))
