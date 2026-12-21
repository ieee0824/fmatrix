"""Test the paired analysis on modified copies of the earlier v27 log."""
from copy import deepcopy
import json
from pathlib import Path
import unittest

from retain_large import (PLAN, REGISTERED, byte_counts, effects, pair_stats, reference,
                          schedule)


class LargeTest(unittest.TestCase):
    def setUp(self):
        self.ref=reference()
        self.expected=json.loads(PLAN.read_text())
        self.reg=json.loads(REGISTERED.read_text())
        self.pilot=json.loads(Path("results/pi-v27-tiles.json").read_text())
        self.status="SD=1 slot=0 generation=5 app=53464 CRC=edfbe240 sd_error=00000000 USB=1\n"

    def data(self,key):
        i,pos,name=key
        r=deepcopy(self.pilot)
        timing=r["process_ns"]
        samples=[[x,3.1] for x in range(0,timing,5000000000)]+[[timing,3.1]]
        r.update(round=i,order=pos,name=name,disk_sha256=r["output_sha256"],load1_before=3.1,
                 load1_after=3.1,load_samples=samples)
        trace=self.status+"checked rows 100%\n"*8
        for j,t in enumerate(r["tiles"]):
            t["version"]=28
            if name=="keep" and j:
                t["reused_bytes"]=2433344
                trace+="reusing 2433344 encoded left bytes\n"
        if name=="keep":
            r.update(reused_bytes=17033408,sent_payload_bytes=47529856)
        return r,trace

    def test_plan(self):
        self.assertEqual(self.reg["reference"],self.ref)
        self.assertEqual(self.reg["plan"],self.expected)
        self.assertEqual(self.reg["order"],[list(key) for key in schedule()])
        for key in schedule():
            r,_=self.data(key)
            self.assertEqual(byte_counts(r,key[2]),self.reg["counts"][key[2]])

    def test_balance(self):
        stats=[]
        for key in schedule():
            r,trace=self.data(key)
            if not stats:
                r["load_samples"][4][1]=12
            row=pair_stats(r,trace,key,self.expected,self.ref)
            row["upload_s"]=(2. if key[2]=="full" else 1.)*(4. if key[1] else 1.)
            stats.append(row)
        rows=list(effects(stats))
        self.assertEqual(rows[0]["balanced"],2)
        self.assertEqual(rows[0]["minimum"],.5)
        self.assertEqual(rows[0]["maximum"],8)
        self.assertEqual(rows[1]["similar_pairs"],6)
        self.assertEqual(rows[1]["tight_pairs"],5)
        with self.assertRaises(ValueError):
            list(effects(stats[:-1]))

    def test_reject(self):
        key=(0,1,"keep")
        r,trace=self.data(key)
        for field,value in (("sent_payload_bytes",0),("disk_sha256","bad"),("order",6),
                            ("load_samples",[]),("reused_bytes",0)):
            with self.subTest(field=field),self.assertRaises(ValueError):
                pair_stats(dict(r,**{field:value}),trace,key,self.expected,self.ref)
        for bad in (trace.replace("2433344","2433340",1),trace.replace("USB=1","USB=0"),
                    trace.replace("checked rows 100%","",1)):
            with self.assertRaises(ValueError):
                pair_stats(r,bad,key,self.expected,self.ref)
        r["tiles"][5]["reused_bytes"]=1
        with self.assertRaises(ValueError):
            pair_stats(r,trace,key,self.expected,self.ref)


if __name__=="__main__":
    unittest.main()
