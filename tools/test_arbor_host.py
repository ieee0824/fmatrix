"""Synthetic load and schedule checks without a live timer or private inputs."""
import unittest

from arbor_host import BASE, KEYS, SPROUT, audit, combine, order, paired, read


class Host(unittest.TestCase):
    def setUp(self):
        self.cases = read(BASE/"cases.csv")
        self.rows = [dict(zip(KEYS,map(str,key)),reps="4",wall_ns="4000000",cpu_ns="3999000",
                          control_before_ns="1000",control_after_ns="1100",allocated_B="4096",
                          go="test",os="test",arch="test") for key in order(self.cases,1)]

    def test_sprout_roster(self):
        for i in range(1,7):
            rows = [dict(self.rows[0],**dict(zip(KEYS,map(str,k)))) for k in order(self.cases,i,SPROUT)]
            stats,a = audit(self.cases,rows,i,SPROUT)
            self.assertEqual((stats["samples"],stats["eligible"]),(2016,252))
            self.assertEqual(sum(x["accepted"] for x in paired(self.cases,a,a,SPROUT)),252)
            with self.assertRaises(ValueError):
                audit(self.cases,rows,i)
            rows[1]["method"] = rows[0]["method"]
            with self.assertRaises(ValueError):
                audit(self.cases,rows,i,SPROUT)

    def test_zero_bytes(self):
        rows = [dict(self.rows[0],**dict(zip(KEYS,map(str,k)))) for k in order(self.cases,1,SPROUT)]
        def set_zero(case,method):
            next(r for r in rows if r["case"]=="arbor-corpus-"+case and r["method"]==method)["allocated_B"]="0"
        set_zero("uci-tic","extend")
        audit(self.cases,rows,1,SPROUT)
        set_zero("mnist-2","extend")
        with self.assertRaises(ValueError):
            audit(self.cases,rows,1,SPROUT)
        for r in rows:
            r["allocated_B"]="1"
        set_zero("uci-tic","joined")
        with self.assertRaises(ValueError):
            audit(self.cases,rows,1,SPROUT)
        self.rows[0]["allocated_B"]="0"
        with self.assertRaises(ValueError):
            audit(self.cases,self.rows,1)

    def test_roundtrip(self):
        stats,scores = audit(self.cases,self.rows,1)
        self.assertEqual((stats["flagged"],stats["eligible"]),(0,210))
        table = paired(self.cases,scores,scores)
        self.assertEqual({x["representative_ns"] for x in table},{"1000000.000"})
        self.assertEqual({x["ok_reverse1"] for x in table},{4})
        self.assertEqual({x["ok_forward2"] for x in table},{4})

    def test_repeat(self):
        def obs(ns):
            return [dict(case="a",method="center",band="public",accepted=int(ns is not None),
                         representative_ns="" if ns is None else str(ns))]
        def together(*xs):
            return combine([obs(x) for x in xs])[0]
        self.assertEqual(together(None,None)["status"],"missing")
        self.assertEqual(together(None,100)["representative_ns"],"100.000")
        self.assertEqual(together(110,100,101)["representative_ns"],"101.000")
        self.assertEqual(together(110,100)["representative_ns"],"105.000")
        self.assertEqual(together(111,100)["status"],"drift")
        self.assertEqual(together(111,100,100)["representative_ns"],"")
        with self.assertRaises(ValueError):
            combine([obs(105),[dict(obs(105)[0],case="b")]])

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
