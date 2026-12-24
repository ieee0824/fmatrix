import csv
import io
import unittest

from armprobe import panel4_report as pr


class PanelTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.batches = {}
        for offsets, path in ((False, pr.DEFAULT), (True, pr.OFFSETS)):
            with (path/"unified.csv").open() as stream:
                buf = pr.render(stream, complete=True, offsets=offsets)
                stream.seek(0)
                raw = [r for r in csv.DictReader(stream) if r["case"] == "nested-0008-shuffle"]
            rows = list(csv.DictReader(io.StringIO(buf)))
            cls.batches[offsets] = path, buf, raw, rows

    def test_complete(self):
        for offsets, (path, buf, _, rows) in self.batches.items():
            self.assertEqual((path/"summary.csv").read_text(), buf)
            self.assertEqual(len(rows), 1264 if offsets else 869)
            self.assertEqual(len({r["case"] for r in rows}), 79)
            self.assertEqual(sum(4*int(r["m"]) for r in rows), 885184 if offsets else 608564)

    def test_common_inputs(self):
        def meta(offsets):
            return {r["case"]: tuple(r[k] for k in pr.META) for r in self.batches[offsets][3]}
        self.assertEqual(meta(False), meta(True))
        rows = [r for r in self.batches[True][3] if r["method"] == "four-tight"]
        for h, expected in (("1", 7), ("2", 9)):
            self.assertEqual(sum(r["offset"+h] != r["near"+h] for r in rows), expected)

    def test_panel_comparisons(self):
        for offsets, (_, _, _, rows) in self.batches.items():
            by = {}
            for r in rows:
                by.setdefault(r["case"], {})[r["method"]] = int(r["fresh_insns"])
            for g in by.values():
                for name in pr.cases.BASES:
                    self.assertLess(g["four-"+name], g["one-"+name])
            ctrl = {"four-dense", "four-csr"}
            if offsets:
                ctrl.update(("four-tight", "four-index"))
            self.assertEqual(sum(min(g.values()) < min(g[x] for x in ctrl) for g in by.values()),
                             57 if offsets else 62)

    def test_mutations(self):
        for offsets, (_, _, raw, _) in self.batches.items():
            def verify(rows):
                stream = io.StringIO()
                w = csv.DictWriter(stream, list(raw[0]))
                w.writeheader()
                w.writerows(rows)
                stream.seek(0)
                pr.render(stream, offsets=offsets)
            verify(raw)
            self.assertRaises(ValueError, verify, raw[1:])
            self.assertRaises(ValueError, verify, raw+raw[:1])
            for field in ("work_B", "retained_B", "work_read_B", "bcc", "insns", "inputs", "records",
                          "arena_B", "answer", "method", "column", "phase", "dst_write_B", "shared"):
                with self.subTest(field=field, offsets=offsets):
                    records = [r.copy() for r in raw]
                    kind = "four-offsetshared" if offsets else "one-shared"
                    row = next(r for r in records if r["method"] == kind and r["phase"] == "mul")
                    row[field] += "1"
                    self.assertRaises(ValueError, verify, records)

    def test_chunk_bounds(self):
        raw = self.batches[True][2]
        for h in ("1", "2"):
            stream = io.StringIO()
            w = csv.DictWriter(stream, list(raw[0]))
            w.writeheader()
            w.writerows(dict(r, **{"offset"+h: int(r["near"+h])-1}) for r in raw)
            stream.seek(0)
            with self.assertRaisesRegex(ValueError, "invalid extra segment count"):
                pr.render(stream, offsets=True)

class PanelCostTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        from armprobe import panel_cost
        cls.cost = panel_cost
        cls.before = panel_cost.read(pr.OFFSETS)
        cls.after = panel_cost.read(panel_cost.FUSED)

    def test_replay(self):
        with (self.cost.FUSED/"unified.csv").open() as stream:
            out = pr.render(stream, complete=True, offsets=True)
        self.assertEqual(out, (self.cost.FUSED/"summary.csv").read_text())
        for path, buf in self.cost.compare(self.before, self.after).items():
            self.assertEqual(buf, (self.cost.FUSED/path).read_text())

    def test_envelope(self):
        # Check ties, parallel lines, noninteger crossings, very long horizons.
        import random
        rng = random.Random(4489)
        for _ in range(77):
            prices = {str(i): (rng.randrange(80), rng.randrange(17)) for i in range(14)}
            spans = list(self.cost.intervals(prices))
            self.assertEqual(spans[0][0], 1)
            self.assertEqual(spans[-1][1], 0)
            for n in range(1, 90):
                best = min(prices, key=lambda x: (prices[x][0]+n*prices[x][1], prices[x][1], x))
                got = [x for lo, hi, x in spans if lo <= n and (not hi or n <= hi)]
                self.assertEqual(got, [best])
        prices = {"a": (1, 10), "b": (2**60+1, 9), "c": (1, 10)}
        self.assertEqual(list(self.cost.intervals(prices)), [(1, 2**60-1, "a"), (2**60, 0, "b")])

    def test_changed_counters(self):
        from copy import deepcopy
        key = ("images", "mnist-4")
        before = {key: self.before[key]}
        for phase, field in (("left", "arena_read_B"), ("fresh", "insns"), ("mul", "bcc"),
                             ("right", "loads"), ("left", "retained_B")):
            after = {key: deepcopy(self.after[key])}
            after[key]["four-index"][phase, 0][field] += 1
            self.assertRaises(ValueError, self.cost.compare, before, after)
