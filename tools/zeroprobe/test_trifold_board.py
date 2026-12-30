"""Check the trifold protocol, band assignments, and every observed crossover."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels, normalize_setup, setup_audit, setup_copies
from build_probe import checked_size, event0, inventory, method_capacity, method_names
from effects import bands
from reuse import TRIFOLD_TOTALS
from row_trifold_arm import jobs_for, verify, NAMES, ROOT, SIZES, read
import sign_trifold
import sign_passes
import sign_seams
import trit_signs


class Trifold(unittest.TestCase):
    def test_manifest(self):
        f = "trifold"
        self.assertIn(f, SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)), NAMES)
        self.assertEqual(event0(f), "dep")
        self.assertGreaterEqual(method_capacity(f), len(NAMES))
        cases = inventory(suite=f, offline=True)
        jobs = jobs_for(offline=True)
        self.assertEqual(len(cases), 69)
        self.assertEqual(tuple(r["case"] for r in cases), tuple(jobs))
        self.assertEqual(len(list(labels(cases))), 36)
        focus = FOCUS[f].split()
        self.assertEqual(len(focus), 15)
        self.assertTrue(set(TRIFOLD_TOTALS) <= set(focus))
        self.assertEqual(len(TRIFOLD_TOTALS), 10)
        self.assertEqual(focus[:3], ["tri21/lane2", "tri21/lane4", "tri21/lane1"])
        self.assertEqual({r["m"] for r in cases}, set(SIZES))
        for r in cases:
            key,m = r["case"],r["m"]
            plans,meta = jobs[key]
            self.assertEqual(bands(f,key,m),meta["band"])
            self.assertEqual((r["code"],r["k"],r["size"]), (79,128,int(meta["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]),NAMES)
            for q in r["methods"]:
                self.assertEqual(q["left"],16*m)
                self.assertEqual(q["work"],{"lane4":3568,"full16":8192,
                    "tri21":4072,"copy21":4072}.get(q["method"],4096))
            for a,b in (("tri21","copy21"),("lane2","rawpass"),("lane1","signs44")):
                self.assertEqual(plans[a]["left_sha"],plans[b]["left_sha"])
            copies = setup_copies(f,m)
            self.assertEqual(copies & (copies-1),0)
            self.assertTrue(1<=copies<=64 and copies*m>=2048)
            self.assertTrue(copies==1 or copies*m<4096)
            for us in (199,200,201):
                v = dict(setup_us=us,setup_cycles=700*us,setup_flags=0,mhz=700,short=False,overflow=False)
                normalize_setup(v,f,m)
                self.assertEqual((v["setup_us"]*copies,v["setup_cycles"]*copies),(us,700*us))
                self.assertEqual(setup_audit({0:v})["setup_bad"],int(us<200))
        for m,k,aux in ((31,128,0),(513,64,0),(1024,128,1),(4097,128,0)):
            with self.assertRaises(ValueError):
                checked_size(m,k,f,aux)
        with self.assertRaises(ValueError):
            bands(f,"signbands-independent-257",257)

    def test_trace(self):
        jobs = jobs_for(offline=True)
        counts = read(ROOT/"arm/counts.csv")
        data = {(r["case"],r["phase"],r["method"]):r for r in counts}
        self.assertEqual(len(data),len(counts))
        self.assertEqual(verify(jobs,data),621)
        for k in ("insns","allocated_B","work_write_B","dst_read_B","dst_write_B","loads"):
            row = data["signbands-independent-61","full","tri21"]
            old = row[k]
            row[k] = str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,data)
            row[k] = old

    def test_envelope(self):
        # Include caller costs for this exact executable, including
        # the tied two-pass count at 59 rows. No time model is used.
        winners = []
        for m in range(32,4097):
            one = trit_signs.price(m,1)["total"]+115
            two = sign_passes.price(m,1)["total"]+112
            three = sign_trifold.price(m)["total"]+112
            four = sign_seams.price(m,5)["total"]+117
            self.assertEqual(three<two,m>=60)
            self.assertEqual(three==two,m==59)
            self.assertEqual(three<four,m<=71)
            if three<min(one,two,four):
                winners.append(m)
        self.assertEqual(winners,list(range(60,72)))


if __name__ == "__main__":
    unittest.main()
