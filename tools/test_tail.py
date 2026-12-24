import csv
import io
import unittest

from armprobe import tail_report as tr


class TailTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.a, cls.b = (tr.raw(tr.DEFAULT, short) for short in (False, True))
        with (tr.DEFAULT/"lengths.csv").open() as stream:
            cls.hist = tr.tl.load(stream)

    def test_traffic_and_cost(self):
        summary = tr.compare(self.a, self.b, self.hist)
        self.assertEqual(summary, (tr.DEFAULT/"summary.csv").read_text())
        rows = list(csv.DictReader(io.StringIO(summary)))
        self.assertEqual(len(rows), 988)
        self.assertEqual(sum(int(r["saved"]) > 0 for r in rows), 729)
        self.assertEqual(sum(int(r["indirect"]) for r in rows), 197292)
        self.assertEqual(sum(int(r["saved"]) for r in rows), 1734522)
        self.assertEqual(sum(len(g) for g in self.a.values()), 1423)
        self.assertEqual(sum(row["mul"]["m"] for g in self.a.values() for row in g.values()), 440985)

    def test_residue_coverage(self):
        for csr in (False, True):
            bins = [v for k, v in self.hist.items() if (k[2] == "armcsr") == csr]
            self.assertTrue(all(sum(h[i] for h in bins) > 0 for i in range(16)))
        # The changed loop is monotone for every number of records.
        for width in (3, 4):
            def cost(n):
                q, r = divmod(n, 8)
                return (8*width+3)*q+width*r+3*int(r > 0)
            self.assertTrue(all(cost(i+1) > cost(i) for i in range(64)))

    def test_mutation(self):
        key = ("fork_tail", "tail-08")
        name = "count-adjacent"
        a, b = {key: self.a[key]}, {key: self.b[key]}
        h = {k: v for k, v in self.hist.items() if k[:2] == key}
        tr.compare(a, b, h)
        for phase, field in (("mul", "read_B"), ("mul", "insns"), ("mul", "bcc"),
                             ("mul", "taken"), ("right", "insns"), ("left", "records")):
            with self.subTest(phase=phase, field=field):
                src = b[key][name][phase]
                dst = dict(src)
                dst[field] += 1
                q = {key: {**b[key], name: {**b[key][name], phase: dst}}}
                self.assertRaises(ValueError, tr.compare, a, q, h)
        del h[(*key, name)]
        self.assertRaises(ValueError, tr.compare, a, b, h)
