import csv
import hashlib
import itertools
from pathlib import Path
import struct
import tempfile
import unittest

from armprobe import tworange_cases as cases


def rows(p):
    return [p.a[i:i+p.k] for i in range(0, len(p.a), p.k)]


def runs(row):
    return [len(list(group)) for nonzero, group in itertools.groupby(row, bool) if nonzero]


def reference(p):
    # Accumulate every outer product, including zero entries. No pair packing,
    # support scan or sparse dot products from the guest's answer generator.
    out = [0]*(p.m*p.n)
    for j in range(p.k):
        for i in range(p.m):
            x = p.a[i*p.k+j]
            for t in range(p.n):
                out[i*p.n+t] += x*p.b[j*p.n+t]
    return out


class TwoRangeInputs(unittest.TestCase):
    def check_frames(self, suites, outputs, expected):
        controls = Path(__file__).resolve().parents[1]/"results/product-controls/summary.csv"
        with controls.open() as stream:
            seen = {r["inputs"] for r in csv.DictReader(stream)}
        digest = hashlib.sha256()
        names = set()
        total = 0
        for suite in suites:
            self.assertRegex(suite, r"^dual[a-z]+$")
            samples = list(cases.problems(suite))
            self.assertEqual(len(samples), cases.TOTALS[suite])
            for p in samples:
                self.assertNotIn(p.case, names)
                names.add(p.case)
                data, meta, _ = cases.pc.encode(p)
                self.assertNotIn(meta["inputs"], seen)
                seen.add(meta["inputs"])
                digest.update(p.case.encode()+b"\0"+data)
                result = reference(p)
                total += len(result)
                offset = 32+32*((p.m*p.k+31)//32+(p.k*p.n+31)//32)
                y = struct.pack(f"<{len(result)}i", *result)
                self.assertEqual(y, data[offset:offset+len(y)], p.case)
                self.assertEqual(hashlib.sha256(y).hexdigest(), meta["answer"])
        self.assertEqual(total, outputs)
        self.assertEqual(digest.hexdigest(), expected)

    def test_generated(self):
        self.assertEqual(sum(cases.TOTALS.values()), 56)
        self.assertRaises(ValueError, list, cases.problems("noise"))
        self.check_frames([s for s in cases.TOTALS if s != "dualpublic"], 5608,
                          "0ac678e4ccd3146e3a6c3506155f713217e0ae65b4a35ff38910f0a2fd9ba413")

    def test_far_scatter_pairs(self):
        for p, q, (first, last, extra) in zip(cases.problems("dualfar"), cases.problems("dualscatter"),
                                               cases.FAR, strict=True):
            self.assertEqual((p.m, p.k, p.n), (41, 768, 4))
            self.assertEqual(reference(p), reference(q))
            for x, y in zip(rows(p), rows(q), strict=True):
                self.assertEqual(runs(x), [first]+[1]*extra+[last])
                self.assertEqual(sum(map(bool, x[304:464])), extra)
                self.assertEqual(sorted(x), sorted(y))
                self.assertGreater(len(runs(y)), len(runs(x)))

    def test_run_counts(self):
        for p, count in zip(cases.problems("dualzero"), (0, 1, 7), strict=True):
            for i, row in enumerate(rows(p)):
                self.assertEqual(runs(row), [] if i % 5 == 0 else [1]*count)
        single = list(cases.problems("dualone"))
        for p, width in zip(single, (17, 95, 240, 768), strict=True):
            self.assertTrue(all(runs(r) == [width] for r in rows(p)))
        for p, count in zip(cases.problems("dualmany"), range(3, 7), strict=True):
            self.assertEqual(p.b, single[2].b)
            for x, y in zip(rows(p), rows(single[2]), strict=True):
                self.assertEqual(runs(x), [240//count]*count)
                self.assertEqual(list(filter(bool, x)), list(filter(bool, y)))

    def test_gap_and_holes(self):
        for p, gap in zip(cases.problems("dualgap"), (1, 7, 16, 33, 63), strict=True):
            for row in rows(p):
                self.assertEqual(runs(row), [64, 96])
                idx = [i for i, v in enumerate(row) if v]
                self.assertEqual(idx[64]-idx[63]-1, gap)
        for p, holes in zip(cases.problems("dualholes"), (16, 32, 48, 64), strict=True):
            for row in rows(p):
                for half in (row[:384], row[384:]):
                    idx = [i for i, v in enumerate(half) if v]
                    self.assertEqual((idx[-1]-idx[0]+1, len(idx)), (128, 128-holes))

    def test_edges_and_tails(self):
        edges = list(cases.problems("dualedge"))
        self.assertEqual([p.k for p in edges], [8191, 8192, 8193, 8207, 8208, 8209, 8353])
        for p in edges:
            full, crossing, _, empty = rows(p)
            self.assertTrue(all(full) and not any(empty))
            self.assertTrue(all(crossing[8153:min(8232, p.k)]))
        tails = list(cases.problems("dualtail"))
        for p, n in zip(tails, range(1, 10), strict=True):
            self.assertEqual(p.n, n)
            self.assertEqual(p.a, tails[-1].a)
            for j in range(n):
                self.assertEqual(p.b[j::n], tails[-1].b[j::9])

    def test_source_required(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)/"source.txt"
            self.assertRaises(FileNotFoundError, list, cases.public_matrices(path))
            path.write_bytes(b"unverified")
            self.assertRaisesRegex(ValueError, "SHA-256", list, cases.public_matrices(path))

    @unittest.skipUnless(cases.SOURCE.exists(), "fetch as in docs/TWO_RANGE_EVALUATION.md")
    def test_public(self):
        for name, k, a in cases.public_matrices():
            self.assertTrue(all(a[i*k+j] == a[j*k+i] for i in range(k) for j in range(k)))
            self.assertFalse(any(a[::k+1]))
            expected = {"karate": (34, 156, 462), "lesmis": (77, 508, 1640)}
            self.assertEqual((k, sum(map(bool, a)), sum(a)), expected[name])
        self.check_frames(["dualpublic"], 1221,
                          "bd146ecb66a8bc00d2aababf2320f606dd252fea0012803f7f310fe47f88d806")
