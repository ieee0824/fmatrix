"""Strict comparisons and independent coverage of the two masks."""
import unittest

from arbor_host import BASE, SPROUT, combine, read
from sprout_host_report import compare, summary


class Report(unittest.TestCase):
    def test_comparison(self):
        def series(speed):
            return [dict(case=c["case"],band=c["band"],method=m,accepted=1,
                         representative_ns=str(speed.get(m,100)),allocated_B1="64",allocated_B2="128")
                    for c in read(BASE/"cases.csv") for m in SPROUT]
        a = series({"quick":2000,"sized":2100,"joined":92,"center":2206})
        b = series({"quick":1999,"sized":2100,"joined":96,"center":2210})
        def scores():
            xs = compare(combine([a,b]),[a,b])
            return {(r["band"],r["method"],r["reference"]):r for r in summary(xs)}
        t = scores()
        self.assertEqual(t["public","quick","sized"]["held"],14)
        self.assertEqual(t["all","sized","center"]["faster"],42)
        self.assertEqual(t["all","combined","quick"]["faster"],42)
        self.assertEqual(t["all","joined","combined"]["held"],42)
        self.assertEqual(t["public","joined","quick"]["method_B"],"1344.000")
        a[1]["accepted"] = 0
        self.assertEqual(scores()["all","quick","sized"]["one_pair"],1)
        b[1]["accepted"] = 0
        self.assertEqual(scores()["public","quick","sized"]["excluded"],1)
        b[2]["representative_ns"] = "1500"
        self.assertEqual(scores()["public","quick","center"]["excluded"],1)


if __name__=="__main__":
    unittest.main()
