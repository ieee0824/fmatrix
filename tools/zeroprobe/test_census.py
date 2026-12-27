"""Keep census conversion pairs distinct from identical product controls."""
from collections import Counter
import unittest

from analyze import FOCUS,checks,labels,setup_pairs
from build_probe import inventory,method_names
from effects import CENSUS_BANDS,bands,setup_bands


class Census(unittest.TestCase):
    def test_roster_and_bands(self):
        cases = inventory(offline=True,suite="census")
        totals = Counter(bands("census",r["case"],r["m"]) for r in cases)
        self.assertEqual([totals[b] for b in CENSUS_BANDS],[6,12,6,6,8,8])
        for r in cases:
            ms = r["methods"]
            self.assertEqual([m["method"] for m in ms],method_names("census"))
            for key in ("allocated","insns","left","work","reps"):
                self.assertEqual(len({m[key] for m in ms}),1)
        self.assertEqual(len(list(labels(cases))),15)

    def test_conversion_and_retained_storage(self):
        cases = inventory(offline=True,suite="census")
        samples = {}
        for case in cases:
            name = case["case"]
            for method in case["methods"]:
                label = method["method"]
                us = 1200 if label=="hash" else 800
                for rnd in range(1,5):
                    for j in (1,2):
                        for o in (0,1):
                            samples[name,label,rnd,j,o] = dict(reps=10,product_midr=0x410fb767,product_cachetype=1,
                                product_us=10000,product_cycles=7000000,product_flags=0,
                                setup_us=us,setup_cycles=700*us,setup_flags=0)
        clock = checks("census",cases,1,samples)
        self.assertEqual((clock["bad"],clock["setup_bad"],clock["repeat"]),(0,0,0))
        rows = list(setup_pairs(cases,[samples,samples],True,"census"))
        self.assertEqual(len(rows),len(FOCUS["census"].split())*46)
        summary = setup_bands(rows,2,"census")
        self.assertEqual(len(summary),len(FOCUS["census"].split())*7)
        for r in summary:
            self.assertEqual(r["same_left"],r["n"])
            self.assertEqual(r["less_arena"],0)
            self.assertEqual(r["faster"] if r["reference"]=="hash" else r["held"],r["n"])


if __name__=="__main__":
    unittest.main()
