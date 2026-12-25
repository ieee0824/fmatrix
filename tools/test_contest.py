"""Negative controls for paired timings and traffic validation."""
from datetime import datetime, timedelta, timezone
import gzip
from pathlib import Path
import tempfile
import unittest

import chain_native as cn
import contest_arm as arm
import contest_common as cm
import contest_native as nt
import contest_native_report as host


class Contest(unittest.TestCase):
    def test_payback_includes_exact_tie(self):
        for x in range(-7, 8):
            for gain in range(-4, 5):
                want = next((n for n in range(1, 10) if all(
                    x <= t*gain for t in range(n, 25))), "never")
                self.assertEqual(arm.payback(x, gain), want)

    def test_inputs_and_pairs(self):
        refs = cm.archive()
        self.assertEqual(len(refs), 85)
        self.assertEqual(sum(int(r["m"])*4 for r in refs.values()), 82672)
        self.assertEqual(len(nt.schedule(refs)), 340)
        for native, names in [(False, cm.contest.NAMES), (True, cm.NAMES)]:
            for a, b in cm.comparisons(native):
                self.assertIn(a, names)
                self.assertIn(b, names)
                self.assertNotEqual(a, b)

    def test_rows_and_scratch(self):
        p = {"plan": "mixed", "classes": 2, "visits": 5, "references": 3}
        r = dict(method="partial", phase="fresh", case="tiny", m=7, k=16, work_B=160,
                 work_read_B=128, dst_read_B=112, dst_write_B=224)
        aux = ({"tiny": p}, {}, {}, {})
        arm.check_traffic(r, aux)
        for k in ("work_B", "work_read_B", "dst_read_B", "dst_write_B"):
            with self.assertRaises(ValueError):
                arm.check_traffic(r | {k: r[k]+16}, aux)
        t = dict(r, method="route-compact", work_B=0, work_read_B=0,
                 dst_read_B=96, dst_write_B=160)
        aux[3]["tiny", "compact"] = {"links": 3}
        arm.check_traffic(t, aux)
        with self.assertRaises(ValueError):
            arm.check_traffic(t | {"dst_read_B": 64}, aux)

    def sample(self, jobs):
        start = datetime(2026, 1, 1, tzinfo=timezone.utc)
        for job in jobs:
            for i in range(nt.PAIRS):
                for rev in range(2):
                    for j, name in enumerate(cm.NAMES[::1-2*rev]):
                        start += timedelta(milliseconds=1)
                        wall = 20000 if name == "csr" else 10000
                        yield dict(window=job["window"], start=start.isoformat(), pair=i, **{"pass": rev},
                                   position=j, method=name, reps=1, wall_ns=wall, cpu_ns=wall,
                                   probe_reps=2, pre_ns=400, post_ns=400, thread_ns=wall,
                                   case=job["case"], mode="contest", order_seed=job["order_seed"],
                                   m=2, k=4, n=4, products=1, inputs="a", answer="b", left_B=8,
                                   work_B=0, groups=0, cap=0, goarch="arm64")

    def test_archive_rejects_drift(self):
        refs = {"tiny": dict(suite="toy", m=2, k=4, n=4, inputs="a", answer="b")}
        jobs = nt.schedule(refs)
        rows = list(self.sample(jobs))
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path/"plan.csv").write_text(cn.csv_text(jobs))

            def parse(seq):
                with gzip.open(path/"raw.csv.gz", "wt") as f:
                    f.write(cn.csv_text(seq))
                return host.load(path, refs, check_sizes=False)

            data = parse(rows)
            res = host.compare(data["tiny"], "partial", "csr")
            self.assertEqual((res["speed"], res["thread_speed"], res["passed"]),
                             ("2.00000000", "2.00000000", 24))
            self.assertEqual(host.combine([res])["total_pairs"], 24)
            for k, bad in (("answer", "c"), ("start", rows[2]["start"]), ("window", 1),
                           ("position", 9), ("order_seed", 9999), ("reps", 0),
                           ("method", "unknown"), ("left_B", 17), ("thread_ns", 0)):
                with self.subTest(k=k), self.assertRaises(ValueError):
                    parse([dict(rows[0], **{k: bad})]+rows[1:])
            with self.assertRaises(ValueError):
                parse(rows[1:])
            with self.assertRaises(ValueError):
                parse(rows+rows[:1])


if __name__ == "__main__":
    unittest.main()
