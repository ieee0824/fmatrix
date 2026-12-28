"""Ensure disjoint validation inputs and matched old kernels survive a board rebuild."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, STAGED_FAMILIES, checked_size, event0, frame_layout, inventory
from effects import bands
from reuse import TRANSFER_TOTALS
from row_transfer_arm import BANDS, NAMES, ROOT, jobs_for, read, verify
from schedule import header


class TransferBoard(unittest.TestCase):
    def test_registration(self):
        rows = inventory(offline=True,suite="transfer")
        self.assertEqual(len(rows),23)
        self.assertEqual(frame_layout("transfer"),frame_layout("emit"))
        self.assertEqual(event0("transfer"),"dep")
        self.assertEqual(header("transfer"),header("duo"))
        self.assertIn("transfer",SETUP_FAMILIES)
        self.assertIn("transfer",STAGED_FAMILIES)
        self.assertNotIn("transfer",INTEGRATED)
        pairs = set(FOCUS["transfer"].split())
        self.assertEqual((len(pairs),len(set(TRANSFER_TOTALS))),(27,16))
        self.assertTrue(set(TRANSFER_TOTALS)<=pairs)
        for name in pairs:
            self.assertTrue(set(name.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("transfer",r["case"],r["m"]) for r in rows),BANDS)
        audit = read(ROOT/"cases.csv")
        earlier = {r["inputs"] for r in read(ROOT.parent/"emit/cases.csv")}
        self.assertFalse(earlier.intersection(v["inputs"] for v in audit))
        self.assertEqual(len({r["inputs"] for r in audit}),23)
        for r,v in zip(rows,audit,strict=True):
            self.assertEqual((r["code"],r["case"]),(56,v["case"]))
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            self.assertEqual(r["size"],checked_size(r["m"],128,"transfer",int(v["aux_B"])))
            self.assertEqual(r["size"],int(v["frame_B"]))
        self.assertEqual(max(r["size"] for r in rows),845888)
        self.assertEqual(sum(r["m"] for r in rows),69103)
        with self.assertRaises(ValueError):
            checked_size(4093,128,"transfer")
        with self.assertRaises(ValueError):
            bands("transfer","transfer-unknown-0",4093)

    def test_complete(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),460)
        c = next(c for c,v in jobs.items() if int(v[2]["advance-a"]["stages"])>1)
        for n in NAMES:
            for phase,k in (("setup","allocated_B"),("full","insns"),("full","work_read_B"),
                            ("full","work_write_B"),("full","dst_write_B")):
                r = counts[c,phase,n]
                old = r[k]
                r[k] = int(old)+1
                with self.assertRaises(ValueError):
                    verify(jobs,counts)
                r[k] = old
        group = [v[1] for v in jobs.values() if v[1]["band"]=="mixed"]
        for k in ("nnz","m","minimum","maximum","hint","extra","after","recipe_sha"):
            self.assertEqual(len({r[k] for r in group}),1)


if __name__=="__main__":
    unittest.main()
