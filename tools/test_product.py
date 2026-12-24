from copy import deepcopy
import csv
import io
import unittest

from armprobe import product_report as report


class ProductTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.DEFAULT/"unified.csv").open() as stream:
            cls.out = report.render(stream, complete=True)
            stream.seek(0)
            cls.g = report.read(stream)
        cls.rows = list(csv.DictReader(io.StringIO(cls.out["summary.csv"])))

    def test_replay(self):
        for name, buf in self.out.items():
            self.assertEqual(buf, (report.DEFAULT/name).read_text())
        self.assertEqual(len(self.rows), 1131)
        self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in self.rows), 2824705)
        self.assertEqual(len(self.g), 87)

    def test_compare(self):
        for fresh, target in ((True, 44), (False, 4)):
            def cost(g, name):
                return g[name]["fresh"]["insns"]+(0 if fresh else g[name]["left"]["insns"])
            wins = [case for (suite, case), g in self.g.items()
                    if min(cost(g, x) for x in report.MIXED) < min(cost(g, x) for x in report.FIXED)]
            self.assertEqual(len(wins), target)
        self.assertEqual(len({g["local-ops"]["fresh"]["records"] for (s, _), g in self.g.items()
                              if s == "columns"}), 1)

    def test_invalid_measurements(self):
        raw = self.g["mix", "mix-4"]
        for field in report.GEOMETRY + ["inputs", "answer", "method", "phase", "arena_B",
                                         "dst_write_B", "bcc", "work_read_B"]:
            with self.subTest(field=field):
                g = deepcopy(raw)
                r = g["local-ops"]["fresh"]
                r[field] = r["insns"]+1 if field == "bcc" else str(r[field])+"1"
                data = io.StringIO()
                writer = csv.DictWriter(data, report.HEADER)
                writer.writeheader()
                for pair in g.values():
                    writer.writerows(pair.values())
                data.seek(0)
                self.assertRaises(ValueError, report.render, data)

    def test_geometry(self):
        for name, field in (("dense", "dense_pairs"), ("indexed", "retained_B"),
                            ("direct", "table_B"), ("local-ops", "loop_insns"),
                            ("shared-bytes", "dense_pairs"), ("near2", "work_read_B")):
            g = deepcopy(self.g["mix", "mix-4"])
            for phase in g[name].values():
                phase[field] += 1
            self.assertRaises(ValueError, report.summarize, g)

    def test_reused_columns(self):
        left = {r["left_insns"] for r in self.rows if r["suite"] == "columns" and r["method"] == "local-ops"}
        self.assertEqual(len(left), 1)
        for r in self.rows:
            if r["n"] != "4":
                self.assertEqual(int(r["work_B"])-int(r["table_B"]), 4*int(r["k"])+16*int(r["m"]))

class PreparationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        from armprobe import product_delta
        cls.delta = product_delta
        cls.stages = [product_delta.load(x) for x in product_delta.STAGES]

    def test_preparation(self):
        out = self.delta.compare(self.stages)
        path = report.DEFAULT.parent/self.delta.STAGES[-1]
        self.assertEqual(out, (path/"preparation.csv").read_text())
        records = list(csv.DictReader(io.StringIO(out)))
        self.assertEqual(len(records), 174)
        for name in self.delta.LOCAL:
            rows = [r for r in records if r["method"] == name]
            self.assertEqual(sum(int(r["saved_final"]) > 0 for r in rows), 86)
            self.assertEqual(sum(int(r["saved_scan"]) > 0 for r in rows), 64)
            for r in rows:
                self.assertEqual(int(r["ends_left"]) < int(r["scan_left"]), int(r["k"]) % 4 != 0)

    def test_unchanged(self):
        for name, phase, field in [("local-ops", "left", "arena_B"), ("shared", "left", "insns"),
                                   ("dense", "fresh", "bcc"), ("local-bytes", "fresh", "read_B")]:
            key = "mix", "mix-4"
            groups = [{key: deepcopy(x[key])} for x in self.stages]
            groups[-1][key][name][phase][field] += 1
            self.assertRaises(ValueError, self.delta.compare, groups)

class MovementTests(unittest.TestCase):
    def test_shared_work(self):
        from armprobe import product_copy as move
        a, b = [move.delta.load(x) for x in (move.BEFORE, move.AFTER)]
        buf = move.compare(a, b)
        self.assertEqual(buf, (report.DEFAULT.parent/move.AFTER/"savings.csv").read_text())
        rows = list(csv.DictReader(io.StringIO(buf)))
        self.assertEqual(sum(int(r["insns"]) > 0 for r in rows), 39)
        self.assertTrue(all((int(r["insns"]) == 0) == (int(r["n"]) == 4) for r in rows))
        for case, name, phase in (("columns-001", "local-ops", "fresh"),
                                  ("columns-004", "csr", "fresh"),
                                  ("columns-005", "shared", "left")):
            key = ("columns", case)
            group = {key: deepcopy(b[key])}
            group[key][name][phase]["insns"] += 1
            self.assertRaises(ValueError, move.compare, {key: a[key]}, group)
