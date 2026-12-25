import hashlib
import struct
import unittest

from armprobe import chain_inputs as ci


class Inputs(unittest.TestCase):
    def test_primary(self):
        seen = set()
        for p, q in zip(ci.problems("chain"), ci.problems("shuffle"), strict=True):
            self.assertEqual((p.m, p.k, p.n), (49, 1536, 4))
            _, count, total, _ = p.case.split("-")
            r, total = int(count), int(total)
            z = r//2 if total == 672 else 0
            for start in range(0, len(p.a), p.k):
                row = p.a[start:start+p.k]
                self.assertEqual(sorted(row), sorted(q.a[start:start+p.k]))
                lengths = [len(u) for u in bytes(bool(v) for v in row).split(b"\0") if u]
                self.assertEqual(sorted(lengths), [1]*z+[total//r]*r)
            # Reference as a sum of outer products, independent of the
            # generator's sparse row traversal and the tiled guest.
            y = [0]*(p.m*p.n)
            for j in range(p.k):
                for t in range(p.n):
                    b = p.b[p.n*j+t]
                    for i in range(p.m):
                        y[i*p.n+t] += p.a[i*p.k+j]*b
            for problem in (p, q):
                data, info, _ = ci.pc.encode(problem)
                self.assertEqual(info["answer"], hashlib.sha256(struct.pack(f"<{len(y)}i", *y)).hexdigest())
                self.assertEqual(struct.unpack_from("<I", data)[0], len(data))
                self.assertNotIn(info["inputs"], seen)
                seen.add(info["inputs"])
        self.assertEqual(len(seen), 24)

    def test_suites(self):
        names = set()
        inputs = set()
        for suite, count in ci.TOTALS.items():
            problems = list(ci.problems(suite))
            self.assertEqual(len(problems), count)
            for p in problems:
                self.assertNotIn(p.case, names)
                self.assertEqual((len(p.a), len(p.b)), (p.m*p.k, p.k*p.n))
                names.add(p.case)
                digest = hashlib.sha256(bytes(k & 255 for k in p.a+p.b)).hexdigest()
                self.assertNotIn(digest, inputs)
                inputs.add(digest)
        self.assertEqual(len(names), sum(ci.TOTALS.values()))
