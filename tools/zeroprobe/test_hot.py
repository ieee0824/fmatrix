"""Exercise the small RAM frame, three exposure bands, and repair accounting offline."""
from collections import Counter
import unittest

from analyze import FOCUS
from build_probe import event0, frame_layout, inventory
from effects import bands, setup_bands
from row_compact import read
from row_hot_arm import NAMES, ROOT
from row_hot_plan import MODES, check, fields
from schedule import header


class HotBoard(unittest.TestCase):
    def test_cases(self):
        cases = inventory(offline=True,suite="hot")
        self.assertEqual(frame_layout("hot"),frame_layout("paths"))
        self.assertEqual(event0("hot"),"dep")
        self.assertEqual(header("hot"),header("duo"))
        self.assertEqual(len(FOCUS["hot"].split()),12)
        self.assertEqual(Counter(bands("hot",r["case"],r["m"]) for r in cases),
                         Counter(public=14,edge=6,interior=6))
        samples = []
        for c in cases:
            self.assertEqual(c["code"],33)
            self.assertEqual(tuple(m["method"] for m in c["methods"]),NAMES)
            for pair in FOCUS["hot"].split():
                a,b = pair.split("/")
                self.assertIn(a,NAMES)
                self.assertIn(b,NAMES)
                samples.append(dict(case=c["case"],method=a,reference=b,speed1="1.2",speed2="1.3",
                                    result="faster",arena_B=30,reference_arena_B=12,left_B=1,reference_left_B=1))
        self.assertEqual(len(setup_bands(samples,2,"hot")),12*4)
        with self.assertRaises(ValueError):
            bands("hot","hot-edge-1",0)

    def test_plans(self):
        plans = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
        full = {(p["case"],p["method"]):p for p in read(ROOT/"arm/counts.csv") if p["phase"]=="full"}
        self.assertEqual((len(plans),len(full)),(104,234))
        for case in read(ROOT/"cases.csv"):
            c = case["case"]
            self.assertEqual(bands("hot",c,0),case["band"])
            group = {md:plans[c,md] for md in MODES}
            check(case,group)
            for name,p in group.items():
                r = full[c,name]
                over = 16*sum(x["positive"]+x["negative"] for x in fields(p))
                self.assertEqual(int(r["dst_read_B"]),over)
                self.assertEqual(int(r["dst_write_B"]),over+16*int(case["m"]))
                self.assertEqual(int(r["allocated_B"]),0)
                if name!="price" and not over:
                    for k in ("left_B","work_B","insns","work_read_B","work_write_B"):
                        self.assertEqual(r[k],full[c,"price"][k],(c,name,k))


if __name__=="__main__":
    unittest.main()
