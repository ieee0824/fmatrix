import csv
from io import StringIO
import math
import unittest

from armprobe import half_report as hr


class RightCosts(unittest.TestCase):
    def test_never_strictly_best_on_instructions(self):
        for k in (16, 32, 256, 3072, 8208, 16400):
            for d in (0, 1, k//16, 4*k//16):
                for e in (0, 1, max(0, k//2-8*d-1), k//2, k):
                    if not (d or e):
                        continue
                    at = hr.first_full_use(k, d, e)
                    a, b = hr.model(k, d, e, True), hr.model(k, d, e, False)
                    self.assertEqual(a["half"][0]<0, 8*d+e<k//2)
                    self.assertGreater(at, 0)
                    self.assertEqual(at, math.ceil((21*k//4+3)/(60*d+9*e)))
                    for n in (1, max(1,at-1), at, at+1, 1000):
                        half,raw = (a[t][0]+(n-1)*b[t][0] for t in ("half","raw"))
                        self.assertGreater(half, min(raw, 0))
                        self.assertEqual(raw>=0,n>=at)

    def test_row_families_share_the_same_prefix(self):
        for kind in ("few",*hr.h.KINDS,"dense"):
            a = hr.h.synthetic("rows", kind, 2, 3072)
            b = hr.h.synthetic("rows", kind, 4, 3072)
            self.assertEqual(a.b, b.b)
            self.assertEqual(a.a, b.a[:len(a.a)])

    def test_bands_fit_smallest_and_nonpower_widths(self):
        for k in (min(hr.h.WIDTHS), 8208, 16400):
            p = hr.h.synthetic("width", "bands", 2, k)
            self.assertEqual(sum(v!=0 for v in p.a), 2*(k//4))
            self.assertEqual(hr.h.geometry(p)["dense_pairs"]%8, 0)


class Measurements(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (hr.DEFAULT/"unified.csv").read_text()
        cls.meta,cls.trials = hr.read(StringIO(cls.raw))

    def test_distinct_and_displaced(self):
        self.assertEqual(len(self.meta), 137)
        self.assertEqual(sum(len(v) for v in self.trials.values()), 6*(137+27))
        output = hr.render(StringIO(self.raw))
        for name,text in output.items():
            self.assertEqual((hr.DEFAULT/name).read_text(), text)
        groups = list(csv.DictReader(StringIO(output["groups.csv"])))
        all_rows = [r for r in groups if r["suite"]=="all"]
        self.assertEqual(len(all_rows), 4)
        self.assertTrue(all(int(r["cases"])==137 for r in all_rows))
        self.assertTrue(all(int(r["insns_outright"])==0 for r in all_rows if r["method"]=="half"))

    def test_reject_extra_or_missing(self):
        for text in (self.raw+self.raw.splitlines(keepends=True)[1], self.raw.rsplit("\n",2)[0]+"\n"):
            with self.assertRaises(ValueError):
                hr.read(StringIO(text))

    def test_reject_counter_drift(self):
        key = next(key for key,rows in self.trials.items() if len(rows)>6)
        rows = self.trials[key]
        for name in ("half", "raw"):
            for field in ("insns","read_B","write_B"):
                for phase in hr.h.PHASES:
                    mod = rows.copy()
                    j = 0,phase,name
                    mod[j] = rows[j] | {field:rows[j][field]+1}
                    with self.assertRaisesRegex(ValueError,"measured"):
                        hr.contrast(self.meta[key],mod,0,phase)
        j = 32,"fresh","raw"
        mod = rows.copy()
        mod[j] = rows[j] | {"l1_rmiss":rows[j]["l1_rmiss"]+1}
        with self.assertRaisesRegex(ValueError,"placement"):
            hr.contrast(self.meta[key],mod,32,"fresh")

    def test_reject_changed_shape_or_plan(self):
        r = next(iter(self.trials.values()))[0,"fresh","half"]
        for k in ("n","k","retained_B","work_B","work_read_B","dst_read_B","dense_pairs"):
            with self.assertRaises(ValueError):
                hr.check_one(r | {k:r[k]+1})
