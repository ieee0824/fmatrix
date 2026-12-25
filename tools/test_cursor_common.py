"""Isolate pointer traffic, the header counter and the obsolete Go adapter."""
import unittest

import contest_native as runner
import cursor_common as cu
import cursor_report as cr
import price_common as pc
import guard_common as gd


class CursorTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.refs = cu.archive()

    def test_modes(self):
        self.assertEqual(len(self.refs), 24)
        for native in (False, True):
            names = runner.names("cursor", native)
            self.assertEqual(len(names), 10+native)
            self.assertEqual(len(cu.controls(native)), 7+3*native)
            self.assertEqual("cursor-reg" not in names, native)
            pairs = runner.comparisons("cursor", native)
            self.assertEqual(len(pairs), 10 if native else 16)
            self.assertEqual(len(set(pairs)), len(pairs))
            self.assertTrue(all(a != b and a in names and b in names for a, b in pairs))

    def test_total_vs_array(self):
        r = gd.archive()["guard-1-10x2"]
        for m, answer in [
                ("share-direct", (548, 394, 268, 180, 108)),
                ("share-256", (406, 444, 316, 236, 148))]:
            result = pc.fresh_counters(r, m)
            self.assertEqual(tuple(result.values()), answer)
            row = result | dict(case=r["case"], method=m)
            for field in result:
                with self.subTest(field=field), self.assertRaises(ValueError):
                    pc.check_counters(row | {field: row[field]+1}, result)

    def test_selection_and_adapter(self):
        def predicted(r, adapter):
            plans = {}
            for m in cu.cursor.NAMES:
                fresh = dict.fromkeys(("retained_B", "work_B", "dst_read_B", "dst_write_B", "work_read_B"), 0)
                if m in cu.MATCHED:
                    fresh.update(cu.counters(r, m, adapter))
                else:
                    fresh.update(dict.fromkeys(cr.FIELDS, 1))
                plans[m] = {"fresh": fresh | {"method": m, "case": r["case"]}}
            return plans

        for r in self.refs.values():
            new, old = predicted(r, False), predicted(r, True)
            cr.verify_adapter(new, old)
            out = cr.inspect(r, new)
            self.assertLessEqual(out["selected_insns"], out["merge_insns"])
            self.assertLessEqual(out["selected_B"], out["merge_B"])
            old["cursor-reg"]["fresh"]["insns"] -= 1
            with self.assertRaises(ValueError):
                cr.verify_adapter(new, old)

    def test_limits(self):
        for r in self.refs.values():
            h = int(r["slots"])
            hr, hd = pc.detail(r, pc.choice(r))[5:7]
            l = int(r["selected_large"])
            base = cu.counters(r, "prune-choice")
            merged = cu.counters(r, "cursor-merge")
            fast = cu.counters(r, "cursor-reg")
            old = cu.counters(r, "cursor-reg", True)
            total = lambda row: row["read_B"]+row["write_B"]
            self.assertEqual((base["insns"]-merged["insns"], total(base)-total(merged)),
                             (4+2*hr, 16+8*hr))
            self.assertEqual((merged["insns"]-fast["insns"], total(merged)-total(fast)),
                             (1+h+2*hd-7*l, 4+4*h-8*l))
            self.assertEqual((old["insns"]-fast["insns"], total(old)-total(fast)), (30, 108))
        # With exclusively long nonempty chunks, retaining the end pointer
        # can lose despite an unchanged number of arithmetic operations.
        r = self.refs["cursor-endpoint"]
        base, merged, fast = (cu.counters(r, m) for m in ("prune-choice", "cursor-merge", "cursor-reg"))
        self.assertEqual(fast["insns"]-merged["insns"], 60)
        self.assertGreater(total(fast), total(base))
        with self.assertRaises(ValueError):
            cu.validate(r | {"raw_large": "0"})
        with self.assertRaises(ValueError):
            cu.validate(r | {"selected_mixed": "1"})


if __name__ == "__main__":
    unittest.main()
