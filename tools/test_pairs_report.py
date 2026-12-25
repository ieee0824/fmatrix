import csv
from io import StringIO
import struct
import unittest

from armprobe import pairs_report as pr, pairs_delta as delta


class PairPanel(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw = (pr.DEFAULT/"unified.csv").read_text()
        cls.data = pr.read(StringIO(cls.raw))

    def test_inputs(self):
        self.assertEqual(len(self.data),194)
        self.assertEqual(sum(v["dense"]["fresh"]["m"]*v["dense"]["fresh"]["n"]*4
                             for v in self.data.values()),226688)
        self.assertEqual({pr.matching(v["local-pairs"]["fresh"]) for v in self.data.values()},
                         set(pr.lp.c.NAMES))
        for suite in ("tiny","ragged"):
            data,cases = pr.lp.series(suite)
            pos = 32
            for r in cases:
                size,m,k,n,aoff,boff,_,_ = struct.unpack_from("<8I",data,pos)
                self.assertEqual((m,k,n,aoff,boff),(r["m"],r["k"],r["n"],0,r["b_skew"]))
                start = ((32+m*k+31)&~31)+boff
                self.assertEqual(data[pos+start],128)
                answer = (start+k*n+31)&~31
                self.assertEqual(size,(answer+4*m*n+31)&~31)
                pos += size
            self.assertEqual(pos,len(data))

    def test_table_change_rejected(self):
        rows = list(csv.DictReader(StringIO(self.raw)))
        r = next(x for x in rows if x["method"]=="local-pairs" and int(x["tag_B"]))
        for field,value in [("tag_B","0"),("table_B","1"),("extra","9999"),("b_skew","2"),
                            ("inputs","abcd"),("work_rmiss","99999999"),("retained_B","3")]:
            with self.subTest(field=field):
                buf = StringIO()
                writer = csv.DictWriter(buf,fieldnames=pr.HEADER)
                writer.writeheader()
                writer.writerow(dict(r,**{field:value}))
                with self.assertRaisesRegex(ValueError,"line 2"):
                    pr.read(StringIO(buf.getvalue()))
        with self.assertRaisesRegex(ValueError,"incomplete"):
            pr.read(StringIO(self.raw.rsplit("\n",2)[0]+"\n"))

    def test_replay(self):
        for suffix in ("","-direct","-aligned","-tiny","-tiny-aligned"):
            folder = pr.DEFAULT.parent/("chain-pairs"+suffix)
            with (folder/"unified.csv").open() as stream:
                files = pr.render(stream,tiny="tiny" in suffix)
            for name,text in files.items():
                self.assertEqual((folder/name).read_text(),text)
        for name,text in delta.render(pr.DEFAULT.parent).items():
            self.assertEqual((delta.DEFAULT/name).read_text(),text)

    def test_break_even(self):
        for variants in self.data.values():
            rows = {k:pr.summarize(v) for k,v in variants.items()}
            x = rows["local-pairs"]
            others = [rows[t] for t in pr.lp.NAMES[:-1]]
            first,last = pr.tr.strict(x,others)
            def cost(r,n):
                return r["left_insns"]+n*r["fresh_insns"]
            for count in {1,2,1000000,first-1,first,first+1,last,last+1}:
                if count>0:
                    self.assertEqual(cost(x,count)<min(cost(y,count) for y in others),
                                     bool(first and count>=first and (last==0 or count<=last)))

    def test_one_cell(self):
        import csv
        from armprobe import one_cell
        root = pr.DEFAULT.parent
        for target in ("one","single"):
            for name,text in one_cell.render(root,target).items():
                self.assertEqual((root/("chain-pairs-"+target)/name).read_text(),text)
        with (root/"chain-pairs-single"/"copy.csv").open() as f:
            rows = list(csv.DictReader(f))
        self.assertEqual(len(rows),4*(80+152))
        for method in ("dense","local-chain","local-pairs"):
            shifted = [r for r in rows if r["method"]==method and int(r["shift"])]
            one = [r for r in shifted if r["bucket"]=="one"]
            self.assertEqual(len(one),18)
            self.assertTrue(all(int(r["current"])<=int(r["scalar"]) for r in one))
            long = [r for r in shifted if r["bucket"]=="long"]
            self.assertEqual(len(long),45)
            self.assertTrue(all(100*int(r["current"])<=101*int(r["copy"]) for r in long))
