"""Test auditing with generated metadata only. Never touches a board."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from products import CASES, trials
from usb_report import check_repeat, load, read_plans, summarize


class TestSummary(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.path = Path(temp.name) / "run.jsonl"
        self.plans = read_plans()

    def sample(self, *names):
        records = []
        messages = []
        for name in names:
            for r, idx, fmt in trials(CASES[name]):
                p = self.plans[name, fmt]
                messages.append(f"{name} {fmt} {r}")
                download = 2000 if p["pack_output"] else 5000
                if r == 3 and idx == 1:
                    messages.append("retry after serial timeout, op 28 index 1")
                    download += 4000000000
                size = p["output_bytes"]
                records.append(dict(p, round=r, order=idx, version=20, output_sha256="d"*64,
                                  checksum="77d56861", verified_elements=size//4,
                                  different_from_rounded_fp64=0, max_normalized_error=0,
                                  returned_bytes=size//2 if p["pack_output"] else size,
                                  packed_chunks=1 if p["pack_output"] else 0,
                                  upload_ns=1000, command_ns=2100, device_us=2,
                                  download_ns=download, transfer_compute_ns=3100+download,
                                  load1_before=2, load1_after=4 if r == 1 else 2.1,
                                  prepare_ns=900))
        self.path.with_suffix(".log").write_text("\n".join(messages))
        return records

    def read(self, records):
        self.path.write_text("\n".join(map(json.dumps, records)))
        return load([self.path], False)

    def test_paired(self):
        data = self.read(self.sample("output"))
        base, other = summarize("output", data["output"])
        self.assertEqual(other["paired_total_ratio"], "1.5000")
        self.assertEqual(other["no_retry_pairs"], 5)
        self.assertEqual(other["matched_load_pairs"], 4)
        self.assertEqual(other["matched_load_ratio"], "1.5000")
        self.assertEqual(other["base_first_ratio"], "1.5000")
        self.assertEqual(other["base_last_ratio"], "1.5000")
        self.assertEqual(base["retries"] + other["retries"], 1)
        with self.assertRaisesRegex(ValueError, "missing cases"):
            load([self.path], True)

    def test_all(self):
        rows = self.sample(*CASES)
        self.read(rows)
        load([self.path], True)
        for bad in (rows[:-1], rows + rows[-1:], list(reversed(rows))):
            with self.assertRaises(ValueError):
                self.read(bad)

    def test_repeat(self):
        first = self.read(self.sample("match", "match-cross"))
        sample = self.sample("match")
        sample[0]["prepare_ns"] += 1
        other = self.read(sample)
        check_repeat(first, other)
        for key, value in (("output_sha256", "b"*64), ("order", 42), ("version", 25)):
            old = other["match"][0][key]
            other["match"][0][key] = value
            with self.assertRaisesRegex(ValueError, "differs from reference"):
                check_repeat(first, other)
            other["match"][0][key] = old

    def test_same_output_across_versions(self):
        rows = self.sample("ram", "row16")
        rows[0]["version"] = 14
        self.read(rows)
        for k, value in (("verified_elements", 0), ("output_sha256", "f"*64), ("encoded_bytes", 1),
                         ("transfer_compute_ns", 0), ("returned_bytes", 0), ("packed_chunks", 3)):
            with self.subTest(field=k), self.assertRaises(ValueError):
                self.read([dict(rows[0], **{k: value}), rows[1]])


if __name__ == "__main__":
    unittest.main()
