"""Keep the batched preparation and raw-to-product trials distinct."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, normalize_setup, setup_audit, setup_copies
from build_probe import INTEGRATED, LANE_TRIALS, LANE_USES, NAMES, event0, inventory, method_names
from effects import bands
from reuse import LANES_TOTALS
from row_lanes_arm import ROOT, read


class LaneTrials(unittest.TestCase):
    def test_clock(self):
        sizes = (65, 127, 255, 256, 257, 320, 384, 448, 512, 641, 768, 1024, 2048, 4096)
        counts = (32, 32, 16, 8, 8, 8, 8, 8, 4, 4, 4, 2, 1, 1)
        for m, times in zip(sizes, counts, strict=True):
            self.assertEqual(setup_copies("lanebatch", m), times)
            for family in ("lanes", *LANE_USES):
                self.assertEqual(setup_copies(family, m), 1)
        for m in (0, 64, 4097):
            with self.assertRaises(ValueError):
                setup_copies("lanebatch", m)
        for us in (199, 200, 201, 1000):
            v = dict(setup_us=us, setup_cycles=700*us, setup_flags=0, mhz=700, short=False, overflow=False)
            normalize_setup(v, "lanebatch", 65)
            self.assertEqual((v["setup_us"], v["setup_cycles"]), (us/32, 700*us/32))
            self.assertEqual(setup_audit({0:v})["setup_bad"], int(us < 200))
            v["setup_cycles"] *= 1.04
            self.assertEqual(setup_audit({0:v})["setup_drift"], 1)
            v["setup_cycles"] = 700*v["setup_us"]
            v["setup_flags"] = 256
            self.assertEqual(setup_audit({0:v})["setup_bad"], 1)

    def test_roster(self):
        source = inventory(suite="lanes", offline=True)
        trials = ("lanebatch", "laneonce", "lanepair", "lanequad", "lanetrio")
        self.assertEqual(LANE_TRIALS, trials)
        self.assertEqual(LANE_USES, dict(laneonce=1, lanepair=2, lanequad=4, lanetrio=3))
        self.assertEqual(NAMES[70:74]+NAMES[76:77], trials)
        setup = {(q["case"], q["method"]): int(q["insns"])
                 for q in read(ROOT/"arm/counts.csv") if q["phase"] == "setup"}
        for code, f in zip((71, 72, 73, 74, 77), trials, strict=True):
            self.assertEqual(method_names(f), method_names("lanes"))
            self.assertEqual(event0(f), "dep")
            self.assertEqual(f in INTEGRATED, f in LANE_USES)
            self.assertEqual(f in SETUP_FAMILIES, f == "lanebatch")
            self.assertEqual(FOCUS[f], FOCUS["lanes"])
            self.assertTrue(set(LANES_TOTALS) <= set(FOCUS[f].split()))
            items = inventory(suite=f, offline=True)
            self.assertEqual(len(items), 42)
            for orig, item in zip(source, items, strict=True):
                self.assertEqual(item["code"], code)
                for key in ("tag", "case", "m", "k", "size"):
                    self.assertEqual(item[key], orig[key])
                case, m = item["case"], item["m"]
                self.assertEqual(bands(f, case, m), bands("lanes", case, m))
                for a, b in zip(orig["methods"], item["methods"], strict=True):
                    for key in ("method", "id", "left", "work", "allocated"):
                        self.assertEqual(a[key], b[key])
                    t = a["insns"]
                    if f in LANE_USES:
                        t = LANE_USES[f]*t + setup[case, a["method"]]
                    self.assertEqual((b["insns"], b["reps"]), (t, min(2048, (5000000+t-1)//t)))

    def test_crossing(self):
        from decimal import Decimal
        from lane_cost import cross
        for d in range(-14, 15):
            for slope in range(-6, 7):
                start, end = cross(Decimal(d), Decimal(slope))
                expected = [u for u in range(1, 21) if d < u*slope]
                self.assertEqual([u for u in range(1, 21) if start and
                                  u>=start and (not end or u<=end)], expected)


if __name__ == "__main__":
    unittest.main()
