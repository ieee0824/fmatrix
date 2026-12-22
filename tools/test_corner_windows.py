import unittest

from corner_windows import schedule,validate_counts


class CornerTest(unittest.TestCase):
    def test_counts(self):
        # u=v=3, k=4. Both have one list of length four, two singles.
        validate_counts("sharp",3,4,3,6,6,18,18,12)
        with self.assertRaises(ValueError):
            validate_counts("random",3,4,3,6,6,18,18,11)
        with self.assertRaises(ValueError):
            validate_counts("odd",3,3,3,7,7,21,21,21)
        validate_counts("odd",3,3,3,7,7,21,21,19)
        validate_counts("gaps1",4,7,5,3,4,12,12,12)
        with self.assertRaises(ValueError):
            validate_counts("gaps1",4,7,5,3,4,12,12,11)

    def test_balanced_schedule(self):
        seen=set()
        for study in ("corners","corners-repeat"):
            jobs=list(schedule(study))
            self.assertEqual(len(jobs),4*29)
            for w in range(4):
                cases={j["case"] for j in jobs if j["window"]==w}
                self.assertEqual(len(cases),29)
            for j in jobs:
                self.assertNotIn(j["order"],seen)
                seen.add(j["order"])
                self.assertEqual(j["case"].startswith("gaps"),"gaps" in j["methods"].split(","))
