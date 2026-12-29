import unittest

from tern_fold import ROSTER, contrasts, geometry, layout


class FoldChecks(unittest.TestCase):
    def test_design(self):
        self.assertEqual(len(ROSTER),28)
        self.assertEqual(len(set(ROSTER)),len(ROSTER))
        for band,count in (("first",7),("edges",31),("extend",4)):
            variants=layout(band)
            self.assertEqual(len(variants),count)
            pairs=list(contrasts(band))
            self.assertEqual(len(pairs),len(set(pairs)))
            self.assertIn(("alias","f0_d0"),pairs)
            if band!="first":
                self.assertIn(("f0_d0","s0_d0_w0"),pairs)
                self.assertIn(("f0_d0","v0_d0_w0"),pairs)
                self.assertIn(("v0_d0_w0","s0_d0_w0"),pairs)
            for a,b in pairs:
                self.assertNotEqual(a,b)
                self.assertIn(a,variants)
                self.assertIn(b,variants)

    def test_costs(self):
        i=ROSTER.index(("edges",2040,384))
        row=dict(band="edges",case="edges-2040x384x2",m=2040,k=384,n=2,
                 seed=2026122807,series=2,order_seed=1942+i,per_rep=192,reps=1,
                 method="s64_d16320_w0",left_B=195840,work_B=16320,order=0,
                 phase="mul",left_mod=64,dst_mod=16320,tmp_mod=0,sha256="11"*32)
        previous={}
        geometry(row,2,previous)
        for key in ("left_mod","dst_mod","tmp_mod","per_rep","reps","work_B","left_B","order_seed","order"):
            with self.assertRaises(ValueError):
                geometry({**row,key:row[key]+1},2,previous)
        geometry(dict(row,method="f64_d16320",work_B=0,tmp_mod=-1),2,previous)
        with self.assertRaises(ValueError):
            geometry(dict(row,sha256="22"*32),2,previous)


if __name__=="__main__":
    unittest.main()
