import unittest

from tern_confirm import combine, LABELS, RULES


def sample(case, result, raw="1", clean="1"):
    row = dict(case=case, n="1", phase="mul", method="fringe", reference="fringe128", raw=raw)
    for rule in RULES:
        row[rule] = clean if result != "insufficient" else ""
        row[rule+"_result"] = result
    return row


def cross(first, second):
    key = ("mul", "all", 0, "fringe", "fringe128")
    return list(combine({key: first}, {key: second}))


class ConfirmTest(unittest.TestCase):
    def test_matched_and_all(self):
        a = [sample("a", "faster", "2", "1.7"), sample("b", "insufficient", "0.4"),
             sample("c", "held", "1", "1")]
        b = [sample("b", "slower", "0.8"), sample("a", "faster", "3", "2"),
             sample("c", "insufficient", "0.6")]
        for r in cross(a, b):
            self.assertEqual((r["common"], r["only1"], r["only2"], r["insufficient"]), (1, 1, 1, 2))
            self.assertEqual((r["all1"], r["all2"]), ("1.000000", "0.800000"))
            self.assertEqual((r["same1"], r["clean1"]), ("2.000000", "1.700000"))
            self.assertEqual((r["same2"], r["clean2"]), ("3.000000", "2.000000"))
            self.assertEqual(r["faster"], 1)

    def test_all_decisions_and_separate_filters(self):
        a = [sample(str(i), x) for i, x in enumerate(
            ("faster", "slower", "held", "held", "slower", "insufficient"))]
        b = [sample(str(i), x) for i, x in enumerate(
            ("faster", "slower", "held", "slower", "faster", "faster"))]
        a[0]["local_result"] = "slower"
        out = {r["rule"]: r for r in cross(a, list(reversed(b)))}
        for k in LABELS:
            self.assertEqual(out["series"][k], 1)
        self.assertEqual(out["local"]["opposite"], 2)
        r = cross([a[-1]], [b[-1]])[0]
        self.assertEqual((r["common"], r["same1"], r["clean2"]), (0, "", ""))

    def test_rejects_changed_inputs(self):
        a, b = sample("a", "held"), sample("b", "held")
        for bad in ([a, a], [b], [], [dict(a, n="2")], [dict(a, series="")],
                    [dict(a, local_result="typo")]):
            with self.assertRaises(ValueError):
                cross([a], bad)


if __name__ == "__main__":
    unittest.main()
