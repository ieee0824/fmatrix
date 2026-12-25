import unittest
from collections import Counter
import overlap as ov


class Overlap(unittest.TestCase):
    def test_same_words(self):
        expected = dict(ov.expected())
        self.assertEqual(tuple(expected),ov.NAMES)
        for name,loops in expected.items():
            self.assertEqual(len(loops),1 if name in ov.CONTROL else 2)
            self.assertEqual([len(chunk) for chunk in loops],[128]*len(loops))
        for kind in ov.KINDS:
            mixed = ov.methods(kind)
            original = expected[kind+"Only"][0]+expected["dotOnly"][0]
            for name in mixed:
                seq = expected[name][0]+expected[name][1]
                self.assertEqual(Counter(seq),Counter(original))
            self.assertEqual(expected[mixed[-1]][0][::2],original[:64])
            self.assertEqual(expected[mixed[-1]][0][1::2],original[-64:])

    def test_raw_timings(self):
        rows = ov.read(ov.DEFAULT)
        self.assertEqual(set(rows),set(ov.COUNTS))
        for n,blocks in rows.items():
            self.assertEqual(len(blocks),ov.WINDOWS)
            for k in ov.KINDS:
                summary,pairs = ov.analyze(blocks,k,n)
                self.assertEqual(summary["total"],ov.PAIRS*ov.WINDOWS)
                self.assertLessEqual(summary["strict_n"],summary["passed"])
                self.assertLessEqual(summary["solo_n"],summary["passed"])
                for r in pairs:
                    mix,a,b = (float(r[t+"_ns"]) for t in ("mix","a","b"))
                    self.assertAlmostEqual(float(r["residual"]),(mix-max(a,b))/min(a,b),places=6)
                    self.assertAlmostEqual(float(r["speed"]),float(r["separate_ns"])/mix,places=6)
        for name,text in ov.render(ov.DEFAULT).items():
            self.assertEqual((ov.DEFAULT/name).read_text(),text)

    def test_synthetic_overlap(self):
        for ratio,expect in [(1,0),(1.2,0.4),(1.5,1)]:
            def sample(time):
                return dict(wall_ns=time,reps=1,thread_ns=time,cpu_ns=time,
                            probe_reps=1,pre_ns=100,post_ns=100)
            block = {(i,p):{t:sample(100 if t=="macOnly" else 200 if t=="dotOnly" else
                             200*ratio if t=="macMix" else 300) for t in ov.NAMES}
                     for i in range(ov.PAIRS) for p in range(2)}
            summary,_ = ov.analyze([block]*ov.WINDOWS,"mac",4096)
            self.assertAlmostEqual(float(summary["residual"]),expect)
            self.assertAlmostEqual(float(summary["seq_over_sum"]),1)
            self.assertAlmostEqual(float(summary["speed"]),1.5/ratio)
            self.assertEqual(summary["supported"],1)
