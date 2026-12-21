"""Check the design and audit with fabricated timings. No physical device."""
from collections import Counter
from copy import deepcopy
from datetime import datetime,timedelta,timezone
import json
import unittest

from equal_reuse import ADJUST,MODE,ORDERS,PLAN,analyze,schedule


class FairControlTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.plan=json.loads(PLAN.read_text())
        layouts={(t["case"],t["name"]):t for t in cls.plan["layouts"]}
        cls.samples=[]
        dt=datetime(2026,1,1,tzinfo=timezone.utc)
        for case,i,pos,name in schedule():
            t=layouts[case,name]
            method=t["method"]
            sha=cls.plan["reference"][case]
            parts=[]
            left=242966 if case=="normal" else 0
            for row,col,h,w,encoded,saved in t["tiles"]:
                n=h*w
                delta=min(left,n)
                left-=delta
                parts.append(dict(utc=dt.isoformat(),first_row=row,first_column=col,
                    m=h,k=512,n=w,mode=MODE[method],format=method,stream=True,fits=True,
                    output_bytes=4*n,input_bytes=2048*(h+w),encoded_bytes=encoded,reused_bytes=saved,
                    version=29,verified_elements=n,verifier="go-fp64",checksum="abc12345",
                    max_normalized_error=0,different_from_rounded_fp64=delta,
                    returned_bytes=4*n if case=="normal" else 2*n+n//128,
                    prepare_ns=300,upload_ns=1000,command_ns=15000,download_ns=6000,
                    transfer_compute_ns=25000,device_us=11))
                dt+=timedelta(milliseconds=8)
            rec=dict(case=case,round=i,order=pos,name=name,m=512,k=512,n=512,
                 input_bytes=2<<20,output_bytes=1<<20,budget_bytes=1<<20,
                 encoded_bytes=t["encoded"],reused_bytes=t["reused"],sent_payload_bytes=t["sent"],
                 max_request_bytes=max(24+p["encoded_bytes"] for p in parts),
                 max_product_bytes=max(p["output_bytes"] for p in parts),
                 dense_requests_bytes=sum(24+p["input_bytes"] for p in parts),
                 max_request_plus_product_bytes=t["peak"],tiles=parts,
                 disk_sha256=sha,output_sha256=sha,prepare_ns=10000,process_ns=3000000,
                 load1_before=2,load1_after=2.5,load_samples=[[0,2],[3000000,2.5]],retries=0,
                 trace=["SD=1 slot=0 generation=5 app=55840 CRC=a1c89f11 sd_error=00000000 USB=1"])
            for field in ("verified_elements","returned_bytes","device_us","transfer_compute_ns"):
                rec[field]=sum(p[field] for p in parts)
            if name in ADJUST:
                rec["layout_ns"]=500
            cls.samples.append(rec)

    def test_design(self):
        self.assertEqual(len(self.samples),144)
        for a,b in zip(ORDERS[::2],ORDERS[1::2]):
            self.assertEqual(a,b[::-1])
        for pos in range(6):
            self.assertEqual(Counter(r[pos] for r in ORDERS),{j:2 for j in range(6)})
        self.assertEqual(Counter((x,y) for order in ORDERS for x,y in zip(order,order[1:])),
                         {(i,j):2 for i in range(6) for j in range(6) if i!=j})
        stats=list(analyze(self.samples,self.plan))
        self.assertEqual(len(stats),20)
        self.assertTrue(all(r["similar_pairs"]==r["clean_pairs"]==12 for r in stats))
        self.assertTrue(all(r["paired"]==1 for r in stats if r["name"]=="fixed"))

    def test_sensitivity(self):
        change=deepcopy(self.samples[0])
        change["load_samples"].insert(1,[1000000,20.])
        pairs=list(analyze([change,*self.samples[1:]],self.plan))
        target,=[r for r in pairs if r["case"]=="diagonal" and r["name"]=="repeat"]
        self.assertEqual((target["similar_pairs"],target["clean_pairs"]),(11,12))

    def test_integrity(self):
        for key,value in (("retries",1),("order",1),("disk_sha256","bad"),
                ("sent_payload_bytes",10),("trace",[]),("load_samples",[[0,2]])):
            bad=dict(self.samples[0],**{key:value})
            with self.subTest(key=key),self.assertRaises(ValueError):
                list(analyze([bad,*self.samples[1:]],self.plan))
        with self.assertRaises(ValueError):
            list(analyze(self.samples[:-1],self.plan))


if __name__=="__main__":
    unittest.main()
