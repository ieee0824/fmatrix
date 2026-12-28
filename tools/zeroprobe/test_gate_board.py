"""Test choice labels, direct scan identities and counter rejection without a Pi."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import checked_size, event0, inventory, RECIPE_FAMILIES
from effects import bands
from gate_report import evaluate
from reuse import GATE_TOTALS
from row_gate_arm import jobs_for, NAMES, ROOT, read, validate, verify


class GateBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="gate")
        self.assertEqual(event0("gate"),"dep")
        self.assertIn("gate",RECIPE_FAMILIES)
        self.assertIn("gate",SETUP_FAMILIES)
        self.assertEqual(len(FOCUS["gate"].split()),19)
        self.assertEqual(len(GATE_TOTALS),11)
        self.assertTrue(set(GATE_TOTALS)<=set(FOCUS["gate"].split()))
        self.assertEqual(Counter(bands("gate",r["case"],r["m"]) for r in rows),
                         {"flat":12,"ramp":9,"four":27,"five":15})
        for row in rows:
            self.assertEqual(row["code"],50)
            self.assertEqual(tuple(m["method"] for m in row["methods"]),NAMES)
            self.assertEqual(row["size"],checked_size(4096,128,"arbor"))
        with self.assertRaises(ValueError):
            bands("gate","arbor-corpus-other",4096)

    def test_unchanged_order(self):
        cases = read(ROOT/"cases.csv")
        validate(cases)
        self.assertEqual(sum(x["mean"]!=x["tail"] for x in cases),29)
        self.assertEqual(sum(x["score"]=="0" and x["tail"]=="early" for x in cases),10)
        for key in ("words","ids","widths","parity","tail","score","case"):
            changed = [*cases[:-1],dict(cases[-1],**{key:"8888888"})]
            with self.assertRaises(ValueError):
                validate(changed)

    def test_reject_counters(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),819)
        for name,phase,field in (("pull","full","insns"),("mean","full","loads"),("tail","full","stores"),
                                 ("early","full","work_write_B"),("pair","full","work_read_B"),
                                 ("flags","full","allocated_B"),("shadow","full","dst_write_B"),
                                 ("jump","setup","dst_read_B")):
            sample = counts["gate-four-c2-mixed",phase,name]
            old = sample[field]
            sample[field] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            sample[field] = old

    def test_ties_and_reversals(self):
        cases = read(ROOT/"cases.csv")
        times,pairs = [],[]
        for r in cases:
            c = r["case"]
            prime = c=="gate-flat-4"
            early = c=="gate-four-35-runs"
            result = "faster" if prime else "slower" if early else "held"
            pairs.append(dict(case=c,method="prime",reference="early",result=result,
                              speed1="2" if prime else "0.5" if early else "1",speed2="1"))
            for name in ("early","prime","mean","tail"):
                choice = r.get(name,name)
                ns = 200 if (prime and choice=="early") or (early and choice=="prime") else 100
                times.append(dict(case=c,method=name,ns1=ns,ns2=ns,setup_us1=1,setup_us2=1))
        _,summary = evaluate(cases,times,pairs,2)
        group = {(x["group"],x["rule"]):x for x in summary}
        self.assertEqual(group["total-16384","tail"]["split"],1)
        for rule,miss in (("mean",1),("tail",0)):
            z = group["all",rule]
            self.assertEqual((z["miss"],z["hit"],z["held"]),(miss,2-miss,61))
            self.assertEqual(float(z["max_loss1"]),miss)
        with self.assertRaises(ValueError):
            evaluate(cases,times,pairs[:-1],2)


if __name__=="__main__":
    unittest.main()
