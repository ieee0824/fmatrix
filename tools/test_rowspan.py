import csv
import io
import random
import unittest

from armprobe import patch_cases as cases, product_report as report


class RowSpanTests(unittest.TestCase):
    def test_offline_oracle(self):
        rng = random.Random(241232)
        for _ in range(200):
            n = rng.randint(1, 107)
            padded = ((n+7)//8)*8
            used = tuple(sorted(rng.sample(range(n), rng.randint(0, n))))
            for step in (1, 2):
                for small, got in enumerate(cases.solutions(used, n, step)):
                    choices = [cases.price(0, 0, len(used), small)]
                    for start in range(0, n, step):
                        for end in range(start+8, padded+1, 8):
                            exceptions = sum(not start <= i < end for i in used)
                            choices.append(cases.price(start, end, exceptions, small))
                    self.assertEqual(got, min(choices))

    def test_record(self):
        with (report.PATCH/"unified.csv").open() as stream:
            for path, s in report.render(stream, complete=True, patch=True).items():
                self.assertEqual(s, (report.PATCH/path).read_text())
        with (report.PATCH/"summary.csv").open() as stream:
            rows = list(csv.DictReader(stream))
        self.assertEqual(len(rows), 1819)
        self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 3780885)
        self.assertEqual(len({r["case"] for r in rows}), 107)
        self.assertEqual(sum(int(r["mixed"]) > 0 for r in rows if r["method"] == "local-patch"), 65)

    def test_tamper(self):
        with (report.PATCH/"unified.csv").open() as stream:
            raw = [r for r in csv.DictReader(stream) if r["case"] == "noise-224-001"]
        def check(rows):
            stream = io.StringIO()
            w = csv.DictWriter(stream, list(rows[0]))
            w.writeheader()
            w.writerows(rows)
            stream.seek(0)
            report.render(stream, patch=True)
        check(raw)
        for name, field in [("local-patch", "mixed"), ("csr", "mixed"), ("local-patch", "loop_insns"),
                            ("shared-patch", "dense_pairs"), ("local-patch-bytes", "table_B")]:
            with self.subTest(name=name, field=field):
                rows = [r.copy() for r in raw]
                for r in rows:
                    if r["method"] == name:
                        r[field] = str(int(r[field])+1)
                self.assertRaises(ValueError, check, rows)
