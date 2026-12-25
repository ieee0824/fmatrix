"""Reject mismatches even if the three old/new pairs agree."""
import unittest

import price_common as pc
import screen_common as sc


class Screen(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = sc.archive()

    def test_subset(self):
        self.assertEqual(len(self.refs), 34)
        self.assertEqual(len(sc.screen.NAMES), 7)
        self.assertEqual(sum(28*int(x["m"]) for x in self.refs.values()), 874664)
        self.assertEqual(sum(int(x["cert"]["steps"]) < int(x["cert"]["base_steps"])
                             for x in self.refs.values()), 9)

    def test_memory(self):
        for ref in self.refs.values():
            plan = {k: pc.memory(ref, sc.REFERENCE.get(k, k)) for k in sc.screen.NAMES[:-1]}
            plan["share-cert"] = sc.sc.memory(ref["cert"])
            sc.check_plan(plan, ref)
            for k in plan:
                with self.assertRaises(ValueError):
                    sc.check_plan(plan | {k: (0, 0)}, ref)
        with self.assertRaises(ValueError):
            sc.check_plan({k: (0, 0) for k in sc.screen.NAMES}, self.refs["loop-112"])

    def test_costs(self):
        ref = self.refs["bcsstk14-binary"]
        cert = ref["cert"]
        sample = dict(method="share-cert", case=ref["case"], phase="fresh", m=int(ref["m"]),
                      work_read_B=8*int(cert["refs"]), dst_write_B=16*int(ref["m"]), dst_read_B=0,
                      read_B=10**6, write_B=10**6, insns=194537)
        sc.check_traffic(sample, ref)
        for field in ("insns", "work_read_B", "read_B", "write_B", "dst_write_B"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                sc.check_traffic(sample | {field: 0}, ref)


if __name__ == "__main__":
    unittest.main()
