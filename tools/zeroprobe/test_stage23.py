"""Exercise setup-specific eligibility with no USB connection."""
import unittest

from analyze import checks, FOCUS, setup_pairs
from build_probe import method_names
from effects import setup_bands


def sample():
    cases,runs = [],{}
    for profile in ("all2","front8","patch8","spread8"):
        name = "switch23-"+profile+"-1021"
        methods = []
        for label in method_names("stage23"):
            methods.append(dict(method=label,left=2100,allocated=4100 if label=="one" else 3100))
            for rnd in range(1,5):
                for j in (1,2):
                    for o in (0,1):
                        us = 800 if label=="chunk-one" else 1000
                        runs[name,label,rnd,j,o] = dict(reps=10,product_midr=0x410fb767,product_cachetype=1,
                                                        product_us=10000,product_cycles=7000000,product_flags=0,
                                                        setup_us=us,setup_cycles=700*us,setup_flags=0)
        cases.append(dict(case=name,m=1021,methods=methods))
    return cases,runs


class Preparation(unittest.TestCase):
    def test_ratios(self):
        cases,run = sample()
        audit = checks("stage23",cases,1,run)
        self.assertEqual((audit["bad"],audit["setup_bad"],audit["repeat"]),(0,0,0))
        rows = list(setup_pairs(cases,[run,run],True))
        self.assertEqual(len(rows),len(FOCUS["stage23"].split())*len(cases))
        self.assertEqual((rows[0]["result"],rows[0]["speed2"],rows[0]["us1"]),("faster","1.250000","800.000000"))
        summary = setup_bands(rows,2)
        self.assertEqual((summary[0]["faster"],summary[0]["less_arena"],summary[0]["same_left"]),(4,4,4))
        self.assertTrue(all(x["result"]=="held" for x in setup_pairs(cases,[run,run],False)))

    def test_missing_and_order(self):
        cases,run = sample()
        c = cases[0]["case"]
        run[c,"one",1,1,0]["setup_us"] = 0
        meta = checks("stage23",cases,1,run)
        self.assertEqual((meta["setup_bad"],meta["repeat"]),(1,0))
        row = next(setup_pairs(cases,[run,run],True))
        self.assertEqual((row["speed1"],row["result"]),("","held"))
        for key,v in run.items():
            if key[:2]==(c,"one"):
                us = 1500 if key[-1] else 700
                v.update(setup_us=us,setup_cycles=700*us)
        checks("stage23",cases,1,run)
        row = next(setup_pairs(cases,[run,run],True))
        self.assertGreater(float(row["speed1"]),1.05)
        self.assertEqual(row["result"],"held")

    def test_replication_gate(self):
        cases,run = sample()
        n = len(run)*15//100
        for j,v in enumerate(run.values()):
            if j<n-1:
                v.update(setup_us=199,setup_cycles=139300)
            if j==n-1:
                v.update(setup_us=200,setup_cycles=140000)
                last = v
        self.assertEqual(checks("stage23",cases,1,run)["repeat"],0)
        last["setup_cycles"] = 143000
        meta = checks("stage23",cases,1,run)
        self.assertEqual((meta["setup_bad"],meta["setup_drift"],meta["bad"],meta["repeat"]),(n,1,0,1))
        last.update(setup_cycles=140000,setup_flags=0x100)
        self.assertEqual(checks("stage23",cases,1,run)["repeat"],1)


if __name__=="__main__":
    unittest.main()
