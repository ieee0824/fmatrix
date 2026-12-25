import csv
import io
from array import array
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from armprobe import right_report as report, right_corpus as corpus
from armprobe import rightmost as s


class InputTests(unittest.TestCase):
    def test_corruption_rejected_before_parsing(self):
        with TemporaryDirectory() as d:
            root = Path(d)
            name = "lock-700"
            with self.assertRaises(FileNotFoundError):
                corpus.source(name, root=root)
            (root/"lock_700.tar.gz").write_bytes(b"bad data")
            with self.assertRaises(ValueError):
                corpus.source(name, root=root)

    def test_signed_operand(self):
        vs = [-128, -1, 0, 1, 127]
        self.assertEqual(s.pc.signed_bytes(array("b", vs), 5), s.pc.signed_bytes(vs, 5))
        with self.assertRaises(ValueError):
            s.pc.signed_bytes(array("b", vs), 3)

    def test_reordering(self):
        for nested in (False, True):
            near, spread = (s.reordered(nested, i) for i in (False, True))
            self.assertEqual(near.a.count(0), spread.a.count(0))
            _, x, y = s.pc.frame(near)
            _, u, v = s.pc.frame(spread)
            self.assertEqual(y, v)
            self.assertNotEqual(x, u)


class TraceTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (report.DEFAULT/"unified.csv").read_text()

    def test_rebuild(self):
        for name, text in report.render(io.StringIO(self.raw)).items():
            self.assertEqual((report.DEFAULT/name).read_text(), text)
        with (report.DEFAULT/"summary.csv").open() as f:
            rows = list(csv.DictReader(f))
        self.assertEqual(len(rows), 4*(142+12+4))
        x = {r["method"]: r for r in rows if r["case"] == "crossed"}
        self.assertEqual([int(x[k]["groups"]) for k in s.NAMES], [128, 64, 64, 128])
        self.assertEqual([int(x[k]["retained_B"]) for k in s.NAMES], [4352, 3584, 3584, 3328])

    def test_amortization(self):
        self.assertEqual(report.reuse(-8, 0), 1)
        self.assertEqual(report.reuse(0, 0), "never")
        self.assertEqual(report.reuse(-8, -1), "never")
        self.assertEqual(report.reuse(6, 3), 3)
        self.assertEqual(report.reuse(0, 2), 1)

    def test_reject_changed_measurement(self):
        for field in ("insns", "loads", "read_B", "work_read_B", "stack_read_B", "arena_read_B",
                      "write_B", "bcc", "groups", "only", "retained_B", "inputs", "octets"):
            with self.subTest(field=field):
                data = io.StringIO()
                w = csv.DictWriter(data, fieldnames=report.HEADER, lineterminator="\n")
                w.writeheader()
                for r in csv.DictReader(io.StringIO(self.raw)):
                    if r["case"] == "crossed" and r["method"] == "right-paired-8" and r["phase"] == "fresh":
                        r[field] = "bad" if field == "inputs" else int(r[field])+1
                    w.writerow(r)
                with self.assertRaises(ValueError):
                    report.read(io.StringIO(data.getvalue()))


if __name__ == "__main__":
    unittest.main()
