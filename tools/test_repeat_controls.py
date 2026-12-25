"""Check identity, failed load probes and sign reversals independently of the host results."""
import unittest

import repeat_controls as repeat


def sample(study, speed, stable=None, enough=True):
    row = dict(study=study, method="dense", reference="csr", case="case-"+study, speed=speed,
               enough=int(enough), min_window=1.01, stable=(stable or speed) if enough else "NA",
               left_B=100, work_B=32, ref_left_B=64, ref_work_B=0,
               m="2", k="8", n="4", inputs="x", answer="y")
    return row | dict(strong=int(repeat.budget.strong(row)))


class Repeat(unittest.TestCase):
    def test_equivalence_ignores_name_but_checks_all_shapes_and_hashes(self):
        r = sample("a", 1.1)
        def key(name, row):
            return {key for key, _ in repeat.keys("raw", {name: row})}
        first = key("one", r)
        self.assertTrue(first)
        self.assertEqual(first, key("two", r))
        for k in repeat.DATA:
            self.assertFalse(first & key("one", r | {k: "different"}))

    def test_only_the_diagonal_pair_can_collapse(self):
        r = sample("a", 1.1)
        labels = ["bcsstm11-sign", "bcsstm11-binary"]
        rows = list(repeat.keys("offers", dict.fromkeys(labels, r)))
        self.assertEqual({name for _, name in rows}, {"bcsstm11-binary"})
        with self.assertRaisesRegex(ValueError, "duplicate"):
            list(repeat.keys("offers", dict.fromkeys(["p", "q"], r)))

    def test_distinct_studies_must_use_the_same_storage(self):
        a, b = sample("a", 1.1), sample("b", 1.2)
        for rows in ([a], [a, a], [a, b, a]):
            with self.assertRaisesRegex(ValueError, "distinct"):
                repeat.summarize(rows)
        for field in repeat.SIZES:
            with self.assertRaisesRegex(ValueError, "footprint"):
                repeat.summarize([a, b | {field: b[field]+1}])

    def test_load_rejection_does_not_erase_raw_reversal(self):
        a, b = sample("a", 1.12), sample("b", 0.9, enough=False)
        s = repeat.summarize([a, b])
        self.assertEqual((s["flip"], s["stable_flip"], s["all_enough"], s["all_strong"]), (1, "NA", 0, 0))
        t = repeat.summarize([a, sample("c", 1.06, 0.99)])
        self.assertEqual((t["flip"], t["stable_flip"], t["all_enough"], t["all_strong"]), (0, 1, 1, 0))
        total = repeat.combine([s, t])
        self.assertEqual((total["problems"], total["observations"], total["all_enough"],
                          total["flip"], total["stable_flip"]), (2, 4, 1, 1, 1))

    def test_equal_to_one_is_not_a_reversal_or_a_win(self):
        a, b = sample("a", 1.05), sample("b", 1.26)
        s = repeat.summarize([a, b])
        self.assertEqual((s["all_faster"], s["all_strong"], s["spread"]), (1, 1, "1.20000000"))
        tied = repeat.summarize([a, sample("c", 1)])
        self.assertEqual((tied["flip"], tied["all_strong"], tied["all_faster"]), (0, 0, 0))


if __name__ == "__main__":
    unittest.main()
