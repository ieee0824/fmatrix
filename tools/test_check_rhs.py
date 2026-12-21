import unittest
from pathlib import Path

from check_rhs import COUNTS, N, check_log, records, table


class BatchChecks(unittest.TestCase):
    def test_output_integrity(self):
        reference = {}
        for count in COUNTS:
            text = Path(f"results/m2-rhs-{count}.log").read_text()
            sizes = check_log(text,count,reference)
            self.assertEqual(set(sizes),set(N))
            wrong = text.replace("verified patch outputs=", "verified patch outputs=99",1)
            with self.assertRaises(ValueError):
                check_log(wrong,count,reference)
        self.assertEqual(len(reference),len(N)*8)
        with self.assertRaises(ValueError):
            check_log(text.replace(reference[512,0],reference[512,1]),8,reference)

    def test_reject_bad_records(self):
        sizes = {n:10 for n in N}
        rows = records(Path("results/m2-rhs-4.csv"))
        out = list(table(rows,4,sizes))
        self.assertEqual(len(out),6)
        for bad in [rows[:-1],rows+rows[:1],rows[::-1]]:
            with self.assertRaises(ValueError):
                list(table(bad,4,sizes))
        for key,value in [("cpu","nan"),("pre","-1"),("kind","diagonal-rhs8"),("k","1")]:
            with self.subTest(key=key), self.assertRaises(ValueError):
                list(table([dict(rows[0],**{key:value}),*rows[1:]],4,sizes))


if __name__=="__main__":
    unittest.main()
