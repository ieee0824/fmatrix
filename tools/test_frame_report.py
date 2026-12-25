import csv
from io import StringIO
import unittest

from armprobe import frame_report as report


class Frames(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (report.DEFAULT/"unified.csv").read_text()

    def test_replay(self):
        data = report.read(StringIO(self.raw))
        self.assertEqual(len(data),122)
        for name,text in report.render(StringIO(self.raw)).items():
            self.assertEqual((report.DEFAULT/name).read_text(),text)
        for modes in data.values():
            for phase in ("core","fresh"):
                w,z,f,d = (modes[k][phase] for k in report.f.NAMES)
                self.assertEqual(w["retained_B"]-f["retained_B"],4*f["groups"])
                self.assertLessEqual(f["retained_B"],w["retained_B"])
                self.assertGreaterEqual(f["retained_B"]*61,w["retained_B"]*46)
                self.assertEqual(d["insns"]-f["insns"],2*f["active"]-3*f["doubles"])
                self.assertEqual(d["bcc"]-f["bcc"],f["active"]-f["doubles"])
                self.assertEqual(d["checksum"],f["checksum"])
                self.assertEqual(d["read_B"],f["read_B"])
                self.assertEqual(d["retained_B"]<z["retained_B"],d["groups"]>z["groups"])

    def test_oracle_boundaries(self):
        for n in (5,9,57,61):
            for width in (255,256):
                slots = [i*width//(n-1) for i in range(n)]
                self.assertEqual(report.optimum(slots),1+3*n+4*(width==256))
        for n in (0,1,2,3,4,5,61,62,65,121,122,126,256):
            good = (n//61)*15+max(0,n%61-1)//4
            self.assertEqual(report.optimum(list(range(n))),4*(n-good))

    def test_detected(self):
        rows = list(csv.DictReader(StringIO(self.raw)))
        index = next(i for i,x in enumerate(rows) if x["method"]=="frame-8" and
                     x["phase"]=="core" and int(x["groups"])>0)
        for field in ("groups","sections","active","doubles","retained_B","checksum",
                      "read_B","insns","bcc","answer"):
            with self.subTest(field=field):
                buf = StringIO()
                writer = csv.DictWriter(buf,fieldnames=report.HEADER)
                writer.writeheader()
                writer.writerows(dict(r,**{field:"0" if field=="answer" else int(r[field])+1})
                                 if i==index else r for i,r in enumerate(rows))
                with self.assertRaises(ValueError):
                    report.read(StringIO(buf.getvalue()))

    def test_unit_cost_bound(self):
        # Compare the constant-size set of candidates with every allowed
        # R and the true optimum over all tag sequences of a given size.
        best = {0:0}
        for a in range(1,22):
            curr = {}
            for n,old in best.items():
                for t in range(16):
                    value = old+4*(t>0)-3*(t//2)
                    curr[n+t] = min(curr.get(n+t,value),value)
            for g,cost in curr.items():
                slow = min(4*r-3*min(g//2,7*r,g-r) for r in range((g+14)//15,min(a,g)+1))
                self.assertEqual(report.best_tag_cost(g,a),slow)
                self.assertEqual(slow,cost)
            best = curr

    def test_direct(self):
        from armprobe import frame_packing as packing
        folder = packing.DEFAULT
        with (folder/"unified.csv").open() as f:
            for name,text in report.render(f).items():
                self.assertEqual((folder/name).read_text(),text)
        for name,text in packing.render(folder).items():
            self.assertEqual((folder/name).read_text(),text)
        with (folder/"packing.csv").open() as f:
            rows = list(csv.DictReader(f))
        self.assertEqual(len(rows),122)
        for r in rows:
            self.assertLessEqual(int(r["direct_B"]),int(r["words_B"]),r["case"])
            self.assertLessEqual(int(r["direct_B"]),int(r["previous_B"]),r["case"])
            self.assertEqual(int(r["original_B"])-int(r["retained_B"]),4*int(r["groups"]))
