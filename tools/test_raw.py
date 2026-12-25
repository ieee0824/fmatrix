"""Boundary and negative tests for direct-RHS format and corpus controls."""
from collections import Counter
from functools import lru_cache
import unittest

from armprobe import raw
import contest_common as cm
import contest_native as bench
import contest_budget as budget
import raw_common as oracle


class Raw(unittest.TestCase):
    def test_prefix_windows_against_small_unrestricted_cover(self):
        # Exhaustively place windows, including overlaps, without fixing
        # which of the windows should account for an overlapping position.
        for k in (4, 8, 12):
            for mode in (0, 1, 2):
                allowed = []
                for width in range(4, (k if mode == 2 else 4)+1, 4):
                    for start in range(0, k+1-width, 1 if mode else 4):
                        allowed.append((((1 << width)-1) << start, 4+width))

                @lru_cache(None)
                def best(mask):
                    if not mask:
                        return 0
                    bit = mask & -mask
                    answer = 3+best(mask ^ bit)
                    for interval, cost in allowed:
                        if interval & bit:
                            answer = min(answer, cost+best(mask & ~interval))
                    return answer

                for mask in range(1 << k):
                    row = [j for j in range(k) if mask >> j & 1]
                    self.assertEqual(oracle.windows(row)[mode], best(mask))

    def test_modal_cost_for_mixed_single_and_wide(self):
        for n in (1, 2, 3, 4, 127, 128, 129, 65535):
            row = bytes([128])*n+bytes([1])+bytes(65535-n)
            p = oracle.predict(row, 1, len(row))
            direct = 4+3*(n+1)
            self.assertEqual(p["binary"], 0)
            self.assertEqual(p["modal_B"], direct-n+(n > 128))
            self.assertEqual(p["threshold_B"], direct if n < 4 else p["modal_B"])
            self.assertEqual(p["unit_B"], p["csr_B"])
        for width in (4, 65536, 65540):
            p = oracle.predict(bytes([1])*width, 1, width)
            self.assertEqual(p["binary"], int(width <= 65536))
            self.assertEqual(p["modal_B"], 4*((width+65535)//65536)+2*width)
            self.assertEqual(p["threshold_B"], p["modal_B"])
        with self.assertRaises(ValueError):
            oracle.predict(bytes(7), 1, 7)

    def test_names_order_and_sizes(self):
        self.assertEqual(sum(raw.SUITES.values()), 110)
        self.assertEqual(len(bench.names("raw")), 20)
        self.assertEqual(len(raw.NAMES), 17)
        for native in (False, True):
            pairs = Counter(oracle.comparisons(native))
            controls = oracle.controls(native)
            self.assertEqual(len(controls), 8+3*native)
            self.assertFalse(set(controls) & set(oracle.TRIALS))
            self.assertTrue(all(pairs[a, b] == 1 for a in oracle.TRIALS for b in controls))
            self.assertFalse(any(a == b for a, b in pairs))

    def test_zero_payload_case_has_no_ratio(self):
        self.assertEqual(cm.median_ratio([(2, 4), (0, 0)]), "NA")
        self.assertEqual(cm.median_ratio([(2, 4), (3, 0)]), "NA")
        self.assertEqual(cm.median_ratio([(2, 4), (0, 4)]), "0.25000000")
        row = budget.compare("x", ["zero"], dict(x=10, zero=0), dict(x=8, zero=9))
        self.assertEqual((row["under_all"], row["capped_win"]), (0, 1))
        data = budget.summarize({"a": {"suite": "rawedge"}}, [("a", row)])
        self.assertIn(",NA,", data["budget-groups.csv"])

    def test_reject_wrong_zero_and_payloads(self):
        x = dict(case="raw-empty", m=1, k=4, nnz=0, **oracle.predict(bytes(4), 1, 4))
        plans = dict.fromkeys(raw.NAMES, (4, 0))
        plans.update(dense=(16, 128))
        plans.update(dict.fromkeys(oracle.BLANK, (0, 0)))
        oracle.check_plan(plans, x)
        for name in raw.NAMES:
            a, w = plans[name]
            # Payloads of the old octet controls are checked separately.
            if name in ("words-8", "right-paired-8"):
                continue
            with self.assertRaises(ValueError, msg=name):
                oracle.check_plan(plans | {name: (a+1, w)}, x)
        for name in ("ones-or-csr", "flex-run", "modal-four"):
            r = dict(method=name, phase="fresh", m=1, k=4, nnz=1, work_B=0, work_read_B=0,
                     dst_read_B=0, dst_write_B=16, case="test")
            oracle.check_traffic(r)
            for key in ("work_read_B", "work_B", "dst_read_B", "dst_write_B"):
                with self.assertRaises(ValueError):
                    oracle.check_traffic(r | {key: 4})


if __name__ == "__main__":
    unittest.main()
