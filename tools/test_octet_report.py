import csv
from io import StringIO
import unittest

from armprobe import octet_report as report


class Octets(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (report.DEFAULT/"unified.csv").read_text()

    def test_replay(self):
        for name,text in report.render(StringIO(self.raw)).items():
            self.assertEqual((report.DEFAULT/name).read_text(),text)
        data = report.read(StringIO(self.raw))
        self.assertEqual(len(data),82)
        for suite in data.values():
            regular,unrolled,wide,small=(suite[t]["fresh"] for t in report.o.NAMES)
            self.assertEqual(regular["checksum"],unrolled["checksum"])
            self.assertEqual(regular["retained_B"],wide["retained_B"])
            self.assertEqual(wide["retained_B"]-small["retained_B"],4*wide["groups8"])
            self.assertEqual(small["read_B"]-wide["read_B"],5*wide["groups8"])
            self.assertEqual(small["insns"]-wide["insns"],14*wide["groups8"])

    def test_reject_changed_counts(self):
        rows = list(csv.DictReader(StringIO(self.raw)))
        for field in ("retained_B","groups8","arena_B","checksum","insns","read_B","mixed"):
            with self.subTest(field=field):
                index = next(i for i,x in enumerate(rows) if x["method"]=="index-12" and
                             x["phase"]=="core" and int(x["groups8"]))
                buf = StringIO()
                writer = csv.DictWriter(buf,fieldnames=report.HEADER)
                writer.writeheader()
                writer.writerows(dict(r,**{field:int(r[field])+1}) if i==index else r for i,r in enumerate(rows))
                with self.assertRaises(ValueError):
                    report.read(StringIO(buf.getvalue()))
