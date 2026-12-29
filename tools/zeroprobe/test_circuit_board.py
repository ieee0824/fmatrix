"""Check the common operands and cost model before interpreting sign comparisons."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, event0, frame_layout, inventory
from effects import bands
from row_circuit_arm import NAMES, ROOT, jobs_for, read, verify
from row_turns_arm import BANDS
from reuse import CIRCUIT_TOTALS
from schedule import header


class CircuitBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="circuit")
        self.assertEqual(frame_layout("circuit"),frame_layout("turns"))
        self.assertEqual(event0("circuit"),"dep")
        self.assertEqual(header("circuit"),header("duo"))
        self.assertIn("circuit",SETUP_FAMILIES)
        self.assertNotIn("circuit",INTEGRATED)
        fixed = FOCUS["circuit"].split()
        self.assertEqual(len(set(fixed)),25)
        self.assertEqual(len(CIRCUIT_TOTALS),10)
        self.assertTrue(set(CIRCUIT_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("circuit",r["case"],r["m"]) for r in rows),BANDS)
        for r,prior in zip(rows,inventory(offline=True,suite="turns"),strict=True):
            self.assertEqual(r["code"],67)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            for k in ("m","k","case","size"):
                self.assertEqual(r[k],prior[k])
        with self.assertRaises(ValueError):
            bands("circuit","turns-piece5-509",0)

    def test_counters(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        for c,(_,r,_) in jobs.items():
            self.assertEqual(bands("circuit",c,r["m"]),r["band"])
            self.assertGreaterEqual(int(counts[c,"setup","dense"]["allocated_B"]),128*int(r["m"]))
            def insns(name):
                return int(counts[c,"full",name]["insns"])
            for name in ("last","tail","both","chain"):
                self.assertEqual(insns(name),insns("stagger"))
            self.assertEqual(insns("lead4")-insns("both"),int(r["rows_with_words"]))
            self.assertEqual(insns("chain")-insns("ring"),1+int(r["closed"]))
            self.assertEqual(insns("pipe")-insns("ring"),4+int(r["rows_with_closed"]))
        verify(jobs,counts)
        target = counts[next(iter(jobs)),"full","pipe"]
        old = target["insns"]
        try:
            target["insns"] = str(int(old)+1)
            with self.assertRaises(ValueError):
                verify(jobs,counts)
        finally:
            target["insns"] = old
        shifted = {key: dict(r, insns=str(int(r["insns"])+1))
                   if key[1:] == ("full","stagger") else r for key,r in counts.items()}
        with self.assertRaises(ValueError):
            verify(jobs,shifted)


if __name__=="__main__":
    unittest.main()
