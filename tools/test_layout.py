import csv
import io
import unittest

from armprobe import layout_cases as inputs, layout_report as report, probe


class BlockLayoutTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.DEFAULT / "unified.csv").open() as source:
            content = source.read()
        cls.raw = [r for r in csv.DictReader(io.StringIO(content)) if
                   r["suite"] == "permutation" and r["case"].startswith("alternating-")]
        cls.buffer = report.render(io.StringIO(content), complete=True)
        cls.rows = list(csv.DictReader(io.StringIO(cls.buffer)))

    def test_complete(self):
        self.assertEqual((report.DEFAULT / "summary.csv").read_text(), self.buffer)
        self.assertEqual(len(self.rows), 704)
        self.assertEqual(sum(int(r["m"]) for r in self.rows), 110808)
        self.assertEqual(len({(r["suite"], r["case"]) for r in self.rows}), 51)

    def test_even_vectors_and_boundary(self):
        rows = [r for r in self.rows if r["suite"] == "permutation"]
        self.assertEqual(len({r["answer"] for r in rows}), 1)
        self.assertEqual(len({r["inputs"] for r in rows}), 4)
        self.assertEqual(len({r["nnz"] for r in rows}), 1)
        for p in inputs.problems("permutation"):
            _, expected = p.encode()
            got = next(r for r in rows if r["case"] == p.name)
            for k, v in expected.items():
                self.assertEqual(str(v), got[k])
        self.assertRaises(ValueError, inputs.Problem("wide", 1, 2, [0, 16], [3, -7]).encode)
        self.assertRaises(ValueError, inputs.Problem("ragged", 1, 3, [0, 1], [3, -7]).encode)

    def test_calibration(self):
        sample = [40, 15, 0, 60, 0, 0, 0, 0, 0, 3, 0, 0, 0, 12, 8, 6, 8, 48, 2, 12, 1]
        probe.validate_branches(dict(enumerate(sample)))
        for i in range(len(sample)):
            bad = sample.copy()
            bad[i] += 1
            self.assertRaises(AssertionError, probe.validate_branches, dict(enumerate(bad)))

    def test_mutations(self):
        def check(rows):
            text = io.StringIO()
            w = csv.DictWriter(text, list(self.raw[0]))
            w.writeheader()
            w.writerows(rows)
            text.seek(0)
            report.render(text)

        check(self.raw)
        self.assertRaises(ValueError, check, self.raw[:-1])
        self.assertRaises(ValueError, check, self.raw + self.raw[:1])
        for field in ("inputs", "answer", "offset", "right_offset", "nonflat", "bcc", "taken",
                      "flips", "model_mispredict", "arena_read_B", "work_read_B", "work_B",
                      "insns", "arena_B", "dst_write_B", "retained_B", "l1_rmiss", "work_rmiss"):
            with self.subTest(field=field):
                bad = [r.copy() for r in self.raw]
                row = next(r for r in bad if r["layout"] == "separate" and r["skip"] == "1"
                           and r["phase"] == "mul")
                row[field] = "1000000000"
                with self.assertRaises(ValueError):
                    check(bad)

    def test_merging_adjacent_blocks(self):
        """In an infinite cache, every separated run of used payloads costs
        one additional line on a 4-byte shift, independently of length."""
        for case in inputs.problems("align"):
            a = case.left
            flags = [min(a[i:i+64]) != max(a[i:i+64]) for i in range(0, len(a), 64)]
            runs = sum(v and (i == 0 or not flags[i-1]) for i, v in enumerate(flags))
            lines = {i+d for i, yes in enumerate(flags) if yes for d in (0, 1)}
            self.assertEqual(len(lines), sum(flags)+runs)
            by_offset = {int(r["offset"]): int(r["arena_rmiss"]) for r in self.rows if
                         r["suite"] == "align" and r["case"] == case.name and
                         r["layout"] == "separate" and r["skip"] == "1"}
            # The finite cache also incurs set conflicts.
            self.assertEqual(len(by_offset), 8)
            self.assertLessEqual(abs(by_offset[4]-by_offset[0]-runs), 5)


