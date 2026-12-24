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

    def test_revisions(self):
        from armprobe import patch_delta as delta
        stages = [delta.load(stage) for stage in delta.STAGES]
        rows = delta.compare(stages)
        for stage, filename, actual in zip(delta.STAGES[1:], ("dispatch.csv", "preparation.csv"), rows, strict=True):
            self.assertEqual(actual, (report.DEFAULT.parent/stage/filename).read_text())
        data = list(csv.DictReader(io.StringIO(rows[0])))
        self.assertEqual(len(data), 428)
        self.assertEqual(sum(r["predicted_per_panel"] == "NA" for r in data), 6)
        self.assertEqual(sum(int(r["mixed"]) > 0 for r in data), 280)
        prepare = list(csv.DictReader(io.StringIO(rows[1])))
        self.assertEqual(sum(int(r["saved"]) > 0 for r in prepare), 236)
        self.assertEqual(sum(int(r["saved"]) < 0 for r in prepare), 188)

    def test_counter_tamper(self):
        from armprobe import patch_delta as delta
        k = ("noise", "noise-224-001")
        data = [{k: delta.load(stage)[k]} for stage in delta.STAGES]
        delta.compare(data)
        for idx, method, phase, field in (([0], "local-patch", "left", "insns"),
                                          ([1, 2], "local-patch", "fresh", "insns"),
                                          ([2], "local-patch", "left", "arena_B"),
                                          ([2], "shared-patch", "fresh", "insns"),
                                          ([2], "csr", "left", "insns")):
            with self.subTest(field=field, phase=phase, method=method):
                for i in idx:
                    data[i][k][method][phase][field] += 1
                self.assertRaises(ValueError, delta.compare, data)
                for i in idx:
                    data[i][k][method][phase][field] -= 1

    def test_whole_rows(self):
        from armprobe import stream_delta as sd
        stages = [sd.delta.load(s) for s in sd.STAGES]
        predictions, traversal = sd.compare(stages)
        self.assertEqual(predictions, (report.DEFAULT.parent/sd.STAGES[1]/"predictions.csv").read_text())
        self.assertEqual(traversal, (report.DEFAULT.parent/sd.STAGES[2]/"traversal.csv").read_text())
        checks = list(csv.DictReader(io.StringIO(predictions)))
        self.assertEqual(len(checks), 792)
        self.assertEqual(sum(r["method"] != r["base"] for r in checks), 594)
        controls = [r for r in csv.DictReader(io.StringIO(traversal)) if r["method"] in report.FIXED]
        self.assertEqual(sum(int(r["saved"]) > 0 for r in controls), 916)
        self.assertEqual([(r["case"], r["method"], int(r["saved"])) for r in controls if int(r["saved"]) < 0],
                         [("edge-01", "direct", -47)])
        key = ("noise", "noise-032-001")
        sample = [{key: g[key]} for g in stages]
        for g in sample[1:]:
            g[key]["local-patch"]["fresh"]["insns"] += 1
        self.assertRaisesRegex(ValueError, "price", sd.compare, sample)
