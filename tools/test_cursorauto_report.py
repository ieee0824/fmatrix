"""Use synthetic counters so the selector audit can run before guest collection."""
import csv
import io
import unittest

import contest_arm as arm
import cursor_common as cu
import cursorauto_report as report
import price_common as pc


class CursorAutoTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        archive = cu.archive()
        cls.refs = {k: archive[k] for k in ("cursor-tail", "cursor-endpoint")}

    def make_rows(self):
        rows = []
        for ref in self.refs.values():
            target = "cursor-merge" if ref["case"] == "cursor-endpoint" else "cursor-reg"
            size, work = pc.memory(ref, pc.choice(ref))
            for method in report.ca.NAMES:
                for phase in arm.c.PHASES:
                    r = dict.fromkeys(arm.HEADER, 0)
                    r.update({k: ref[k] for k in arm.c.BASE})
                    r.update(method=method, phase=phase, arena_B=size+512, retained_B=size,
                             work_B=work, insns=1000+37*(method == "cursor-auto"),
                             read_B=4, write_B=4, l1_rmiss=1)
                    if phase == "fresh":
                        r.update(cu.counters(ref, target if method == "cursor-auto" else method))
                        r.update(dst_write_B=16*int(ref["m"]),
                                 work_read_B=8*pc.detail(ref, pc.choice(ref))[2])
                    r.update(loads=(r["read_B"]+3)//4, stores=(r["write_B"]+3)//4)
                    rows.append(r)
        return rows

    def render(self, rows):
        f = io.StringIO()
        out = csv.DictWriter(f, fieldnames=arm.HEADER)
        out.writeheader()
        out.writerows(rows)
        f.seek(0)
        return report.render(f, self.refs)

    def test_cost_is_not_part_of_product(self):
        files = self.render(self.make_rows())
        d = {r["case"]: r for r in csv.DictReader(io.StringIO(files["decision.csv"]))}
        self.assertEqual(d["cursor-endpoint"]["sustained_from"], "10")
        self.assertEqual(d["cursor-tail"]["sustained_from"], "1")
        for r in csv.DictReader(io.StringIO(files["reuse.csv"])):
            if r["reference"] == d[r["case"]]["select"] and r["method"] == "cursor-auto":
                self.assertEqual((r["left_insns_extra"], r["fresh_insns_saved"],
                                  r["sustained_from"]), ("37", "0", "never"))

    def test_wrong_path_or_unaccounted_allocation(self):
        for key in ("insns", "bcc", "arena_B", "work_B"):
            rows = self.make_rows()
            for r in rows:
                if r["method"] == "cursor-auto" and (key in arm.c.INFO or r["phase"] == "fresh"):
                    r[key] += 4
            with self.assertRaises(ValueError, msg=key):
                self.render(rows)


if __name__ == "__main__":
    unittest.main()
