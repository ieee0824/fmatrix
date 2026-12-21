"""Offline checks of the square trial. No device or large data files needed."""
from copy import deepcopy
import json
import unittest

from tiled_trial import N, PLAN, W, audit, plan


class TestTiledTrial(unittest.TestCase):
    def setUp(self):
        self.expected = json.loads(PLAN.read_text())
        self.ref = dict(output_sha256="c"*64, checksums=[f"{x:08x}" for x in range(N//W)])
        r = self.r = deepcopy(self.expected)
        for i, tile in enumerate(r["tiles"]):
            tile.update(version=27, verifier="accelerate-fp64-exact", max_normalized_error=0,
                        different_from_rounded_fp64=0, verified_elements=N*W,
                        checksum=self.ref["checksums"][i], returned_bytes=N*W*3, packed_chunks=64,
                        utc=f"2026-12-21T19:00:0{i}Z", device_us=1500, prepare_ns=250,
                        upload_ns=4000, command_ns=1500100, download_ns=1000,
                        transfer_compute_ns=1505200)
        r.update(output_sha256=self.ref["output_sha256"], load1_before=3, load1_after=4,
                 process_ns=20_000_000, prepare_ns=2100)
        for key in ("returned_bytes", "verified_elements", "device_us", "transfer_compute_ns"):
            r[key] = sum(t[key] for t in r["tiles"])

    def test_exact(self):
        self.assertEqual(plan(self.r), self.expected)
        result = audit(self.r, self.expected, self.ref)
        self.assertEqual(result["verified_elements"], 67108864)
        self.assertEqual(result["packed_chunks"], 512)
        self.assertEqual(result["encoded_bytes"], 64563264)
        self.assertEqual(result["max_request_plus_product_bytes"], 41624888)

    def test_incomplete(self):
        for field, value in (("tiles", self.r["tiles"][:-1]), ("tiles", self.r["tiles"][::-1]),
                             ("max_product_bytes", 0), ("verified_elements", 8), ("process_ns", 0),
                             ("device_us", 3), ("output_sha256", "b"*64), ("load1_after", float("nan"))):
            with self.subTest(field=field), self.assertRaises(ValueError):
                audit(dict(self.r, **{field: value}), self.expected, self.ref)

    def test_sized_by_encoded_cost(self):
        sized = dict(self.r,budget_bytes=40<<20,layout_ns=3000,
                     dense_requests_bytes=(N//W)*(4*N*(N+W)+24))
        self.assertEqual(audit(sized,self.expected,self.ref)["layout_ns"],3000)
        for field,value in (("budget_bytes",10<<20),("dense_requests_bytes",1),("layout_ns",10**10)):
            with self.subTest(field=field),self.assertRaises(ValueError):
                audit(dict(sized,**{field:value}),self.expected,self.ref)

    def test_bad_last_tile(self):
        for field, value in (("utc", self.r["tiles"][0]["utc"]), ("checksum", "00000000"),
                             ("first_column", 1), ("first_row", 1), ("mode", 53), ("verified_elements", 0),
                             ("max_normalized_error", 0.000001), ("different_from_rounded_fp64", 1),
                             ("version", 25), ("verifier", ""), ("upload_ns", 10**9),
                             ("packed_chunks", 0), ("returned_bytes", 0), ("encoded_bytes", 0)):
            other = deepcopy(self.r)
            other["tiles"][-1][field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                audit(other, self.expected, self.ref)


if __name__ == "__main__":
    unittest.main()
