import csv
from io import StringIO
from itertools import product
import unittest

from armprobe import direct_report as d


class DirectTest(unittest.TestCase):
    def test_linked(self):
        codes = [0xe202c0ff, 0xe08ff10c, 0, 0xe8914080]+[0]*69
        codes += [0xe2522601, 0xcaffffb7, 0xe59d0008, 0x0a00004e, 0xe2622000,
                  0xe202ccff, 0xe08ff32c, 0, 0]
        codes += list(d.s.entry.SLOT)*8+[0xe2522801, 0xaaffffb5]
        words = {4096+4*i: op for i, op in enumerate(codes)}
        self.assertEqual(d.s.linked(words), (4096+4*79, 4100))
        for addr, op in words.items():
            if op:
                bad = words.copy()
                bad[addr] ^= 4
                with self.assertRaises(ValueError):
                    d.s.linked(bad)

    def test_budget_against_enumeration(self):
        for credit, ones, twos in product(range(21), range(8), range(8)):
            # Each extra one-group section increases cost by 3.
            saved, b, a = max((a+2*b, b, a) for a, b in product(range(ones+1), range(twos+1))
                              if 3*a+b <= credit)
            w = dict(insns=credit)
            all_ = dict(groups=ones+2*twos, prefix=ones+twos, checksum=0)
            local = dict(groups=0, prefix=0, insns=0, checksum=0)
            budget = dict(groups=saved, prefix=b+a, insns=b+3*a, checksum=0)
            plan = d.allowance(w, all_, local, budget)
            self.assertEqual((plan["buy2"], plan["buy1"]), (b, a))
            with self.assertRaises(ValueError):
                d.allowance(w, all_, local, dict(budget, groups=saved+1))

    def test_rebuild(self):
        with (d.DEFAULT/"unified.csv").open() as f:
            files = d.render(f)
        for name, text in files.items():
            self.assertEqual((d.DEFAULT/name).read_text(), text)
        rows = list(csv.DictReader(StringIO(files["targets.csv"])))
        self.assertEqual(len(rows), 4*275)
        self.assertEqual(sum(int(r["target_count"]) for r in rows), 105236)
        self.assertTrue(all(any(int(r[k]) for r in rows) for k in d.TARGETS))

    def test_tampering(self):
        text = (d.DEFAULT/"unified.csv").read_text()
        self.assertEqual(next(csv.reader(StringIO(text))), d.HEADER)
        for field in ("jump0", "jump8", "retained_B", "insns", "loads", "arena_read_B", "only", "groups"):
            records = text.splitlines()
            for i, row in enumerate(records):
                if ",direct-all,core," in row:
                    x = row.split(",")
                    col = d.HEADER.index(field)
                    x[col] = str(int(x[col])+1)
                    records[i] = ",".join(x)
                    break
            with self.assertRaises(ValueError):
                d.read(StringIO("\n".join(records)))


if __name__ == "__main__":
    unittest.main()
