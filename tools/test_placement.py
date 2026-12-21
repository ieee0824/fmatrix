"""Offline integrity checks with invented timings and registered v27 products."""
from datetime import datetime, timedelta, timezone
import unittest

from placement import PLAN, OUTPUTS, WORK, analyze, labels, records, select, shape, shapes_of
from place_effects import OP, effects, retries


class AddressTest(unittest.TestCase):
    def setUp(self):
        self.plan = records(PLAN)
        self.prior = records(OUTPUTS)

    def sample(self, name):
        _, _, spec = WORK[name]
        rows, checks = [], []
        t = datetime(2026, 1, 1, tzinfo=timezone.utc)
        for s in shapes_of(spec):
            m,k,n = s
            prior = select(self.prior, name, s)
            expected = [r for r in self.plan if r["name"]==name and shape(r)==s]
            self.assertEqual([r["method"] for r in expected],labels(name))
            for r in expected:
                checks.append(f'verified kind={r["kind"]} shape={m}x{k}x{n} seed={r["seed"]} '
                              f'method={r["method"]} count={m*n} different={prior["different_from_rounded_fp64"]} '
                              f'checksum=12345678 sha256={prior["output_sha256"]}')
            for j in range(-1,6):
                order = expected if j<0 or j%2==0 else expected[::-1]
                for pos,r in enumerate(order):
                    scale = 1 if r["method"].endswith("@3") else 2
                    rows.append(dict(r, round=str(j), order=str(pos), device_us=str(1000*scale),
                                     roundtrip_us="9000", cycles=str(700000*scale), l1d_access="250",
                                     l1d_miss=str(12*scale), overflow="0", max_error=prior["max_error"],
                                     midr="410fb767", cache_type="1d152152", version="28", utc=t.isoformat()))
                    t+=timedelta(seconds=1)
        return rows,"\n".join(checks)

    def test_all(self):
        count=0
        for name in WORK:
            rows, log = self.sample(name)
            stats = list(analyze(name,rows,log,self.plan))
            self.assertEqual(len(stats)*7,len(rows))
            for v in stats:
                expected = 2 if v["placement"]==3 else 1
                for k in ("paired_ratio","cycle_ratio","miss_ratio","balanced_ratio"):
                    self.assertEqual(v[k],expected)
            count+=len(stats)
        self.assertEqual(count,74)

    def test_invalid(self):
        name="normal-vector"
        rows, log=self.sample(name)
        for k,v in (("order","4"),("version","27"),("l1d_access","0"),("max_error","0.1"),
                    ("cycles","1"),("crc","eaeaeaea"),("overflow","1"),("round","3")):
            bad=rows[:-1]+[dict(rows[-1],**{k:v})]
            with self.subTest(field=k),self.assertRaises(ValueError):
                list(analyze(name,bad,log,self.plan))
        with self.assertRaises(ValueError):
            list(analyze(name,rows,log.replace("sha256=","sha256=1"),self.plan))

    def test_retry_pair(self):
        name="diag-row16"
        rows,log=self.sample(name)
        log+=f"\n2026-01-01 00:00:06.998000 +0000 UTC retry after serial timeout, op {OP} index 0\n"
        self.assertEqual(retries(rows,log),{((512,512,512),0)})
        summary,=effects(name,rows,log)
        self.assertEqual(summary["kept_rounds"],4)
        self.assertEqual(summary["aligned_ratio"],2.)
        self.assertAlmostEqual(summary["input_ratio"],2**.5)
        self.assertAlmostEqual(summary["output_ratio"],2**.5)
        self.assertEqual(summary["miss_change_pct"],-50)
        self.assertEqual(summary["clean_aligned"],2.)
        with self.assertRaises(ValueError):
            retries(rows,log.replace("00:00:06","00:00:59"))


if __name__=="__main__":
    unittest.main()
