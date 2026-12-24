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
