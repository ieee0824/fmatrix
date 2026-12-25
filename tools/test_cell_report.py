import csv
from io import StringIO
import unittest

from armprobe import cell_report as cr
from armprobe import cover_report


class CellTrial(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (cr.DEFAULT/"unified.csv").read_text()
        cls.trials = cr.read(StringIO(cls.raw))

    def test_replay(self):
        reports = cr.render(StringIO(self.raw))
        for name,text in reports.items():
            self.assertEqual((cr.DEFAULT/name).read_text(),text)
        self.assertEqual(len(self.trials),66)
        rows = list(csv.DictReader(StringIO(reports["summary.csv"])))
        self.assertEqual(len(rows),264)
        self.assertEqual(sum(int(r["m"])*8 for r in rows),374656)
        with (cr.DEFAULT.parent/"chain-votes"/"unified.csv").open() as f:
            baseline = cover_report.render(f,votes=True)
        for name,text in baseline.items():
            self.assertEqual((cr.DEFAULT.parent/"chain-votes"/name).read_text(),text)

    def test_threshold(self):
        for methods in self.trials.values():
            base = cr.summarize(methods["natural"])
            for name in cr.c.NAMES[1:]:
                r = cr.summarize(methods[name])
                extra = r["left_insns"]-base["left_insns"]
                gain = base["fresh_insns"]-r["fresh_insns"]
                self.assertGreater(extra,0)
                if gain>0:
                    n = extra//gain+1
                    self.assertGreater(n*gain,extra)
                    self.assertLessEqual((n-1)*gain,extra)

    def test_mapping_and_equal_support(self):
        for size in (32,128,512,1024):
            def signature(accept):
                p = cr.c.h.cc.correlated(size,accept)
                return [(j//4,x) for j,x in enumerate(p.a) if x],p.b
            expected,b = signature(12)
            self.assertEqual(len(expected),193*size)
            self.assertEqual(len({j for j,_ in expected}),len(expected)//2)
            for accept in (4,6,9):
                self.assertTrue(signature(accept)==(expected,b))
        for size in (32,64,128,256,512,1024):
            pair = f"slots-{size:04}"
            archive = self.trials["zipcase",pair]
            other = self.trials["zipcase",pair+"-shuffle"]
            self.assertEqual(archive["vote-one"]["left"]["codes"],"0")
            self.assertEqual(other["vote-one"]["left"]["codes"],"1")
            for rows in (archive,other):
                self.assertEqual(len({r["fresh"]["records"] for k,r in rows.items()
                                      if k!="natural"}),1)

    def test_damage(self):
        row = self.trials["vote-high","vote-0128-12"]
        for phase in ("fresh","core"):
            base = row["natural"][phase]
            for name in cr.c.NAMES[1:]:
                for t in ("insns","read_B","write_B","bcc","work_read_B"):
                    r = row[name][phase]
                    with self.assertRaisesRegex(ValueError,"delta"):
                        cr.contrast(r | {t:r[t]+1},base)
        with self.assertRaisesRegex(ValueError,"duplicate"):
            cr.read(StringIO(self.raw+self.raw.splitlines(keepends=True)[1]))
        with self.assertRaisesRegex(ValueError,"incomplete"):
            cr.read(StringIO(self.raw.rsplit("\n",2)[0]+"\n"))
        with self.assertRaisesRegex(ValueError,"per-cell codes"):
            cr.read(StringIO(self.raw.replace(",-,",",3,",1)))
