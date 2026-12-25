import csv
from io import StringIO
import unittest

from armprobe import countdown_report as cd, base8_report


class Countdown(unittest.TestCase):
    def test_longest_suffix(self):
        x = cd.s.max_loose()
        self.assertEqual(len(x), 116)
        self.assertEqual(x, sorted(set(x)))
        self.assertLess(x[-1], 4096)
        self.assertEqual(base8_report.optimum(x), 0)

    def test_replay(self):
        raw = (cd.DEFAULT/"unified.csv").read_text()
        for name, text in cd.render(StringIO(raw)).items():
            self.assertEqual((cd.DEFAULT/name).read_text(), text)
        data = cd.read(StringIO(raw))
        self.assertEqual(len(data), 275)
        for n in range(117):
            trials = data["countedge", f"countedge-{n:03d}"]
            self.assertEqual(trials["walk-8"]["fresh"]["records"], 16+2*n)
            self.assertEqual(trials["raw-8"]["fresh"]["tail4"], 2*((n//4) % 2))

    def test_reject_changed_trace(self):
        raw = (cd.DEFAULT/"unified.csv").read_text()
        for field in ("stack_read_B", "insns", "loads", "tail4", "only"):
            data = StringIO()
            w = csv.DictWriter(data, fieldnames=cd.HEADER, lineterminator="\n")
            w.writeheader()
            for r in csv.DictReader(StringIO(raw)):
                if r["case"] == "countedge-116" and r["method"] == "walk-8":
                    r[field] = int(r[field])+1
                w.writerow(r)
            with self.assertRaises(ValueError):
                cd.read(StringIO(data.getvalue()))


if __name__ == "__main__":
    unittest.main()
