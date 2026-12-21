from pathlib import Path
import unittest

from match_audit import compare, forecasts


class MatchAudit(unittest.TestCase):
    def setUp(self):
        self.plan = forecasts(Path("results"))["mnist", "1024", "784", "1024"]
        self.data = []
        for rd in range(-1, 6):
            for method, prefix, us in (("pair8", "pair", 110), ("pair8-match", "match", 100)):
                self.data.append(dict(self.plan, method=method, round=rd, max_error=0,
                                      version=24, overflow=0, midr="410fb767", cache_type="1d152152",
                                      crc=self.plan[prefix+"_crc"], reps=1, device_us=us,
                                      cycles=us*700, l1d_miss=10,
                                      request_bytes=24+int(self.plan[prefix+"_bytes"])))

    def test_ratio(self):
        self.assertEqual(compare(self.plan,self.data)[-5:],
                         ("1.10000", "1.10000", "1.10000", "1.10000", "1.00000"))

    def test_reject(self):
        for field,value in (("crc","bad"), ("version",23), ("request_bytes",0),
                            ("device_us",1), ("round",0), ("overflow",256), ("n","1")):
            changed = [r.copy() for r in self.data]
            changed[-1][field] = value
            if field == "device_us":
                self.assertNotEqual(compare(self.plan,changed)[-3], "1.10000")
            else:
                with self.assertRaises(ValueError):
                    compare(self.plan, changed)


if __name__ == "__main__":
    unittest.main()
