"""Keep the two byte-reader schedules, capacities and output traffic distinct."""
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import checked_size, event0, inventory, method_capacity, method_names
from effects import bands
from limits_report import choices
from reuse import BIPOLAR_TOTALS, NARROW_TOTALS
from row_narrow_arm import FOLDERS, LABELS, jobs_for, read, verify


class NarrowBoard(unittest.TestCase):
    def test_both(self):
        for name,code,n,w,focus,total in (("narrow",62,56,27,54,NARROW_TOTALS),
                                          ("bipolar",63,26,18,40,BIPOLAR_TOTALS)):
            with self.subTest(family=name):
                labels = LABELS[name]
                self.assertEqual(len(labels),w)
                self.assertEqual(tuple(method_names(name)),labels)
                self.assertEqual(event0(name),"dep")
                self.assertIn(name,SETUP_FAMILIES)
                self.assertEqual(method_capacity(name),27 if name=="narrow" else 20)
                self.assertGreaterEqual(method_capacity(name),w)
                pairs = FOCUS[name].split()
                self.assertEqual(len(pairs),focus)
                self.assertEqual(len(set(pairs)),focus)
                self.assertEqual(len(total),40 if name=="narrow" else 36)
                self.assertEqual(len(total),len(set(total)))
                self.assertTrue(set(total)<=set(pairs))
                for pair in pairs:
                    a,b = pair.split("/")
                    self.assertTrue(a in labels and b in labels and a!=b)
                root = FOLDERS[name]
                cases = read(root/"cases.csv")
                plans = read(root/"plans.csv")
                self.assertEqual(len(cases),n)
                for item,r in zip(inventory(suite=name,offline=True),cases,strict=True):
                    c,m = item["case"],item["m"]
                    self.assertEqual((item["code"],item["family"],c),(code,name,r["case"]))
                    self.assertEqual(item["size"],checked_size(m,128,name,int(r["aux_B"])))
                    self.assertEqual(tuple(x["method"] for x in item["methods"]),labels)
                    self.assertEqual(bands(name,c,m),r["band"])
                jobs = jobs_for(offline=True,family=name)
                rows = read(root/"arm/counts.csv")
                data = {(p["case"],p["phase"],p["method"]):p for p in rows}
                self.assertEqual(len(data),len(rows))
                self.assertEqual(verify(jobs,data,family=name),n*w)
                for k in ("insns","allocated_B","work_write_B","dst_read_B"):
                    p = data[next(iter(jobs)),"full","five2"]
                    old = p[k]
                    p[k] = str(int(old)+1)
                    with self.assertRaises(ValueError):
                        verify(jobs,data,family=name)
                    p[k] = old
                selection = list(choices(name,cases,plans))
                self.assertEqual(len(selection),n*2*4*3)
                for p,legal in selection:
                    if p["scope"] in ("new","all"):
                        self.assertIn(p["method"],legal)
                    if p["method"]:
                        self.assertLessEqual(int(p["work_B"]),p["cap_B"])
                        m = int(jobs[p["case"]][1]["m"])
                        if p["left_per_row"]:
                            self.assertLessEqual(int(p["left_B"]),m*p["left_per_row"])

    def test_bands(self):
        for c,m in (("book-sign-509",509),("bipolar-eight-3",3),("bipolar-eight-01",1),
                    ("bipolar-sign-1",1),("bipolar-eight-8",31),("bipolar-changes-1-extra",1)):
            with self.assertRaises(ValueError):
                bands("bipolar",c,m)


if __name__=="__main__":
    unittest.main()
