import csv
import io
import struct
import unittest

from armprobe import align_cases as cases, align_delta as ad


class AlignedInputs(unittest.TestCase):
    def test_frames(self):
        for suite in cases.TOTALS:
            buf, rows = cases.series(suite)
            self.assertEqual(struct.unpack_from("<4I", buf), (cases.pc.MAGIC, len(buf), len(rows), 0))
            head = 32
            for p in cases.problems(suite):
                for offset in range(4):
                    size, m, k, n, got = struct.unpack_from("<5I", buf, head)
                    self.assertEqual((m, k, n, got), (p.m, p.k, p.n, offset))
                    self.assertEqual(size % 32, 0)
                    a = head+32+offset
                    b = (a+m*k+31) & ~31
                    self.assertEqual(buf[a:a+m*k], struct.pack(f"<{m*k}b", *p.a))
                    self.assertEqual(buf[b:b+k*n], struct.pack(f"<{k*n}b", *p.b))
                    self.assertEqual((b+k*n+31) & ~31, head+size-4*m*n)
                    head += size
            self.assertEqual(head, len(buf))

    def test_counts(self):
        old, new = map(ad.load, ad.STAGES)
        rows = ad.compare(old, new)
        path = ad.pr.DEFAULT.parent/ad.STAGES[1]/"preparation.csv"
        self.assertEqual(rows, path.read_text())
        data = list(csv.DictReader(io.StringIO(rows)))
        self.assertEqual(len(data), 432)
        skew = [r for r in data if r["suite"] == "skew" and r["aligned"] == "0"]
        self.assertEqual(len(skew), 180)
        self.assertTrue(all(int(r["saved"]) > 0 for r in skew))
        self.assertEqual(sum(int(r["saved"]) > 0 for r in data), 388)
        key = "skew", "pad-195-4-at1"
        new[key]["near1"]["fresh"]["insns"] += 1
        self.assertRaisesRegex(ValueError, "multiplication", ad.compare, old, new)
        new[key]["near1"]["fresh"]["insns"] -= 1
        for g in (new, old):
            for r in g[key].values():
                for row in r.values():
                    row["inputs"] = "0"*64
        self.assertRaisesRegex(ValueError, "coefficients", ad.compare, old, new)