class IndexedLayoutTests(unittest.TestCase):
    def test_complete(self):
        with (report.INDEXED / "unified.csv").open() as src:
            buf = report.render(src, complete=True, indexed=True)
        self.assertEqual((report.INDEXED / "summary.csv").read_text(), buf)
        rows = list(csv.DictReader(io.StringIO(buf)))
        self.assertEqual(len(rows), 467)
        self.assertEqual(sum(int(r["m"]) for r in rows), 85057)
        self.assertEqual(len({(r["suite"], r["case"]) for r in rows}), 55)
        for row in rows:
            if row["layout"] == "index":
                blocks, flat, roots = (int(row[f]) for f in ("nonflat", "constant", "m"))
                self.assertEqual(int(row["retained_B"]), 36*blocks + 4*(flat+roots)+60)
            if row["layout"] == "signed":
                self.assertEqual(row["signed"], "1")
            if row["layout"] == "natural" and int(row["k"]) % 64 == 0:
                self.assertEqual(int(row["arena_B"]), 40)
        self.assertTrue(any(row["signed"] == "0" for row in rows))

    def test_headers_are_aligned(self):
        packet, tests = inputs.series("edges", indexed=True)
        pos = 32
        for meta, codes in tests:
            self.assertEqual(pos % 32, 0)
            index = pos+((16+4*len(codes)+31) & ~31)
            length = int.from_bytes(packet[pos:pos+4], "little")
            self.assertEqual(index % 32, 0)
            self.assertGreaterEqual(pos+length, index+(meta["m"]+1)*meta["k"]+4*meta["m"])
            self.assertEqual(6 in codes, bool(meta["signed"]))
            pos += length
        self.assertEqual(pos, len(packet))

    def test_bad_indexed(self):
        with (report.INDEXED / "unified.csv").open() as src:
            raw = [r for r in csv.DictReader(src) if r["case"] == "flat-16"]
        for field in ("signed", "constant", "work_read_B", "retained_B", "arena_B", "work_B"):
            with self.subTest(field=field):
                rows = [r.copy() for r in raw]
                for r in rows:
                    if field in ("signed", "constant") or r["layout"] == "index":
                        r[field] = "0"
                stream = io.StringIO()
                w = csv.DictWriter(stream, list(raw[0]))
                w.writeheader()
                w.writerows(rows)
                stream.seek(0)
                with self.assertRaises(ValueError):
                    report.render(stream, indexed=True)


class BitmapLayoutTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with (report.MASKED / "unified.csv").open() as src:
            cls.buffer = report.render(src, complete=True, bitmap=True)
            src.seek(0)
            cls.raw = [r for r in csv.DictReader(src) if r["case"] == "boundary-004097"]
        cls.rows = list(csv.DictReader(io.StringIO(cls.buffer)))

    def test_complete(self):
        self.assertEqual((report.MASKED / "summary.csv").read_text(), self.buffer)
        self.assertEqual(len(self.rows), 472)
        self.assertEqual(sum(int(r["m"]) for r in self.rows), 88704)
        self.assertEqual(len({(r["suite"], r["case"]) for r in self.rows}), 68)

    def test_occupied(self):
        for p in inputs.problems("boundaries"):
            _, meta = p.encode(True, True)
            independent = {(j//p.k, (j%p.k)//2048) for j, a in enumerate(p.left) if a}
            self.assertEqual(len(independent), meta["occupied"])
            row = next(r for r in self.rows if r["case"] == p.name)
            self.assertEqual(int(row["occupied"]), meta["occupied"])

    def test_width_cost(self):
        narrow = {r["case"]: r for r in self.rows if r["layout"] == "blocks4"}
        for r in self.rows:
            if r["layout"] != "blocks8" or r["case"] not in narrow:
                continue
            a = narrow[r["case"]]
            u = int(a["nonflat"])+int(a["constant"])
            h = int(a["occupied"])
            if u:
                self.assertEqual(int(a["mul_insns"])-int(r["mul_insns"]), 3*u+10*h+1)
                self.assertEqual(int(r["retained_B"])-int(a["retained_B"]), 32*u+3)
                self.assertLess(int(r["fresh_insns"]), int(a["fresh_insns"]))
            else:
                self.assertEqual(int(a["work_B"]), 0)
                self.assertEqual(r["fresh_insns"], a["fresh_insns"])

    def test_mutations(self):
        for field in ("occupied", "signed", "constant", "bcc", "insns", "work_read_B", "work_B",
                      "arena_B", "retained_B"):
            with self.subTest(field=field):
                rows = [r.copy() for r in self.raw]
                for row in rows:
                    if field == "occupied" or (row["layout"] == "blocks8" and row["phase"] == "mul"):
                        row[field] = str(int(row[field])+1)
                stream = io.StringIO()
                w = csv.DictWriter(stream, list(rows[0]))
                w.writeheader()
                w.writerows(rows)
                stream.seek(0)
                self.assertRaises(ValueError, report.render, stream, bitmap=True)
