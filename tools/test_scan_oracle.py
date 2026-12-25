"""Exhaustive interval charges and the exceptional count marker."""
import itertools
import unittest

import contest_arm as arm
import contest_native as nt
import scan_common as sc
import scan_oracle as oracle


class FollowUp(unittest.TestCase):
    def test_partition(self):
        # Every cut set, using explicit sets and both endpoint degrees.
        for masks in itertools.product(range(4), repeat=5):
            rows = [{i for i in range(2) if mask >> i & 1} for mask in masks]
            for rev in (False, True):
                trials = []
                for split in range(16):
                    cuts = [0]+[j+1 for j in range(4) if (split>>j)&1]+[5]
                    reads = 0
                    for a, b in zip(cuts, cuts[1:]):
                        reads += min(len(rows[a]), len(rows[b-1])) if rev else len(rows[a])
                        reads += sum(len(rows[i]^rows[i-1]) for i in range(a+1, b))
                    n = len(cuts)-1
                    trials.append((2*(5+reads+2*n), reads, n))
                result = oracle.partition(rows, rev)
                self.assertEqual(tuple(result[k] for k in ("B", "reads", "spans")), min(trials))

    def test_program_limits(self):
        data = sc.read_controls()
        self.assertEqual(int(data["nested-desc"]["both_reads"]), 128)
        self.assertEqual(int(data["nested-desc"]["forward_reads"]), 255)
        self.assertTrue(all(int(data["scan-"+op]["both_wide"]) > 0
                            for op in ("255-255", "256-4", "4-256")))
        self.assertEqual(int(data["lock-700"]["both_reads"]), 1353)
        self.assertEqual(len(data), 90)

    def test_traffic(self):
        q = {"classes": 4, "records": 7, "both_reads": 4}
        r = dict(phase="fresh", case="x", method="scan-both", m=7, k=16, work_B=192,
                 work_read_B=176, dst_read_B=0, dst_write_B=112)
        arm.extra_traffic(r, {"x": q})
        for change in ({"work_B": 196}, {"work_read_B": 160}, {"dst_read_B": 16}):
            with self.assertRaises(ValueError):
                arm.extra_traffic(r | change, {"x": q})
        r.update(method="route-rebase", k=8196, work_B=0, work_read_B=0, dst_read_B=144, dst_write_B=240)
        arm.extra_traffic(r, {})
        with self.assertRaises(ValueError):
            arm.extra_traffic(r | {"dst_write_B": 256}, {})

    def test_comparison_groups(self):
        seeds = set()
        for mode in nt.SEEDS:
            refs = nt.archive(mode)
            for job in nt.schedule(refs, mode):
                self.assertNotIn(job["order_seed"], seeds)
                seeds.add(job["order_seed"])
            if mode != "contest":
                for native in (False, True):
                    pairs = sc.comparisons(mode, native)
                    self.assertEqual(len(set(pairs)), len(pairs))
                    for trial, ref in pairs:
                        self.assertIn(trial, sc.names(mode, native))
                        self.assertIn(ref, sc.names(mode, native))
                        self.assertNotEqual(trial, ref)


if __name__ == "__main__":
    unittest.main()
