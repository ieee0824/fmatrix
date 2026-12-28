"""Paired centered lookup controls must have identical operands and loop instructions."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, checked_size, event0, frame_layout, inventory
from effects import bands
from row_bias_arm import NAMES, ROOT, jobs_for, prior, read, verify
from bias_words import CONTROL, PERMUTATION, check
from schedule import header
from reuse import BIAS_TOTALS


class BiasBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="bias")
        self.assertEqual(frame_layout("bias"),frame_layout("turns"))
        self.assertEqual(event0("bias"),"dep")
        self.assertEqual(header("bias"),header("duo"))
        self.assertIn("bias",SETUP_FAMILIES)
        self.assertNotIn("bias",INTEGRATED)
        fixed = FOCUS["bias"].split()
        self.assertEqual(len(set(fixed)),7)
        self.assertTrue(set(BIAS_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("bias",r["case"],r["m"]) for r in rows),prior.host.BANDS)
        for r in rows:
            self.assertEqual(r["code"],43)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            m = r["m"]
            self.assertEqual(r["size"]-checked_size(m,128,"turns"),(4*m+31)&~31)
        for name in ("arbor-held-unknown-509","corpus-uci-tic","arbor-alternating-piece3-509"):
            with self.assertRaises(ValueError):
                bands("bias",name,0)
        for m,k in ((271,128),(272,127)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"bias")
        self.assertEqual(checked_size(272,128,"bias")-checked_size(272,128,"turns"),1088)

    def test_linked_code(self):
        def body(pc,words):
            return [(pc+4*j,w) for j,w in enumerate([1]*9+list(words)+[2]*15+[0]*4)]
        table = dict(biasControlARM=body(0,CONTROL),
                     biasEarlyARM=body(160,[CONTROL[i] for i in PERMUTATION]))
        self.assertEqual(check(table),(36,196))
        for pos in (2,10,17,19,30,39):
            changed = list(table["biasEarlyARM"])
            a,w = changed[pos]
            changed[pos] = (a,w^1)
            with self.assertRaises(ValueError):
                check(dict(table,biasEarlyARM=changed))
        with self.assertRaises(ValueError):
            check(dict(table,biasEarlyARM=body(164,[CONTROL[i] for i in PERMUTATION])))

    def test_counters(self):
        jobs = jobs_for(offline=True)
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("bias",c,r["m"]),r["band"])
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        verify(jobs,counts)
        a = counts[next(iter(jobs)),"full","early"]
        for field in ("insns","loads","bcc","work_read_B"):
            old = a[field]
            a[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            a[field] = old


if __name__=="__main__":
    unittest.main()
