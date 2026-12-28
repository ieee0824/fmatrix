"""Audit setup, prefix/trailing encodings and the registered four-shape series."""
from collections import Counter
import unittest

from analyze import FOCUS, SETUP_FAMILIES
from build_probe import INTEGRATED, checked_size, event0, frame_layout, inventory
from effects import bands
from reuse import TILES_TOTALS
from row_tiles_arm import NAMES, ROOT, jobs_for, prior, read, verify, stream
from schedule import header


class TilesBoard(unittest.TestCase):
    def test_registered_cases(self):
        rows = inventory(offline=True,suite="tiles")
        self.assertEqual(frame_layout("tiles"),frame_layout("arbor"))
        self.assertEqual(event0("tiles"),"dep")
        self.assertEqual(header("tiles"),header("duo"))
        self.assertIn("tiles",SETUP_FAMILIES)
        self.assertNotIn("tiles",INTEGRATED)
        fixed = FOCUS["tiles"].split()
        self.assertEqual(len(set(fixed)),18)
        self.assertEqual(len(set(TILES_TOTALS)),16)
        self.assertTrue(set(TILES_TOTALS)<=set(fixed))
        for pair in fixed:
            self.assertTrue(set(pair.split("/"))<=set(NAMES))
        self.assertEqual(Counter(bands("tiles",r["case"],r["m"]) for r in rows),prior.host.BANDS)
        for r in rows:
            self.assertEqual(r["code"],44)
            self.assertEqual(tuple(m["method"] for m in r["methods"]),NAMES)
            m = r["m"]
            self.assertEqual(r["size"],checked_size(m,128,"arbor"))
        for m,k in ((271,128),(272,127)):
            with self.assertRaises(ValueError):
                checked_size(m,k,"tiles")

    def test_packing(self):
        rows = [bytes([3,7,5]),bytes(),bytes([123,252])]
        self.assertEqual(stream(b"",rows,"choose"),bytes([3,3,7,5,0,2,123,252]))
        self.assertEqual(stream(b"",rows,"paired"),bytes([3,5,0,2,123,252,3,7]))
        self.assertEqual(stream(b"",rows,"offsets"),
                         bytes([0,3,0,2,224,7,216,3,40,0,56,0,24,0]))

    def test_counters(self):
        jobs = jobs_for(offline=True)
        counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
        verify(jobs,counts)
        c = next(iter(jobs))
        for method,field in (("paired","insns"),("ahead","insns"),("fixed","work_read_B"),
                             ("offsets","work_write_B"),("exact","dst_write_B"),("sample","allocated_B")):
            r = counts[c,"full",method]
            v = r[field]
            r[field] = int(v)+1
            with self.assertRaises(ValueError):
                verify(jobs,counts)
            r[field] = v


if __name__=="__main__":
    unittest.main()
