"""Check the 48-bit protocol, band assignments, and every observed crossover."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES, labels, normalize_setup, setup_audit, setup_copies
from build_probe import checked_size, event0, inventory, method_capacity, method_names
from effects import bands
from reuse import SHIFT48_TOTALS
from row_shift48_arm import jobs_for, verify, NAMES, ROOT, SIZES, read
import sign_trifold
import sign_shift48
import sign_passes
import sign_seams
import trit_signs


class Shift48(unittest.TestCase):
    def test_manifest(self):
        f = "shift48"
        self.assertIn(f, SETUP_FAMILIES)
        self.assertEqual(tuple(method_names(f)), NAMES)
        self.assertEqual(event0(f), "dep")
        self.assertGreaterEqual(method_capacity(f), len(NAMES))
        cases = inventory(suite=f, offline=True)
        jobs = jobs_for(offline=True)
        self.assertEqual(len(cases), 93)
        self.assertEqual(tuple(r["case"] for r in cases), tuple(jobs))
        self.assertEqual(len(list(labels(cases))), 28)
        focus = FOCUS[f].split()
        self.assertEqual(len(focus), 15)
        self.assertTrue(set(SHIFT48_TOTALS) <= set(focus))
        self.assertEqual(len(SHIFT48_TOTALS), 12)
        self.assertEqual(focus[:3], ["shift48/lane2", "shift48/lane4", "shift48/lane1"])
        self.assertEqual({r["m"] for r in cases}, set(SIZES))
        for r in cases:
            key,m = r["case"],r["m"]
            plans,meta = jobs[key]
            self.assertEqual(bands(f,key,m),meta["band"])
            self.assertEqual((r["code"],r["k"],r["size"]), (80,128,int(meta["frame_B"])))
            self.assertEqual(tuple(q["method"] for q in r["methods"]),NAMES)
            for q in r["methods"]:
                self.assertEqual(q["left"],16*m)
                self.assertEqual(q["work"],{"lane4":3568,"tri21":4072,
                    "shift48":4064,"go48":4064,"chain48":4040,"copychain":4040}.get(q["method"],4096))
            for a,b in (("chain48","copychain"),("chain48","shift48"),("shift48","go48")):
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
        self.assertEqual(verify(jobs,data),744)
        for k in ("insns","allocated_B","work_write_B","dst_read_B","dst_write_B","loads"):
            row = data["signbands-independent-141","full","chain48"]
            old = row[k]
            row[k] = str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,data)
            row[k] = old

    def test_envelope(self):
        # Include the measured wrappers, compare against all four
        # existing sweeps and check each side of both crossovers.
        for m in range(32,4097):
            one = trit_signs.price(m,1)["total"]+115
            two = sign_passes.price(m,1)["total"]+112
            three = sign_trifold.price(m)["total"]+112
            four = sign_seams.price(m,5)["total"]+117
            shift = sign_shift48.price(m)["total"]+110
            chain = sign_shift48.price(m,True)["total"]+111
            self.assertEqual(chain-shift,51)
            self.assertLess(chain,three)
            self.assertEqual(shift<two,m>=45)
            self.assertEqual(shift<four,m<=148)
            self.assertEqual(chain<two,m>=46)
            self.assertEqual(chain<four,m<=141)
            self.assertEqual(shift<min(one,two,three,four),45<=m<=148)
            self.assertEqual(chain<min(one,two,three,four),46<=m<=141)


if __name__ == "__main__":
    unittest.main()
