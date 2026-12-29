"""Exercise the frozen shape list and both aligned directions of each scan."""
import unittest
from datetime import datetime,timedelta,timezone

from tern_classify import METHODS,PAIRS,audit,bands,profile


class ClassifyTrial(unittest.TestCase):
    def test_input_counts(self):
        rows = list(profile().values())
        self.assertEqual([i for i,_ in rows],list(range(132)))
        for label,n in (("complete",74),("scalar-all",73),("sparse",36)):
            self.assertEqual(sum(label in bands(p) for _,p in rows),n)

    def test_schedule(self):
        rows = []
        t = datetime(2026,12,29,tzinfo=timezone.utc)
        for case,(ix,p) in profile().items():
            for j in range(PAIRS):
                for side in (0,1):
                    for pos,m in enumerate(METHODS[::1-2*side]):
                        rows.append(dict(p,case=case,phase="pack",series="1",per_rep="1",
                            order_seed=str(971+ix),method=m,pair=str(j),position=str(pos),
                            start=t.isoformat(),reps="1",probe_reps="4",pre_ns="400",
                            post_ns="400",wall_ns="100",thread_ns="100",cpu_ns="100",
                            work_B="0",left_B=p["payload_B" if m=="pack" else "linear_B"],
                            **{"pass":str(side)}))
                        t += timedelta(microseconds=1)
        rows[0]["pre_ns"]="460"
        rows[-1]["thread_ns"]="94"
        groups,r = audit(rows,1)
        self.assertEqual((len(groups),r["count"],r["flagged"],r["thread"],r["probe"]),
                         (132,25344,2,1,1))
        for key,value in (("order_seed","0"),("position","1"),("sha256","0"*64),("work_B","4"),
                          ("left_B","0"),("pre_ns","0"),("start",t.isoformat())):
            old = rows[0][key]
            rows[0][key]=value
            with self.subTest(key=key),self.assertRaises(ValueError):
                audit(rows,1)
            rows[0][key]=old


if __name__=="__main__":
    unittest.main()
