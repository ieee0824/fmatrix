import unittest
from single import collect, summarize


def data(count=6):
    for i in range(count):
        for d in (0, 1):
            for j, name in enumerate(("ref", "test")):
                t = 100000 if j == 0 else 50000
                # A clock change between the two positions cancels
                # across the reversed order.
                t *= 1+(j ^ d)
                yield dict(case="x", seed=1, order_seed=2, method=name,
                           pair=i, position=j ^ d, wall_ns=t, cpu_ns=t,
                           probe_reps=1, pre_ns=100, post_ns=100, reps=1,
                           **{"pass": d})


class AuditTest(unittest.TestCase):
    def test_order_and_flags(self):
        rows = list(data())
        rows[0]["cpu_ns"] //= 2
        rows[5]["post_ns"] = 120
        rows[8].update(pre_ns=130, post_ns=130)
        r = list(summarize(collect(rows), "ref"))[1]
        self.assertEqual(r["pairs"], 6)
        self.assertEqual(r["speed"], 2.)
        self.assertEqual(r["clean"], 4)
        self.assertEqual(r["stable"], 3)
        self.assertEqual(r["verdict"], "faster")

    def test_inconsistent(self):
        rows = list(data())
        with self.assertRaises(ValueError):
            collect(rows[:-1])
        with self.assertRaises(ValueError):
            collect(rows+rows)
        rows[2]["position"], rows[3]["position"] = 0, 1
        with self.assertRaises(ValueError):
            collect(rows)

    def test_pads(self):
        rows = list(data())
        for r in rows:
            r["method"] = "16x4-p0" if r["method"] == "ref" else "16x4-p32"
        result = list(summarize(collect(rows), "padding"))
        self.assertEqual(result[1]["reference"], "16x4-p0")
        self.assertEqual(result[1]["speed_clean"], 2)


if __name__ == "__main__":
    unittest.main()
