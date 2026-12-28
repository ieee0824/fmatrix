import unittest

from tern_payback import CLOCKS, ratios, combine, estimates, references


class Amortized(unittest.TestCase):
    def test_choose_int8_reference(self):
        for alt in ("vec8","tile8","pinned"):
            self.assertEqual(references({"dense",alt,"auto"},"best8"), ("dense",alt))
        self.assertEqual(references({"dense","tile8"},"dense"), ("dense",))
        self.assertEqual(references({"dense","tile8","row8"},"all8"),("dense","tile8","row8"))
        with self.assertRaises(ValueError):
            references({"dense","tile8"},"all8")
        for bad in ({"dense"}, {"vec8"}, {"dense","vec8","tile8"}):
            with self.assertRaises(ValueError):
                references(bad,"best8")

    def test_switch_whole_plan(self):
        p=(4,1,100)
        m=(2,8,1)
        self.assertEqual(ratios(p,m,1),9/6)
        self.assertEqual(ratios(p,m,32),132/68)
        self.assertEqual(ratios(p,m,1,True),1/6)
        with self.assertRaises(ValueError):
            ratios(p,m[:2],2)

    def test_waive_only_row_copy(self):
        from tern_payback import preparation_modes, ROW_ONLY
        for s in ("radix","nine"):
            self.assertEqual(preparation_modes(s,"all8"),(0,1,ROW_ONLY))
            self.assertEqual(preparation_modes(s,"best8"),(0,1))
            self.assertEqual(preparation_modes(s,"b48"),(0,))
        self.assertEqual(preparation_modes("sum2","all8"),(0,1))
        p=(4,80,92,52)
        m=(2,3,1,6)
        self.assertEqual([ratios(p,m,1,f) for f in (0,ROW_ONLY,1)],[58/6,1,1/6])
        self.assertEqual(ratios(p,m,100,ROW_ONLY),192/204)
        with self.assertRaises(ValueError):
            ratios(p[:3],m[:3],1,ROW_ONLY)

    def test_extremes_and_missing_series(self):
        def trial(x):
            return {(rule,clock):x for rule in ("all","clean") for clock in CLOCKS}
        p=[trial((1,4)),trial((1,6))]
        m=[trial((3,5)),trial((3,6)),trial((4,6))]
        self.assertEqual(combine(p,m,2,0)["result"],"faster")
        p[1]["clean","cpu_ns"]=(40,5)
        self.assertEqual(combine(p,m,2,0)["result"],"held")
        del m[0]["clean","thread_ns"]
        r=combine(p,m,2,0)
        self.assertEqual((r["result"],r["clean"]),("insufficient",""))

    def test_filter_both_directions(self):
        group={}
        for i in range(3):
            for h in (0,1):
                group[i,h]={n:dict.fromkeys(CLOCKS,(i+1)*4+h*2) for n in "abc"}
                for r in group[i,h].values():
                    r.update(flag=False,reps=1,per_rep=2)
        group[0,1]["c"]["flag"]=True
        count,out=estimates(group,"abc",3)
        self.assertEqual(count,2)
        self.assertEqual(out["all","cpu_ns"],(4.5,)*3)
        self.assertEqual(out["clean","cpu_ns"],(5.5,)*3)


if __name__=="__main__":
    unittest.main()
