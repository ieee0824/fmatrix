from copy import deepcopy
from datetime import datetime, timedelta, timezone
from itertools import permutations
import json
from pathlib import Path
import unittest

from grid_repeat import analyze, NAMES, ORDERS, HEADER


class GridBalance(unittest.TestCase):
    def setUp(self):
        # Reorder a copy of the archived pilot to test only the analysis.
        plan = [json.loads(s) for s in Path("results/pi-v27-grid.jsonl").read_text().splitlines()]
        t = datetime(2026, 1, 1, tzinfo=timezone.utc)
        self.rows = []
        for i, order in enumerate(ORDERS):
            for j, idx in enumerate(order):
                row = deepcopy(plan[idx])
                for part in row["tiles"]:
                    part["utc"] = t.isoformat()
                    t += timedelta(seconds=3)
                row.update(name=NAMES[idx], round=i, order=j, process_ns=100_000_000_000,
                           load1_before=2, load1_after=2.5, retries=0)
                self.rows.append(row)

    def test_balanced(self):
        self.assertEqual(set(ORDERS), set(permutations(range(3))))
        for i in range(0,6,2):
            self.assertEqual(ORDERS[i], ORDERS[i+1][::-1])
        rows = list(analyze(self.rows))
        self.assertEqual(len(rows),4)
        self.assertTrue(all(len(row)==len(HEADER) for row in rows))
        self.assertEqual(rows[-1][17],6)
        self.assertEqual(rows[-1][14], rows[-1][16])
        self.rows[1]["load1_before"]=13
        self.assertEqual(list(analyze(self.rows))[-1][17],5)

    def test_incomplete_or_corrupted(self):
        with self.assertRaises(ValueError):
            list(analyze(self.rows[:-1]))
        for k,v in (("order",99), ("output_sha256","0"*64), ("process_ns",1), ("retries",-1)):
            broken=self.rows[:-1]+[dict(self.rows[-1], **{k:v})]
            with self.subTest(field=k), self.assertRaises(ValueError):
                list(analyze(broken))


if __name__=="__main__":
    unittest.main()
