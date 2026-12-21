"""Compare full uploads with retained A on a private QEMU card and UART."""
import argparse
import hashlib
import json
from pathlib import Path
from struct import pack, unpack
import subprocess
from tempfile import TemporaryDirectory

from virtual import board, makecard

FORMATS = ("combined","row16-combined","patch16","patch16-combined",
           "adaptive24","scalar4-24","vector4-24","vector4-w16-24","vector4-w32-24",
           "vector4-w64-24","vector4-w32h16-24","vector4-w32h128-24")


def verify(client, generator):
    m,k,n = 131,129,37
    with TemporaryDirectory() as name:
        root = Path(name)
        image = root/"card.img"
        makecard(image)
        folder = root/"data"
        shape = ["-m",str(m),"-k",str(k),"-n",str(n)]
        subprocess.run([generator,*shape,"-kind","diagonal","-seed","2011","-dir",folder],
                       check=True, capture_output=True)
        x,y = folder/"a.f32",folder/"b.f32"
        a = list(map(int,unpack(f"<{m*k}f",x.read_bytes())))
        b = list(map(int,unpack(f"<{k*n}f",y.read_bytes())))
        ref = pack(f"<{m*n}f",*(sum(a[i*k+p]*b[p*n+j] for p in range(k))
                                for i in range(m) for j in range(n)))
        with board(image,client=client) as run:
            for i,method in enumerate(FORMATS):
                fit = method != "patch16"
                cmd = [*shape, "-plan-version","28","-format",method, "-a",x,"-b",y,"-json","-tile-rows","68",
                       "-tile-cols","17", *(["-tile-mib","1","-tile-packed"] if fit else []),
                       *(["-pack-output"] if i%2 else [])]
                plan = json.loads(subprocess.check_output([client,*cmd,"-tile-reuse","plan"]))
                full = None
                for keep in (False,True):
                    dest = root/f"{method}-{keep}.f32"
                    res = json.loads(run(*cmd,"-out",dest,"-verify","-stream",
                                          *(["-tile-reuse"] if keep else []),"mul").stdout)
                    assert res["output_sha256"]==hashlib.sha256(ref).hexdigest()
                    assert dest.read_bytes()==ref
                    assert res["verified_elements"]==m*n
                    parts = res["tiles"]
                    assert len(parts)==6
                    assert [t["n"] for t in parts]==([16,16,5] if fit else [17,17,3])*2
                    assert all(t["version"]>=28 and t["stream"] for t in parts)
                    if not keep:
                        assert not res.get("reused_bytes")
                        full = res
                        continue
                    for key in ("encoded_bytes","max_request_plus_product_bytes",
                                "reused_bytes","sent_payload_bytes"):
                        assert res[key]==plan[key], (method,key)
                    for key in ("encoded_bytes","max_request_plus_product_bytes","returned_bytes"):
                        assert res[key]==full[key]
                    saved = [t.get("reused_bytes",0) for t in parts]
                    assert saved==[t.get("reused_bytes",0) for t in plan["tiles"]]
                    assert saved[0]==saved[3]==0 and saved[1]==saved[2]>0 and saved[4]==saved[5]>0
                    assert sum(saved)==res["reused_bytes"]
                    assert sum(saved)+res["sent_payload_bytes"]==res["encoded_bytes"]
                    print(f"PASS {method} panels={len(parts)} saved={sum(saved)} exact={m*n}",flush=True)
        print("PASS independent integer reference, online/offline bytes, full and retained A")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client",default="build/fmctl")
    parser.add_argument("--generator",default="build/fmfiles")
    opts=parser.parse_args()
    verify(opts.client,opts.generator)
