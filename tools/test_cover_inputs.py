import csv
import io
import unittest

from armprobe import cover_cases as cc, cover_report as report


class CellCover(unittest.TestCase):
    def test_slot_permutation(self):
        p,q = cc.paired_positions(32)
        self.assertEqual((p.m,p.k,p.n), (193,4096,4))
        for row in range(p.m):
            sl = slice(row*p.k,(row+1)*p.k)
            a,b = p.a[sl],q.a[sl]
            self.assertEqual(a[::4], b[::4])
            self.assertEqual(a[2::4], b[1::4])
            self.assertFalse(any(a[1::2]))
            self.assertFalse(any(b[2::4]) or any(b[3::4]))
            self.assertEqual(sum(x!=0 for x in a[::4]),16)
            self.assertEqual([x!=0 for x in a[::4]], [x!=0 for x in a[2::4]])
            for c in range(4):
                self.assertEqual(sum(x*y for x,y in zip(a,p.b[c::4])),
                                 sum(x*y for x,y in zip(b,q.b[c::4])))

    def test_every_placement(self):
        for k in (4,8,12):
            def place(i,used,d,h,in_run):
                if i==k:
                    yield used,(4*d+h,h)
                    return
                yield from place(i+1,used,d,h,False)
                if i+4<=k:
                    yield from place(i+4,used|(15<<i),d+1,h+(not in_run),True)
            options = list(place(0,0,0,0,False))
            for mask in range(1<<k):
                want = min(cost for use,cost in options if not mask&~use)
                d,h = cc.optimum(bytes((mask>>i)&1 for i in range(k)))
                self.assertEqual((4*d+h,h),want)

    def test_boundaries(self):
        self.assertEqual(cc.optimum(bytes(2048)),(0,0))
        self.assertEqual(cc.optimum(bytes([2])*2048),(512,1))
        self.assertEqual(cc.optimum(bytes([1,0,0,0,0,0,0,0])*256),(256,256))
        with self.assertRaises(ValueError):
            cc.optimum(bytes(13))


class CoverArchive(unittest.TestCase):
    def test_all_panels(self):
        with (report.DEFAULT/"unified.csv").open() as f:
            outputs = report.render(f)
        for name, contents in outputs.items():
            self.assertEqual((report.DEFAULT/name).read_text(), contents)
        rows = list(csv.DictReader(io.StringIO(outputs["summary.csv"])))
        self.assertEqual(len(rows), 86*26)
        self.assertEqual(len({r["inputs"] for r in rows}), 86)
        self.assertEqual({r["method"] for r in rows}, set(cc.NAMES))
        large = [r for r in rows if r["suite"]=="coverwide" and r["method"]=="local-cover"]
        self.assertEqual(len(large), 8)
        self.assertTrue(all(int(r["retained_B"]) >= int(r["nnz"]) > 128*1024 for r in large))
        self.assertTrue(all(int(r["nnz"])*4 == int(r["m"])*int(r["k"]) for r in large))
        self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in rows), 822536)

        # Observed offsets in the archived guest only. A new compiler or
        # dispatch code need not have the same intercept.
        cases = {r["case"]:r for r in rows if r["method"]=="local-cover"}
        residuals = list(csv.DictReader(io.StringIO(outputs["residuals.csv"])))
        self.assertEqual(len(residuals), 86)
        for r in residuals:
            c = cases[r["case"]]
            overhead = 63*int(r["panels"]) + 2*(int(c["n"])!=4)
            if int(c["nnz"])==0:
                self.assertEqual(int(c["n"]),4)
                overhead = -81
            self.assertEqual(int(r["wrapper_delta"]), overhead)
            self.assertEqual(int(r["measured_delta"]), int(r["stream_delta"])+overhead)

    def test_coverage_rejects_exception_and_missing_phase(self):
        with (report.DEFAULT/"unified.csv").open() as f:
            rows = report.pr.read(f, cc.TOTALS, cc.NAMES)
        group = next(iter(rows.values()))
        c = group["local-cover"]["fresh"]
        with self.assertRaisesRegex(ValueError,"exceptions in whole cover"):
            report.pr.geometry(c | {"records":1})
        del group["local-cover"]["left"]
        with self.assertRaises(ValueError):
            report.pr.summarize(group, cc.NAMES)
