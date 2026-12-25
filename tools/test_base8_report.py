import csv
from io import StringIO
import unittest

from armprobe import base8_report as report


class Base8(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (report.DEFAULT/"unified.csv").read_text()

    def test_summary(self):
        for name,text in report.render(StringIO(self.raw)).items():
            self.assertEqual((report.DEFAULT/name).read_text(),text)
        with (report.DEFAULT/"summary.csv").open() as f:
            rows = [r for r in csv.DictReader(f) if r["method"]=="base-8"]
        self.assertEqual(len(rows),142)
        self.assertTrue(all(0<=int(x["tails"])<=7*int(x["sections"]) for x in rows))
        edge = {r["case"]:r for r in rows if r["suite"]=="baseedge"}
        self.assertEqual(len(edge),20)
        for k in (8192,24576):
            for key,g in (("fit",1),("d1",0),("d3",0),("d7",0),("wide",0),
                          ("two",2),("both",1),("skip",1),("cross",1),("tail",1)):
                row = edge[f"baseedge-{k}-{key}"]
                self.assertEqual(int(row["groups"]),4*g*(k//8192))

    def test_greedy_scope(self):
        ordered = list(range(8))+[130]+list(range(194,201))
        self.assertEqual(report.optimum(ordered),1)
        self.assertEqual(report.optimum([0,2,4,6,130,194,195,196]),1)
        self.assertEqual(report.optimum([1,3,5,7,197,198,199,200]),1)

    def test_damage(self):
        rows = list(csv.DictReader(StringIO(self.raw)))
        for field in ("insns","read_B","write_B","bcc","groups","octets","prefix","only",
                      "checksum","records","retained_B","inputs"):
            with self.subTest(field=field):
                data = StringIO()
                writer = csv.DictWriter(data,fieldnames=report.HEADER,lineterminator="\n")
                writer.writeheader()
                for r in rows:
                    if r["case"]=="baseedge-8192-fit" and r["method"]=="base-8" and r["phase"]=="fresh":
                        r = dict(r,**{field:"invalid" if field=="inputs" else int(r[field])+1})
                    writer.writerow(r)
                with self.assertRaises(ValueError):
                    report.read(StringIO(data.getvalue()))
