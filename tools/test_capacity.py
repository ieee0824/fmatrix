import csv
import tempfile
import unittest
from collections import Counter
from pathlib import Path

import capacity as c


class Capacity(unittest.TestCase):
    def test_work_counts(self):
        cases = dict(c.STUDY.code)
        self.assertEqual(len(cases),30)
        counts = {r["method"]:r for r in c.instructions()}
        for d,key in c.WIDTHS.items():
            self.assertEqual(counts[key]["vector_sums"],d)
            self.assertEqual(counts[key]["dot_ops"],128*c.N)
            self.assertEqual(len(set(Counter(cases[key][0]).values())),1)
        for group in c.permutations():
            seqs = [tuple(v for loop in cases[k] for v in loop) for k in group]
            self.assertEqual(len(seqs),len(set(seqs)))
            self.assertTrue(all(Counter(x)==Counter(seqs[0]) for x in seqs))
        for kind in c.KINDS:
            for dose in c.DOSES:
                name = kind+"Plus"+str(dose)
                r = counts[name]
                self.assertEqual((r["loops"],r["gpr_ops"],r["dot_ops"],r["vector_sums"],r["gpr_sums"]),
                                 (1,c.N*dose,c.N*128,16,8))
                seq = cases[name][0]
                step = 128//dose+1
                self.assertEqual(seq[::step],c.ov.eight(kind)*(dose//8))
                self.assertEqual([x for i,x in enumerate(seq) if i%step],cases["dot16"][0])

    def test_eligibility(self):
        def block(extra,probe=100):
            def sample(t,x):
                return dict(wall_ns=t,reps=1,thread_ns=t,cpu_ns=t,probe_reps=1,pre_ns=100,post_ns=x)
            return {(i,p):{"mixed":sample(extra,probe),"ref":sample(100,100)}
                    for i in range(c.ov.PAIRS) for p in range(2)}
        def result(last):
            return c.compare([block(105)]*3+[last],"cost","mixed","ref")[0]
        self.assertEqual(result(block(105))["within_budget"],1)
        self.assertEqual(result(block(106))["within_budget"],0)
        self.assertEqual(result(block(100,111))["within_budget"],0)
        self.assertEqual(result(block(100,111))["supported"],0)
        good,rows = c.compare([block(120)]*4,"speed","mixed","ref")
        self.assertEqual((good["speed_gain"],len(rows)),(1,96))

    def test_recorded(self):
        with (c.DEFAULT/"raw.csv").open() as f:
            self.assertEqual(len(list(csv.DictReader(f))),5760)
        for name,text in c.render(c.DEFAULT).items():
            self.assertEqual((c.DEFAULT/name).read_text(),text)

    def test_opcode_digest_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp)
            for name in ("plan.csv","opcodes.csv"):
                (dest/name).write_text((c.DEFAULT/name).read_text())
            csvfile = dest/"opcodes.csv"
            rows = csvfile.read_text().splitlines()
            rows[-1] = rows[-1][:-2]+"XX"
            csvfile.write_text("\n".join(rows)+"\n")
            with self.assertRaisesRegex(ValueError,"digest"):
                c.ov.read(dest,c.STUDY)
