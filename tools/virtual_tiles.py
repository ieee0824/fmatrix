"""Compare a full product and tiled output over a virtual UART. No physical I/O."""
import argparse
import hashlib
import json
from pathlib import Path
import re
from struct import pack, unpack
import subprocess
from tempfile import TemporaryDirectory

from virtual import board, makecard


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
            versions = re.findall(r"app=(\d+) ", run("check").stdout)
            assert len(versions) == 4 and len(set(versions)) == 1
            version = int(versions[0])
            assert version >= 27
            for method,height,width,packed in [
                    ("packed",0,0,False),("patch16-combined",0,8,True),
                    ("patch16",0,17,False),("row16-combined",0,19,True),
                    ("memory",0,24,False),("auto",0,36,True),
                    ("vector4-w32h128",37,0,False),("panel4-24",47,13,True),
                    ("patch16-combined",68,19,True),("auto",65,18,False)]:
                dest = root/f"{method}-{height}-{width}.f32"
                record = json.loads(run(*shape, "-format",method,"-a",x,"-b",y,
                                        "-tile-rows",str(height),
                                        "-tile-cols",str(width),"-out",dest,"-json","-verify",
                                        *(["-pack-output"] if packed else []),"mul").stdout)
                assert dest.read_bytes() == ref
                assert record["verified_elements"] == m*n
                if width or height:
                    h,w = height or m,width or n
                    assert record["output_sha256"] == hashlib.sha256(ref).hexdigest()
                    assert record["max_product_bytes"] == 4*h*w
                    parts = record["tiles"]
                    assert [(r.get("first_row",0),r["first_column"],r["m"],r["n"]) for r in parts] == [
                        (i,j,min(h,m-i),min(w,n-j)) for i in range(0,m,h) for j in range(0,n,w)]
                    assert record["max_request_plus_product_bytes"] == max(
                        r["encoded_bytes"]+24+r["output_bytes"] for r in parts)
                    for r in parts:
                        assert r["verified_elements"] == r["m"]*r["n"] and r["version"] == version
                        assert r["max_normalized_error"] == 0 and r["different_from_rounded_fp64"] == 0
                        assert r["stream"] == packed and r["verifier"] == "go-fp64"
                    for key in ("encoded_bytes", "returned_bytes", "device_us", "transfer_compute_ns"):
                        assert record[key] == sum(r[key] for r in parts)
                print(f"PASS {method} {m}x{k}x{n} height={height} width={width} return_packed={packed} exact={m*n}",flush=True)
            for method in ("combined","row16-combined","patch16-combined"):
                dest=root/f"{method}-budget.f32"
                cmd=[*shape,"-format",method,"-a",x,"-b",y,"-tile-mib","1","-tile-packed",
                     "-tile-cols","25","-tile-rows","68","-json","-pack-output"]
                result=json.loads(run(*cmd,"-verify","-out",dest,"mul").stdout)
                assert dest.read_bytes()==ref
                assert result["budget_bytes"]==1<<20 and result["layout_ns"]>0
                assert result["verified_elements"]==m*n
                assert [t["n"] for t in result["tiles"]]==[24,13,24,13]
                assert sum(t["input_bytes"]+24 for t in result["tiles"])==result["dense_requests_bytes"]
                print(f"PASS {method} budget 1 MiB, widths 24+13 rows 68+63 exact={m*n}",flush=True)
        print("PASS virtual SD and UART, all assembled products matched independent integer sums")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client",default="build/fmctl")
    parser.add_argument("--generator",default="build/fmfiles")
    opts=parser.parse_args()
    verify(opts.client,opts.generator)
