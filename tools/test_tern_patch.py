"""Check the independent correction strata before collecting times."""
import csv
import tempfile
import unittest
from pathlib import Path

from tern_load import comparisons
from tern_product import patch_profile,shape_methods
from tern_series import contrasts


class PatchInputs(unittest.TestCase):
    def test_contrasts(self):
        data = patch_profile()
        self.assertEqual(len(data),216)
        self.assertEqual(sum(v["fallback"]=="true" for _,v in data.values()),20)
        for i,p in data.values():
            m,k,n = (int(p[h]) for h in ("m","k","n"))
            methods = shape_methods("patch",m,k,n)
            self.assertEqual(len(methods),18)
            pairs = contrasts("patch",n,k)
            self.assertEqual(len(pairs),len(set(pairs)))
            for a,b,refs in comparisons("patch",n,k,methods):
                self.assertTrue({a,*refs}<=methods)
                if b=="all8":
                    self.assertEqual(len(refs),3)
            self.assertIn("pairfix/delayed",pairs)
            self.assertIn("copypairfix/pairfix",pairs)
            self.assertIn("delayed/fastrepair",pairs)
            self.assertIn("fastrepair/repair",pairs)

    def test_tamper(self):
        data = [v for _,v in patch_profile().values()]
        with tempfile.TemporaryDirectory() as name:
            path=Path(name)/"test.csv"
            for field in ("rare","events","repair_B","case","seed","eligible","sha256","nnz","fallback"):
                with path.open("w") as f:
                    w=csv.DictWriter(f,fieldnames=list(data[0]),lineterminator="\n")
                    w.writeheader()
                    w.writerow(dict(data[0],**{field:"-1"}))
                    w.writerows(data[1:])
                with self.subTest(field=field),self.assertRaises(ValueError):
                    patch_profile(path)


if __name__=="__main__":
    unittest.main()
