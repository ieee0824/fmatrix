"""Use recorded v27 shapes and fabricated timed events. No hardware."""
import json
from pathlib import Path
import unittest

from large_load import bounds,load_ranges,repeats,schedule,tiles


class WindowTest(unittest.TestCase):
    def test_envelope(self):
        rec=json.loads(Path("results/pi-v27-tiles.json").read_text())
        samples=[[i,2.] for i in range(0,rec["process_ns"],5_000_000_000)]
        samples.append([rec["process_ns"],3.])
        samples[1][1]=18.
        rec.update(round=0,order=0,name="full",load_samples=samples)
        log="\n".join(f"rows 1..8192 of 8192, columns {i*1024+1}..{i*1024+1024} of 8192"
                      for i in range(8))+"\nretry after serial timeout, op 28 index 501"
        rows=list(tiles(rec,log))
        self.assertEqual(len(rows),8)
        self.assertEqual(rows[0]["load_max"],18.)
        self.assertEqual(rows[-1]["retry_phases"],"download")
        self.assertEqual(sum(t["retries"] for t in rows),1)
        with self.assertRaises(ValueError):
            repeats(log.replace("op 28","op 99"))
        with self.assertRaises(ValueError):
            bounds(dict(rec,process_ns=1000))

    def test_pairs(self):
        demo=[]
        for i,pos,name in schedule():
            times={k+"_s":1.+(name=="full") for k in (
                "first_upload","other_upload","upload","device","download","total","process")}
            demo.append(dict(round=i,order=pos,name=name,retries=int(i==1 and pos==0),load_min=2,
                load_max=12 if i==0 else 2.5,max_sample_gap_s=5.1,**times))
        data=[r for r in load_ranges(demo) if r["metric"]=="total_s"]
        self.assertEqual([r["pairs"] for r in data],[6,5,4,1,4])
        self.assertTrue(all(r["paired"]==2 for r in data))
        with self.assertRaises(ValueError):
            list(load_ranges(demo[1:]))


if __name__=="__main__":
    unittest.main()
