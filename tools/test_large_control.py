"""Audit the 40 MiB full-size control using small invented records."""
from copy import deepcopy
from datetime import datetime,timedelta,timezone
import unittest

from large_control import BUDGET,N,audit_band,skeleton


class ControlTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.plan=skeleton()
        cls.plan.update(a_bands=["a"*64]*7,c_bands=["b"*64]*7)

    def sample(self,i):
        h=self.plan["rows"][i]
        a=4*h*N
        shapes=self.plan["columns"]
        parts=[]
        t=datetime(2026,1,1,tzinfo=timezone.utc)
        trace=["SD=1 slot=0 generation=5 app=55840 CRC=a1c89f11 sd_error=00000000 USB=1"]
        first=0
        for w in shapes:
            size=4*w*N+a
            if first:
                trace.append(f"reusing {a} encoded left bytes")
            trace.append("checked rows 100%")
            parts.append(dict(m=h,k=N,n=w,first_column=first,encoded_bytes=size,input_bytes=size,
                reused_bytes=a if first else 0,output_bytes=4*h*w,stream=True,fits=True,mode=50,
                format="panel4",verified_elements=h*w,version=29,utc=t.isoformat(),verifier="go-fp64",
                different_from_rounded_fp64=0,max_normalized_error=0,device_us=750000,prepare_ns=1,
                upload_ns=10**9,command_ns=10**9,download_ns=10**9,transfer_compute_ns=3*10**9,
                returned_bytes=3*h*w,packed_chunks=1,checksum="12345678"))
            first+=w
            t+=timedelta(seconds=4)
        r=dict(m=h,k=N,n=N,budget_bytes=BUDGET,tiles=parts,band=i,first_global_row=sum(self.plan["rows"][:i]),
            a_band_sha256="a"*64,disk_sha256="b"*64,output_sha256="b"*64,
            input_bytes=a+4*N*N,output_bytes=a,encoded_bytes=len(parts)*a+4*N*N,
            sent_payload_bytes=a+4*N*N,reused_bytes=(len(parts)-1)*a,
            dense_requests_bytes=len(parts)*(a+24)+4*N*N,max_request_bytes=a+4*N*92+24,
            max_product_bytes=4*h*92,max_request_plus_product_bytes=a+4*N*92+24+4*h*92,
            verified_elements=N*h,prepare_ns=3000,process_ns=360*10**9,
            load_samples=[[5*i*10**9,3.] for i in range(73)])
        for field in ("device_us","transfer_compute_ns","returned_bytes"):
            r[field]=sum(t[field] for t in parts)
        return r,"\n".join(trace)

    def test_bands(self):
        rows=[]
        for i in range(7):
            r,log=self.sample(i)
            _,_,row=audit_band(r,log,self.plan,i,None)
            rows.append(row)
        self.assertEqual(sum(r["verified"] for r in rows),67108864)
        self.assertEqual(sum(r["sent_bytes"] for r in rows),1<<31)
        self.assertEqual(sum(r["requests"] for r in rows),630)
        self.assertEqual(max(r["peak_bytes"] for r in rows),41850072)

    def test_reject(self):
        r,log=self.sample(6)
        for field,value in (("first_column",1),("version",28),("reused_bytes",0),
                ("verified_elements",0),("output_bytes",0),("max_normalized_error",1e-6)):
            bad=deepcopy(r)
            bad["tiles"][-1][field]=value
            with self.subTest(field=field),self.assertRaises(ValueError):
                audit_band(bad,log,self.plan,6,None)
        with self.assertRaises(ValueError):
            audit_band(dict(r,disk_sha256="a"*64),log,self.plan,6,None)


if __name__=="__main__":
    unittest.main()
