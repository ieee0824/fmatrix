"""Bound the signed hints and check setup and product groupings before running."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, STAGED_FAMILIES, checked_size, event0, frame_layout, inventory
from effects import bands, compare, setup_bands
from reuse import TRIT_TOTALS
from row_trit_arm import NAMES, ROOT, jobs_for, read, verify
from schedule import header


class TritBoard(unittest.TestCase):
    def test_registration(self):
        rows = inventory(offline=True,suite="trit")
        self.assertEqual(len(rows),26)
        self.assertEqual(frame_layout("trit"),frame_layout("emit"))
        self.assertEqual(event0("trit"),"dep")
        self.assertEqual(header("trit"),header("duo"))
        self.assertIn("trit",SETUP_FAMILIES)
        self.assertIn("trit",STAGED_FAMILIES)
        self.assertNotIn("trit",INTEGRATED)
        pairs = set(FOCUS["trit"].split())
        self.assertEqual((len(pairs),len(set(TRIT_TOTALS))),(30,22))
        self.assertTrue(set(TRIT_TOTALS)<=pairs)
        for name in pairs:
            self.assertTrue(set(name.split("/"))<=set(NAMES))
        audit = read(ROOT/"cases.csv")
        for r,v in zip(rows,audit,strict=True):
            self.assertEqual((r["code"],r["case"]),(57,v["case"]))
            self.assertEqual(bands("trit",r["case"],r["m"]),v["band"])
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"trit",int(v["aux_B"])))
            self.assertEqual(r["size"],int(v["frame_B"]))
        self.assertEqual(max(r["size"] for r in rows),663744)
        self.assertEqual(sum(r["m"] for r in rows),34738)
        for m in (1,256,4096):
            size = 64+18*m
            self.assertLess(checked_size(m,128,"trit",size),4<<20)
            for k,n in ((127,size),(128,None),(128,size-1),(128,size+1)):
                with self.assertRaises(ValueError):
                    checked_size(m,k,"trit",n)
        with self.assertRaises(ValueError):
            checked_size(4097,128,"trit",64+18*4097)
        with self.assertRaises(ValueError):
            bands("trit","trit-unknown-0",4093)

    def test_complete(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),416)
        c = next(iter(jobs))
        for n in NAMES:
            for phase,k in (("setup","allocated_B"),("full","insns"),("full","work_read_B"),
                            ("full","work_write_B"),("full","dst_write_B"),("full","dst_read_B")):
                r = counts[c,phase,n]
                old = r[k]
                r[k] = int(old)+1
                with self.assertRaises(ValueError):
                    verify(jobs,counts)
                r[k] = old

    def test_distinct_bands(self):
        # Pure in-memory placeholders. These families use variable-length
        # hints but none has the nine historical binary input groups.
        for family in ("transfer","trit","splice","book"):
            roster = inventory(offline=True,suite=family)
            groups = Counter(bands(family,r["case"],r["m"]) for r in roster)
            times,pairs = {},{}
            for r in roster:
                c = r["case"]
                for method in r["methods"]:
                    times[c,method["method"]] = dict(m=r["m"],left_B=1,work_B=1,reps=1,
                        miss1=1,miss2=1,dep1=1,dep2=1,setup_us1=1,setup_us2=1)
                for pair in FOCUS[family].split():
                    a,b = pair.split("/")
                    pairs[c,a,b] = dict(case=c,method=a,reference=b,speed1=1,speed2=1,
                        first_win1="",first_win2="",result="held",arena_B=2,reference_arena_B=2,
                        left_B=1,reference_left_B=1)
            actual = compare(family,times,pairs,2)["bands"]
            setup = setup_bands(list(pairs.values()),2,family)
            for rows,g in ((actual,groups),(setup,dict(groups,all=len(roster)))):
                self.assertEqual(len(rows),len(g)*len(FOCUS[family].split()))
                for row in rows:
                    self.assertEqual(row["n"],g[row["band"]])


if __name__=="__main__":
    unittest.main()
