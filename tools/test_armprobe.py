import csv
import io
import unittest

from armprobe import cycle_report, diagnostics, repeat_report, report


def case(filename, name):
    with (report.DEFAULT / filename).open() as f:
        return [r for r in csv.DictReader(f) if r["case"] == name]


def summary(rows):
    buf = io.StringIO()
    writer = csv.DictWriter(buf, list(rows[0]))
    writer.writeheader()
    writer.writerows(rows)
    buf.seek(0)
    return {r["method"]: r for r in report.summarize(buf)}


class TestArmReport(unittest.TestCase):
    def setUp(self):
        self.raw = case("controls.csv", "noise-64x64x64")

    def test_exclusive_inputs(self):
        data = summary(self.raw)
        inputs = {r["method"]: int(r["insns"]) for r in self.raw if r["phase"] == "input"}
        self.assertEqual(data["dense"]["input_insns"], 0)
        self.assertEqual(data["degree"]["input_insns"], sum(inputs.values()))
        self.assertEqual(data["one-left"]["input_insns"], inputs["left"])
        self.assertEqual(data["one-right"]["input_insns"], inputs["right"])
        self.assertEqual(data["dense"]["min_mul"], 1)
        for product in data.values():
            self.assertEqual(product["first_insns"], product["input_insns"] +
                             product["prepare_insns"] + product["mul_insns"])
            self.assertEqual(product["out_B"], 8*64*64)
            self.assertGreaterEqual(product["cold_B"], 2*product["out_B"])

    def test_distinguish_starting_points(self):
        data = summary(case("gaps.csv", "gaps-29917-1024x3600x1024"))
        a, b = data["unit"], data["point"]
        self.assertEqual(a["mul_insns"], b["mul_insns"])
        self.assertEqual(a["input_insns"], 0)
        self.assertGreater(b["input_insns"], 0)
        self.assertEqual(a["start"], "gaps")
        self.assertEqual(b["start"], "dense")
        self.assertEqual(a["min_first"], 1)
        self.assertIn(1, [r["min_first"] for r in data.values() if r["start"] == "dense"])

    def test_reject_incomplete(self):
        for mutation in [self.raw[:-1], self.raw + self.raw[:1],
                         [r for r in self.raw if r["phase"] != "input"]]:
            with self.assertRaises(ValueError):
                summary(mutation)

    def test_reject_corruption(self):
        for field in ("arena_B", "dst_write_B", "rank", "p", "s", "insns", "read_B",
                      "l1_dirty_end", "work_B"):
            with self.subTest(field=field):
                bad = [r.copy() for r in self.raw]
                row = next(r for r in bad if r["method"] == "position" and r["phase"] == "mul")
                if field in ("rank", "p", "s"):
                    for r in bad:
                        r[field] = "0"
                elif field in ("insns", "read_B", "dst_write_B"):
                    row[field] = "0"
                else:
                    row[field] = "513"
                with self.assertRaises(ValueError):
                    summary(bad)

    def test_legacy_columns(self):
        for name in ("pilot.csv", "stars-initial.csv"):
            self.assertGreater(len(summary(case(name, "signed"))), 4)

    def test_no_lower_bound_on_skipped_visits(self):
        # A signed cancellation can skip every update despite positive rank.
        data = [dict(r, v="0") for r in self.raw]
        self.assertIn("switch", summary(data))

    def test_complete_measurement(self):
        text = report.report(report.DEFAULT)
        self.assertEqual(text, (report.DEFAULT / "summary.csv").read_text())
        rows = list(csv.DictReader(io.StringIO(text)))
        self.assertEqual({r["file"] for r in rows}, {"unified.csv"})
        self.assertEqual(len(rows), 681)
        self.assertEqual(len({r["case"] for r in rows}), 68)
        self.assertEqual(sum(int(r["out_B"])//8 for r in rows), 118919275)

    def test_interleaving_changes_winner(self):
        cases = [case("unified.csv", f"{kind}-1024-32") for kind in ("waves", "woven")]
        for field in ("m", "k", "n", "za", "zb", "s", "changes", "d"):
            self.assertEqual(cases[0][0][field], cases[1][0][field])
        for data, name in zip(cases, ("word", "position")):
            self.assertEqual(summary(data)[name]["min_mul"], 1)
            self.assertEqual(summary(data)[name]["min_first"], 1)

    def test_product_variants(self):
        for name, cases, products, outputs in (
                ("runs", 68, 519, 87599818), ("scaled", 55, 446, 9385796),
                ("lifts", 112, 850, 99126646), ("streams", 152, 952, 84638479)):
            with self.subTest(name=name):
                folder = report.DEFAULT.parent / name
                text = report.report(folder)
                self.assertEqual(text, (folder / "summary.csv").read_text())
                data = list(csv.DictReader(io.StringIO(text)))
                self.assertEqual({r["file"] for r in data}, {"unified.csv"})
                self.assertEqual(len({r["case"] for r in data}), cases)
                self.assertEqual(len(data), products)
                self.assertEqual(sum(int(r["out_B"])//8 for r in data), outputs)

    def test_diagnostic_variants(self):
        for name, count in (("visits", 68), ("rank", 178), ("strata", 356),
                            ("balanced", 534), ("windows", 784)):
            with self.subTest(name=name):
                folder = report.DEFAULT.parent / name
                text = diagnostics.render(folder / "unified.csv", name)
                self.assertEqual(text, (folder / "summary.csv").read_text())
                self.assertEqual(len(list(csv.DictReader(io.StringIO(text)))), count)

    def test_repeated_rows_and_panels(self):
        for name, methods, products, outputs in (("repeat", 33, 264, 1643528),
                                                 ("panels", 58, 464, 3116928)):
            folder = report.DEFAULT.parent / name
            with (folder / "unified.csv").open() as f:
                detail, total = repeat_report.render(f)
            self.assertEqual(detail, (folder / "products.csv").read_text())
            self.assertEqual(total, (folder / "summary.csv").read_text())
            data = list(csv.DictReader(io.StringIO(total)))
            self.assertEqual(len(data), methods)
            self.assertEqual(sum(int(r["products"]) for r in data), products)
            self.assertEqual(sum(int(r["outputs"]) for r in data), outputs)

    def test_binary_cycles(self):
        for name, count, outputs in (("cycles", 178, 245536), ("detectors", 93, 139557),
                                     ("cycle-shared", 124, 186076)):
            folder = report.DEFAULT.parent / name
            text = cycle_report.render(folder / "unified.csv", detectors=name == "detectors",
                                       shared=name == "cycle-shared")
            self.assertEqual(text, (folder / "summary.csv").read_text())
            data = list(csv.DictReader(io.StringIO(text)))
            self.assertEqual(len(data), count)
            self.assertEqual(sum(int(r["m"])*int(r["n"]) for r in data), outputs)

    def test_equal_span_and_intersection_counts(self):
        a, b = [case("unified.csv", f"{kind}-1024")[0] for kind in ("tree", "zip")]
        for field in ("m", "k", "n", "za", "zb", "s", "r", "p", "d"):
            self.assertEqual(a[field], b[field])
        self.assertGreater(int(b["v"]), 2*int(a["v"]))


if __name__ == "__main__":
    unittest.main()
