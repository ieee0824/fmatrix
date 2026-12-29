"""Test separated visits, position metadata and row-major costing."""
from collections import Counter
import re
import unittest

from tern_patch_repeat import (CONTRASTS,SIZES,audit,contrast,coverage,independent,
                               medians,metadata,scored)
from tern_patch_visits import FAMILIES,FIRST,NAMES,PAIRS,PASSES,PHASES,RATES,order,pattern,phases
from tern_product import patch_profile


def dummy(bad,t=100):
    return dict(flag=bad,flags=(False,False,bad),thread_ns=t,wall_ns=t,cpu_ns=t,
                reps=1,per_rep=1,probe_reps=1,pre_ns=10,post_ns=10)


class Rotate(unittest.TestCase):
    def test_roster(self):
        book=patch_profile()
        kept={k for k,(_,r) in book.items() if r["band"] in RATES}
        for phase in PHASES:
            census=metadata(phase,book)
            self.assertEqual({c for c,n in census},kept)
        for name in FAMILIES:
            cases=[c for c in book if re.fullmatch(pattern(name),c)]
            self.assertEqual(len(cases),SIZES[name])
            for c in cases:
                self.assertIn((c,name),census)
            kept.difference_update(cases)
            for s in CONTRASTS:
                a,b,names=contrast(s,name)
                self.assertEqual(len(set(names)),len(names))
                self.assertTrue(set(names)<=set(NAMES+[name]))
        self.assertFalse(kept)
        self.assertEqual(len(CONTRASTS),len(set(CONTRASTS)))

    def test_rotation(self):
        visits=range(FIRST,FIRST+PASSES)
        self.assertEqual(len({tuple(order(i)) for i in visits}),6)
        for i in range(3):
            self.assertEqual(Counter(order(j)[i] for j in visits),dict.fromkeys(FAMILIES,4))
        self.assertEqual(Counter(phases(j)[0] for j in visits),dict.fromkeys(PHASES,6))

    def test_joint_and_exemption(self):
        names=("pairfix","dense","pinned","row8")
        g={(p,d):{n:dummy(n=="row8" and p>=PAIRS,200 if n!="pairfix" else 100)
                  for n in names} for p in range(PAIRS*PASSES) for d in (0,1)}
        result,visits=scored(g,names)
        self.assertEqual(visits,dict(series=1,local=PASSES,common=1))
        self.assertFalse(result["series"])
        self.assertEqual(result["raw"],(2,2,2))
        self.assertEqual(result["local"],(2,2,2))
        full,_=medians(g,names,False)
        self.assertNotIn(("clean","wall_ns"),full)
        waived,count=medians(g,names,True)
        self.assertEqual(count,PASSES)
        self.assertEqual(waived["clean","wall_ns"],(100,200,200,0))
        g[PAIRS,0]["row8"]=dummy(False,30)
        self.assertEqual(coverage(g,names)["series"],1)
        g[PAIRS,1]["row8"]=dummy(False,30)
        self.assertEqual(coverage(g,names)["series"],2)
        self.assertTrue(scored(g,names)[0]["series"])

    def test_intersection(self):
        rows=[dict(phase="mul",case="c",method="pairfix",n=1,reference=ref,
                   series_result=state,local_result="faster",common_result="insufficient")
              for ref,state in zip(("all8","dense","row8","spec"),
                                   ("insufficient","faster","held","faster"),strict=True)]
        record,=independent(rows)
        self.assertEqual(record["series_joint"],"insufficient")
        self.assertEqual(record["series_separate"],"held")
        rows[-1]["series_result"]="slower"
        self.assertEqual(next(independent(rows))["series_separate"],"slower")
        with self.assertRaises(ValueError):
            audit([],{},{},"mul",4)


if __name__=="__main__":
    unittest.main()
