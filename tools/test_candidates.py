"""Fabricated timings test the audit. No hardware connection."""
from datetime import datetime, timedelta, timezone
from pathlib import Path
import unittest

from candidates import CASES, check, match_plan, records, shapes_of
from paired_effects import effects


class CandidateChecks(unittest.TestCase):
    def setUp(self):
        self.plan = records(Path("results/v27-inputs.csv"))

    def sample(self, name):
        kind, seed, spec, methods = CASES[name]
        rows, checks = [], []
        t = datetime(2026, 1, 1, tzinfo=timezone.utc)
        for shape in shapes_of(spec):
            m,k,n = shape
            expected = [r for r in self.plan if r["case"] == name and
                        tuple(int(r[f]) for f in ("m","k","n")) == shape]
            self.assertEqual({r["method"] for r in expected},set(methods))
            for r in expected:
                checks.append(f"verified kind={kind} shape={m}x{k}x{n} seed={seed} "
                              f"method={r['method']} count={m*n} different=0 checksum=12345678 sha256={'a'*64}")
            for j in range(-1,6):
                order = expected if j<0 or j%2 == 0 else expected[::-1]
                for i,r in enumerate(order):
                    rows.append(dict(r, round=str(j), order=str(i), device_us="1000", cycles="700000",
                                     l1d_access="250", l1d_miss="12", overflow="0", max_error="0",
                                     midr="410fb767", cache_type="1d152152", version="27", utc=t.isoformat()))
                    t += timedelta(milliseconds=1)
        return rows,"\n".join(checks)

    def test_all_cases(self):
        count = 0
        for name in CASES:
            rows,log = self.sample(name)
            match_plan(name, rows, self.plan)
            stats = list(check(name,rows,log))
            for comparison in effects(name,rows):
                self.assertEqual(comparison[6:15], ("1.000000",)*9)
            self.assertEqual(len(stats)*7, len(rows))
            count += len(stats)
        self.assertEqual(count,len(self.plan))

    def test_two_orders(self):
        rows, _ = self.sample("mnist")
        # Artificial 2x acceleration together with a 4x penalty for a
        # method appearing in the first position of a two-method pair.
        for r in rows:
            early = int(r["round"]) % 2 == 0
            if r["method"] == "pair8":
                r["device_us"] = "8000" if early else "2000"
            if r["method"] == "pair8-match":
                r["device_us"] = "1000" if early else "4000"
        pair, = [row for row in effects("mnist",rows) if row[4:6] == ("pair8","pair8-match")]
        self.assertEqual(set(pair[9:11]), {"0.500000", "8.000000"})
        self.assertEqual(pair[11:14], ("2.000000",)*3)
        with self.assertRaises(ValueError):
            list(effects("mnist", rows[:-1]))

    def test_rejections(self):
        name = "diagonal"
        for field,value in (("version","25"),("crc","bad"),("order","8"),("cycles","500000"),
                            ("overflow","1"),("midr","00000000"),("max_error","nan")):
            rows,log = self.sample(name)
            rows[-1][field] = value
            with self.assertRaises(ValueError):
                list(check(name,rows,log))
        rows,log = self.sample(name)
        with self.assertRaises(ValueError):
            match_plan(name,rows[1:],self.plan)
        with self.assertRaises(ValueError):
            list(check(name,rows[:-1],log))
        for changed in (log.replace("different=0","different=1",1),
                        log.replace("sha256=a","sha256=b",1),log.splitlines()[0]):
            with self.assertRaises(ValueError):
                list(check(name,rows,changed))
        # Swap two entries, retaining consecutive order values. Only the
        # paired reversal invariant should fail here.
        rows[-1], rows[-2] = rows[-2], rows[-1]
        for field in ("order","utc"):
            rows[-1][field],rows[-2][field] = rows[-2][field],rows[-1][field]
        with self.assertRaisesRegex(ValueError, "reversed"):
            list(check(name,rows,log))
