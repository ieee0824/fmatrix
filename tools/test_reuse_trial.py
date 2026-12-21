"""Check the arithmetic, balance and failure cases using synthetic observations."""
from collections import Counter
from copy import deepcopy
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from reuse_trial import METHODS, NAMES, ORDERS, PLAN, analyze, read_records, reference, schedule


class ReuseTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        plan={(r["case"],r["name"]):r for r in json.loads(PLAN.read_text())}
        hashes=reference()
        cls.demo=[]
        t=datetime(2026,1,1,tzinfo=timezone.utc)
        for case,i,pos,name in schedule():
            p=plan[case,name]
            method=p["method"]
            bad=0 if case=="diagonal" else 242966
            parts=[]
            for row,col,m,n,size,saved in p["tiles"]:
                count=m*n
                delta=min(count,bad)
                bad-=delta
                # Use a fixed total with valid positive fragment lengths.
                returned=count*4 if case=="normal" else count*2+2048//len(p["tiles"])
                parts.append(dict(utc=t.isoformat(),first_row=row,first_column=col,m=m,k=512,n=n,
                                  mode={"vector4-w32h128":43,"patch16-combined":54,"vector4-w32h128-24":49}[method],
                                  format=method,stream=True,fits=True,output_bytes=count*4,
                                  input_bytes=2048*(m+n),encoded_bytes=size,reused_bytes=saved,
                                  version=28,verified_elements=count,verifier="go-fp64",checksum="12345678",
                                  max_normalized_error=0,different_from_rounded_fp64=delta,
                                  returned_bytes=returned,prepare_ns=99,upload_ns=3000,command_ns=6000,
                                  download_ns=1000,transfer_compute_ns=11000,device_us=4))
                t+=timedelta(milliseconds=10)
            row=dict(case=case,name=name,round=i,order=pos,m=512,k=512,n=512,input_bytes=2<<20,
                     output_bytes=1<<20,budget_bytes=1<<20,encoded_bytes=p["encoded"],
                     reused_bytes=p["reused"],sent_payload_bytes=p["sent"],tiles=parts,
                     max_request_bytes=max(t["encoded_bytes"]+24 for t in parts),
                     max_product_bytes=max(t["output_bytes"] for t in parts),
                     dense_requests_bytes=sum(t["input_bytes"]+24 for t in parts),
                     max_request_plus_product_bytes=p["peak"],output_sha256=hashes[case],
                     load1_before=2,load1_after=2.5,retries=0,prepare_ns=2000,process_ns=1000000)
            for field in ("returned_bytes","verified_elements","device_us","transfer_compute_ns"):
                row[field]=sum(t[field] for t in parts)
            if name in ("panels","keep"):
                row["layout_ns"]=100
            cls.demo.append(row)

    def test_balanced(self):
        for i in range(0,8,2):
            self.assertEqual(ORDERS[i],ORDERS[i+1][::-1])
        for i in range(4):
            self.assertEqual(Counter(o[i] for o in ORDERS),{j:2 for j in range(4)})
        self.assertEqual(len(set(ORDERS)),8)
        self.assertEqual(len(self.demo),64)
        stats=list(analyze(self.demo))
        self.assertEqual(len(stats),12)
        self.assertEqual({r["similar_pairs"] for r in stats},{8})
        kept=[r for r in stats if r["layout"]=="keep" and r["base"]=="panels"]
        self.assertEqual({r["case"] for r in kept},set(METHODS))
        for r in kept:
            self.assertEqual(r["paired_ratio"],1)
            self.assertEqual(r["device_ratio"],1)
        rows=deepcopy(self.demo)
        rows[0]["load1_before"]=17
        self.assertEqual(list(analyze(rows))[1]["similar_pairs"],7)

    def test_log(self):
        with TemporaryDirectory() as folder:
            path=Path(folder)/"trial.jsonl"
            path.write_text("".join(json.dumps(r)+"\n" for r in self.demo))
            log=path.with_suffix(".log")
            valid="".join(" ".join(map(str,k))+"\nSD=1 slot=0 generation=5 app=53464 CRC=edfbe240 sd_error=00000000 USB=1\n"
                          for k in schedule())
            log.write_text(valid)
            self.assertEqual(list(read_records(path)),self.demo)
            for bad in (valid.replace("USB=1","USB=0",1), valid+"retry after serial timeout\n",
                        valid.replace("diagonal 0 0 raw","diagonal 0 0 keep",1)):
                log.write_text(bad)
                with self.assertRaises(ValueError):
                    list(read_records(path))

    def test_incomplete_or_corrupt(self):
        with self.assertRaises(ValueError):
            list(analyze(self.demo[:-1]))
        for key,value in (("order",4),("output_sha256","x"),("device_us",0),
                          ("sent_payload_bytes",0),("load1_after",-1),("retries",-2)):
            with self.subTest(key=key),self.assertRaises(ValueError):
                list(analyze([dict(self.demo[0],**{key:value}),*self.demo[1:]]))
        for key,value in (("version",27),("device_us",100),("reused_bytes",100),("verifier","unknown"),
                          ("max_normalized_error",1),("checksum","deadbeef"),("first_column",2)):
            bad=deepcopy(self.demo[0])
            bad["tiles"][0][key]=value
            with self.subTest(key=key),self.assertRaises(ValueError):
                list(analyze([bad,*self.demo[1:]]))


if __name__=="__main__":
    unittest.main()
