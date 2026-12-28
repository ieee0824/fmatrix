"""Cross-check bounded stage envelopes and the complete A32 scan accounting."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, RECIPE_FAMILIES, checked_size, event0, frame_layout, inventory
from effects import bands
from reuse import EMIT_TOTALS
from row_emit_arm import NAMES, ROOT, jobs_for, read, verify
from row_ribbon_arm import arbor
from schedule import header


class EmitBoard(unittest.TestCase):
    def test_registration(self):
        rows = inventory(offline=True,suite="emit")
        self.assertEqual(len(rows),42)
        self.assertEqual(frame_layout("emit"),frame_layout("arbor"))
        self.assertEqual(event0("emit"),"dep")
        self.assertEqual(header("emit"),header("duo"))
        self.assertIn("emit",SETUP_FAMILIES)
        self.assertIn("emit",RECIPE_FAMILIES)
        self.assertNotIn("emit",INTEGRATED)
        pairs = set(FOCUS["emit"].split())
        self.assertEqual((len(pairs),len(set(EMIT_TOTALS))),(26,16))
        self.assertTrue(set(EMIT_TOTALS)<=pairs)
        for name in pairs:
            self.assertTrue(set(name.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("emit",r["case"],r["m"]) for r in rows),arbor.host.BANDS)
        audit = read(ROOT/"cases.csv")
        for r,v in zip(rows,audit,strict=True):
            self.assertEqual((r["code"],r["case"]),(55,v["case"]))
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"emit",int(v["aux_B"])))
            self.assertEqual(r["size"],int(v["frame_B"]))
        self.assertEqual(max(r["size"] for r in rows),3973824)
        self.assertEqual(sum(int(v["distinct"])>1 for v in audit),20)
        for m,k,n in ((271,128,1104),(272,127,1104),(272,128,None),(272,128,1103),
                      (16384,128,4<<20),(272,128,0xffffffff)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"emit",n)
        cap = (4<<20)-32-576-272*144
        self.assertEqual(checked_size(272,128,"emit",cap),(4<<20)-32)
        with self.assertRaises(ValueError):
            checked_size(272,128,"emit",cap+1)

    def test_full_accounting(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),840)
        c = next(c for c,v in jobs.items() if int(v[9]["advance-c"]["stages"])>1)
        for name,phase,k in (("advance-a","setup","allocated_B"),("global","setup","allocated_B"),
                             ("fixed-c","full","insns"),("drop-a","full","work_write_B"),
                             ("advance-c","full","work_read_B"),("top4","full","read_B"),
                             ("expand","full","stores"),("single-c","full","dst_read_B"),
                             ("single-a","setup","dst_write_B"),("drop-c","full","left_B")):
            r = counts[c,phase,name]
            old = r[k]
            r[k] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            r[k] = old


if __name__=="__main__":
    unittest.main()
