import csv
from io import StringIO
import unittest

from armprobe import factor_report as r


class FactorTest(unittest.TestCase):
    def test_regenerate(self):
        with (r.DEFAULT/"unified.csv").open() as f:
            files = r.render(f)
        for name, value in files.items():
            self.assertEqual(value, (r.DEFAULT/name).read_text())

    def test_private_tokens(self):
        pre = r.f.prev
        p = pre.crossing("crossed", 512)
        mask = r.oracle.measure(bytes(x & 255 for x in p.a), p.m, p.k)
        self.assertEqual((mask["records"], mask["classes"], mask["references"]), (128, 16, 128))
        p = pre.crossing("crossed-distinct", 512, different=True)
        mask = r.oracle.measure(bytes(x & 255 for x in p.a), p.m, p.k)
        self.assertEqual((mask["records"], mask["classes"], mask["references"]), (1024, 64, 64))

    def test_trials(self):
        raw = (r.DEFAULT/"unified.csv").read_text()
        self.assertEqual(next(csv.reader(StringIO(raw))), r.HEADER)
        for col in ("records", "references", "classes", "end_words", "work_B", "arena_read_B",
                    "retained_B", "work_read_B", "checksum", "dense_pairs", "groups", "insns"):
            lines = raw.splitlines()
            for i, line in enumerate(lines):
                if ",factor-paired,core," in line:
                    fields = line.split(",")
                    j = r.HEADER.index(col)
                    fields[j] = str(int(fields[j])+1)
                    lines[i] = ",".join(fields)
                    break
            with self.assertRaises(ValueError):
                r.read(StringIO("\n".join(lines)))


if __name__ == "__main__":
    unittest.main()
