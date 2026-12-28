"""Disallow favorable reordering, missing reversals or mixed clock conclusions."""
from fractions import Fraction
import unittest

import tern_host as h


class HostTrials(unittest.TestCase):
    def setUp(self):
        self.panels = h.fixtures()
        self.rows = []
        for k in h.schedule(self.panels,1):
            r = dict(zip(h.KEYS,map(str,k),strict=True))
            t = 1000 if r["method"]=="shared" else 2000
            r.update(go="synthetic",os="test",arch="test",reps=10,cpu_ns=t,wall_ns=t,
                     control_before_ns=5000,control_after_ns=5000,allocated_B=100)
            self.rows.append(r)

    def test_order(self):
        self.assertEqual(len(self.rows),3136)
        for pos in range(0,len(self.rows),14):
            z = self.rows[pos:pos+14]
            self.assertEqual([r["method"] for r in z[:7]],[r["method"] for r in z[13:6:-1]])
            self.assertEqual(len({r["case"] for r in z}),1)
        for items in (self.rows[1:],self.rows+[self.rows[0]],self.rows[::-1]):
            with self.assertRaises(ValueError):
                h.audit(self.panels,1,items)

    def test_rejections(self):
        r = self.rows[0]
        key = r["case"],r["method"]
        s = [x for x in self.rows if (x["case"],x["method"])==key]
        s[0]["control_before_ns"] = 5501
        s[1]["wall_ns"] *= 2
        stats,groups = h.audit(self.panels,1,self.rows)
        self.assertEqual((stats["flags"],stats["gap"],stats["busy"]),(2,1,1))
        self.assertTrue(groups[key]["ok"])
        s[2]["control_after_ns"] = 5600
        _,bad = h.audit(self.panels,1,self.rows)
        self.assertFalse(bad[key]["ok"])
        with self.assertRaises(ValueError):
            h.compare(self.panels,[bad])

    def test_clocks_and_extrema(self):
        target = next(r for r in self.rows if r["method"]=="shared")
        target["wall_ns"] *= 4
        _,run = h.audit(self.panels,1,self.rows)
        data = h.compare(self.panels,[run]*4)
        self.assertEqual(len(data["paired"]),224)
        self.assertEqual(len(data["costs"]),1568)
        r = data["paired"][0]
        self.assertEqual((r["clean_result"],r["all_result"],r["span_result"]),
                         ("faster","faster","held"))
        self.assertEqual(h.direction(Fraction(21,20),2),"held")
        self.assertEqual(h.direction(Fraction(1,2),Fraction(20,21)),"held")
        one = run[self.panels[0]["case"],"shared"]
        one["clean"] = (Fraction(100),Fraction(200))
        self.assertEqual(h.compare(self.panels,[run]*4)["paired"][0]["clean_result"],"held")
        one["ok"] = 0
        self.assertEqual(h.compare(self.panels,[run]*4)["paired"][0]["clean_result"],"excluded")


if __name__=="__main__":
    unittest.main()
