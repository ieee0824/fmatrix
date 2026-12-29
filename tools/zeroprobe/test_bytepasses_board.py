"""Keep packet, method, table and output accounting fixed across Zero replays."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels
from build_probe import checked_size, event0, inventory, method_capacity, method_names
from effects import bands
from reuse import BYTE_TOTALS
from row_bytepasses_arm import jobs_for, verify, NAMES, ROOT, SIZES, read


class BytePasses(unittest.TestCase):
    def test_manifest(self):
        f = "bytepasses"
        self.assertIn(f, SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)), NAMES)
        self.assertEqual(event0(f), "dep")
        self.assertGreaterEqual(method_capacity(f), len(NAMES))
        cases = inventory(suite=f, offline=True)
        jobs = jobs_for(offline=True)
        self.assertEqual(len(cases), 42)
        self.assertEqual(tuple(r["case"] for r in cases), tuple(jobs))
        self.assertEqual(len(list(labels(cases))), 45)
        focus = FOCUS[f].split()
        self.assertEqual(len(focus), 22)
        self.assertTrue(set(BYTE_TOTALS) <= set(focus))
        self.assertEqual(len(BYTE_TOTALS), 14)
        self.assertEqual(focus[:3], ["tail16/lane4", "front17/lane4", "tail16/front17"])
        self.assertEqual({r["m"] for r in cases}, set(SIZES))
        for r in cases:
            key, m = r["case"], r["m"]
            plans, meta = jobs[key]
            self.assertEqual(bands(f, key, m), meta["band"])
            self.assertEqual((r["code"], r["k"], r["size"]), (75, 128, int(meta["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]), NAMES)
            for q in r["methods"]:
                self.assertEqual(q["left"], 16*m)
                if q["method"] in ("tail16", "front17", "pair16", "split16", "full16"):
                    self.assertEqual(q["work"], 8192 if q["method"]=="full16" else 4096)
            for n in ("tail16","pair16","split16"):
                self.assertEqual(plans[n]["left_sha"], plans["full16"]["left_sha"])
        for m,k,aux in [(511,128,0), (513,64,0), (1024,128,1), (4097,128,0)]:
            with self.assertRaises(ValueError):
                checked_size(m,k,f,aux)
        with self.assertRaises(ValueError):
            bands(f, "signbands-independent-256", 256)

    def test_trace(self):
        jobs = jobs_for(offline=True)
        counts = read(ROOT/"arm/counts.csv")
        data = {(r["case"],r["phase"],r["method"]):r for r in counts}
        self.assertEqual(len(data), len(counts))
        self.assertEqual(verify(jobs, data), 420)
        for k in ("insns", "allocated_B", "work_write_B", "dst_read_B", "dst_write_B"):
            row = data["signbands-independent-1573","full","tail16"]
            old = row[k]
            row[k] = str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs, data)
            row[k] = old


if __name__ == "__main__":
    unittest.main()
