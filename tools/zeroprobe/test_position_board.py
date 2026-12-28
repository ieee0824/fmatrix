"""Tests without a timer or local fixture files for the controlled output permutations."""
from collections import Counter
from copy import deepcopy
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import inventory, event0, RECIPE_FAMILIES
from effects import bands
from position_report import evaluate, DOUBLE
from reuse import POSITION_TOTALS
from row_position_arm import jobs_for, NAMES, ORDERS, ROOT, read, compare, pairs, validate, verify


class PositionBoard(unittest.TestCase):
    def test_registration(self):
        self.assertIn("position",RECIPE_FAMILIES)
        self.assertIn("position",SETUP_FAMILIES)
        self.assertEqual(event0("position"),"dep")
        items = inventory(offline=True,suite="position")
        self.assertEqual(Counter(bands("position",r["case"],r["m"]) for r in items),dict.fromkeys(ORDERS,14))
        for r in items:
            self.assertEqual(r["code"],51)
            self.assertEqual(tuple(x["method"] for x in r["methods"]),NAMES)
        self.assertEqual(len(set(FOCUS["position"].split())),14)
        self.assertEqual(len(set(POSITION_TOTALS)),12)
        self.assertEqual(set(FOCUS["position"].split())-set(POSITION_TOTALS),{"half/dense","top/oldtop"})
        with self.assertRaises(ValueError):
            bands("position","pairs512-corpus-uci-tic",958)

    def test_orders(self):
        jobs = jobs_for(offline=True)
        gap = [sum(int(v[1]["distance"]) for v in jobs.values() if v[1]["band"]==z) for z in ORDERS]
        self.assertEqual(gap,[2607907,47851,4386960])
        grouped = {mode:jobs["position-"+mode+"-corpus-uci-tic"] for mode in ORDERS}
        source = pairs.jobs_for(offline=True)["pairs512-corpus-uci-tic"]
        for k,v in (("stream","0"*64),("distance","555555"),("m","957")):
            altered = deepcopy(grouped)
            altered["near"][1][k] = v
            with self.assertRaises(ValueError):
                compare(altered,source)
        job = grouped["near"]
        for name,k in (("half","left_B"),("ahead","scan"),("rotate3","terms"),
                       ("rotate4","scan"),("rotate-old3","pairs")):
            bad = deepcopy(job[6])
            bad[name][k] = str(1+int(bad[name][k]))
            with self.assertRaises(ValueError):
                validate(job[1],bad,job[5]["bridge"])

    def test_costs(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        self.assertEqual(verify(jobs,counts),588)
        for name,phase,key in (("half","full","work_read_B"),("rotate4","full","insns"),
                               ("rotate-old3","setup","allocated_B"),("bridge","full","work_write_B"),
                               ("rotate3","full","flips"),("word4","full","bcc"),
                               ("ahead","full","dst_read_B"),("join8","full","dst_write_B")):
            r = counts["position-near-corpus-uci-tic",phase,name]
            old = r[key]
            r[key] = int(old)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            r[key] = old

    def test_ratios(self):
        cases = read(ROOT/"cases.csv")
        times = []
        for row in cases:
            for name in NAMES:
                # Exact boundary, opposite directions, and a common 2x change.
                t,u = dict(half=(200,200),serial=(200,200),top=(105,105),join8=(95,115),
                           ahead=(90,90)).get(name,(100,100)) if row["band"]=="far" else (100,100)
                times.append(dict(case=row["case"],method=name,ns1=t,ns2=u,dep1=0,dep2=0,miss1=t,miss2=u))
        rows,summary = evaluate(cases,times,2)
        self.assertEqual((len(rows),len(summary)),(420,30))
        far = {x["method"]:x for x in summary if x["order"]=="far"}
        self.assertEqual(far["half"]["higher"],14)
        self.assertEqual(far["ahead"]["lower"],14)
        self.assertEqual(far["ahead"]["miss_change2"],"-10.000000")
        for name in ("top","join8",DOUBLE):
            self.assertEqual(far[name]["within"],14)
        self.assertEqual(far[DOUBLE]["dep_change1"],"")
        with self.assertRaises(ValueError):
            evaluate(cases,times[:-1],2)


if __name__=="__main__":
    unittest.main()
