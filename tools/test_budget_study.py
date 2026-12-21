"""Offline arithmetic, data-bookkeeping and static-stack checks."""
from copy import deepcopy
import json
from pathlib import Path
import unittest

from budget_study import dense, measure, split_cost
from stack27 import frames


class Planning(unittest.TestCase):
    def test_dense_cost(self):
        for n in (3, 9, 15, 32):
            for room in (1, 8*n+28, 17*n+30, 2000, 1 << 20):
                costs = []
                for h in range(1, n+1):
                    for w in range(1, n+1):
                        peak = 24+4*(n*h+n*w+h*w)
                        if peak <= room:
                            p, q = (n+h-1)//h, (n+w-1)//w
                            costs.append((24*p*q+4*n*n*(p+q), peak))
                if not costs:
                    with self.assertRaises(ValueError):
                        dense(n, room)
                    continue
                row = dense(n, room)
                self.assertEqual(min(costs), (row["raw_payload"]+24*row["raw_requests"],
                                              row["raw_peak"]))

    def test_raw_limits(self):
        constrained = dense(8192, 40 << 20)
        self.assertEqual(constrained["raw_requests"], 180)
        self.assertEqual(constrained["raw_payload"], 27*256 << 20)
        self.assertEqual(dense(8192, 145 << 20)["raw_requests"], 16)

    def test_size_and_coverage(self):
        plan = json.loads(Path("results/tiles-8192-plan.json").read_text())
        plan["budget_bytes"] = 40 << 20
        self.assertEqual(measure(plan, 40)["encoded_payload"], 64563264)
        for field, value in (("first_column", 0), ("encoded_bytes", 0), ("n", 100), ("mode", 43)):
            copy = deepcopy(plan)
            copy["tiles"][-1][field] = value
            with self.assertRaises(ValueError):
                measure(copy, 40)
        with self.assertRaises(ValueError):
            measure(plan, 39)

    def test_dictionary_accounting(self):
        rows = [dict(encoded_requests=n, encoded_payload=11*n+73) for n in (27,10,4)]
        self.assertEqual(split_cost(rows), (11, 73))
        rows[1]["encoded_payload"] += 1
        with self.assertRaises(ValueError):
            split_cost(rows)

    def test_static_call_paths(self):
        su = "".join(f"file.c:1:{k}\t{v}\tstatic\n" for k,v in
                     (("run",32), ("packed_result",48), ("compute",16), ("patch16",8)))
        listing = """00000000 <run>:
 0: bl 0x10 <compute>
 4: b 0x20 <packed_result>
00000010 <compute>:
 10: bl 0x40 <patch16>
00000020 <packed_result>:
00000040 <patch16>:
 40: bl 0x50 <outer>
00000050 <outer>:
 50: push {r4, r5, r6, r7, r8, lr}
 54: vpush {d8, d9, d10, d11, d12}"""
        used, size, path = frames(su, listing)
        self.assertEqual((used["outer"], size), (64, 120))
        self.assertEqual(path, ["run", "compute", "patch16", "outer"])
        for bad in (listing+"\n 58: blx r1", listing+"\n 58: bl 0x50 <outer>"):
            with self.assertRaises(ValueError):
                frames(su, bad)
        with self.assertRaises(ValueError):
            frames(su.replace("static", "dynamic"), listing)


if __name__ == "__main__":
    unittest.main()
