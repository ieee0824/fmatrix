"""Synthetic load and schedule checks without a live timer or private inputs."""
import unittest

from arbor_host import BASE, KEYS, audit, order, paired, read


class Host(unittest.TestCase):
    def setUp(self):
        self.cases = read(BASE/"cases.csv")
        self.rows = [dict(zip(KEYS,map(str,key)),reps="4",wall_ns="4000000",cpu_ns="3999000",
                          control_before_ns="1000",control_after_ns="1100",allocated_B="4096",
                          go="test",os="test",arch="test") for key in order(self.cases,1)]

    def test_roundtrip(self):
        stats,scores = audit(self.cases,self.rows,1)
        self.assertEqual((stats["flagged"],stats["eligible"]),(0,210))
        table = paired(self.cases,scores,scores)
        self.assertEqual({x["representative_ns"] for x in table},{"1000000.000"})
        self.assertEqual({x["ok_reverse1"] for x in table},{4})
        self.assertEqual({x["ok_forward2"] for x in table},{4})

    def test_schedule(self):
        for bad in (self.rows[:-1],self.rows+[self.rows[0]],list(reversed(self.rows))):
            with self.assertRaises(ValueError):
                audit(self.cases,bad,1)

    def test_load(self):
        key = self.rows[0]["case"],self.rows[0]["method"]
        _,before = audit(self.cases,self.rows,1)
        xs = [r for r in self.rows if (r["case"],r["method"])==key]
        xs[0]["control_before_ns"]="1101"
        xs[1]["cpu_ns"]="3780000"
        xs[2]["cpu_ns"]="4210000"
        stats,after = audit(self.cases,self.rows,1)
        self.assertEqual((stats["busy"],stats["gap"],stats["flagged"],stats["eligible"]),(1,2,3,209))
        rows = paired(self.cases,before,after)
        self.assertEqual([r["representative_ns"] for r in rows if not r["accepted"]],[""])

    def test_drift(self):
        _,a = audit(self.cases,self.rows,1)
        _,b = audit(self.cases,self.rows,1)
        b[next(iter(a))]["wall_ns"]="2000000.000"
        self.assertEqual(sum(x["accepted"] for x in paired(self.cases,a,b)),209)


if __name__=="__main__":
    unittest.main()
