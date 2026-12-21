"""Check the budget trial against local plans and independent integer digests."""
from copy import deepcopy
import json
import unittest

from grid_trial import PLAN, TRIALS, verify
from check_rhs import check_log
from pathlib import Path


class TestGridAudit(unittest.TestCase):
    def setUp(self):
        self.plan=json.loads(PLAN.read_text())
        ref={}
        check_log(Path("results/m2-rhs-1.log").read_text(),1,ref)
        self.rows=[]
        for plan,(name,method,encoded) in zip(self.plan,TRIALS,strict=True):
            pieces=[]
            for i,j,h,w,size in plan["layout"]:
                pieces.append(dict(m=h,k=512,n=w,first_row=i,first_column=j,
                    input_bytes=4*512*(h+w),encoded_bytes=size,output_bytes=4*h*w,
                    returned_bytes=2*h*w,format=method,mode=43 if name=="raw" else 54,
                    stream=True,fits=True,verified_elements=h*w,version=27,max_normalized_error=0,
                    different_from_rounded_fp64=0,device_us=1000,transfer_compute_ns=3000000))
            row=dict(plan,tiles=pieces,output_sha256=ref[512,0],verified_elements=512**2,
                     returned_bytes=2*512**2,device_us=1000*len(pieces),
                     transfer_compute_ns=3000000*len(pieces),prepare_ns=30)
            if encoded:
                row["layout_ns"]=40
            self.rows.append(row)

    def test_comparison(self):
        out=verify(self.rows,self.plan)
        self.assertEqual([s["requests"] for s in out],[8,8,2])
        self.assertEqual([s["input"] for s in out],[6291456,863744,236016])

    def test_changed_layout_or_result(self):
        for key,value in (("first_row",1),("first_column",423),("mode",53),
                          ("verified_elements",0),("encoded_bytes",2),("version",25)):
            bad=deepcopy(self.rows)
            bad[-1]["tiles"][-1][key]=value
            with self.subTest(key=key), self.assertRaises(ValueError):
                verify(bad,self.plan)
        self.rows[0]["output_sha256"]="a"*64
        with self.assertRaises(ValueError):
            verify(self.rows,self.plan)
