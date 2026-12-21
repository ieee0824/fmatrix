"""Exercise the real Go binary over a private QEMU UART or the selected Zero."""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import random
import struct
from tempfile import TemporaryDirectory

from usbcheck import connection

FP=("packed","gemv8","gemv8-pld","gemv16","gemv8-scalar")
W8=("w8-scalar","w8-dual","w8-pair","w8-pld")
W4=("w4-scalar","w4-pair","w4-pld")
GROUP=("w4g32","w8g32")


def check(run,folder,version):
    rng=random.Random(91295)
    for m,k in ((16,32),(48,96),(16,320)):
        a=folder/"a"
        b=folder/"b"
        w=[rng.gauss(0.0,0.13) for _ in range(m*k)]
        w[:k]=[0.0]*k
        a.write_bytes(struct.pack(f"<{m*k}f",*w))
        x=[rng.gauss(0,1) for _ in range(k)]
        b.write_bytes(struct.pack(f"<{k}f",*x))
        for group in (FP,W8,W4,GROUP):
            shas=set()
            for method in group:
                dst=folder/f"{m}-{k}-{method}.f32"
                opts=["-m",str(m),"-k",str(k),"-n","1","-a",a,"-b",b,"-out",dst,"-format",method,"-verify","-json"]
                r=json.loads(run(*opts,"mul").stdout)
                assert r["version"]==version and r["verified_elements"]==m and r["format"]==method
                assert r["verifier"]==("go-integer-and-fp64" if method.startswith("w") else "go-fp64")
                assert dst.stat().st_size==4*m
                digest=sha256(dst.read_bytes()).hexdigest()
                shas.add(digest)
                print(f"verified m={m} k={k} method={method} sha256={digest}",flush=True)
            if group!=GROUP:
                assert len(shas)==1
    print("PASS 42 file products, exact quantized references and matching layouts",flush=True)


if __name__=="__main__":
    ap=argparse.ArgumentParser()
    ap.add_argument("--hardware",action="store_true")
    ap.add_argument("--client",default="build/fmctl")
    ap.add_argument("--version",type=int,default=32)
    args=ap.parse_args()
    with TemporaryDirectory() as d:
        folder=Path(d)
        with connection(args.hardware,folder,args.client) as run:
            check(run,folder,args.version)
