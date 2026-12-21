"""Compare a full product and tiled output over a virtual UART. No physical I/O."""
import argparse
import hashlib
import json
from pathlib import Path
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
            for method,width,packed in [("packed",0,False),("patch16-combined",8,True),
                                        ("patch16",17,False),("row16-combined",19,True),
                                        ("memory",24,False),("auto",36,True)]:
                dest = root/f"{method}.f32"
                record = json.loads(run(*shape, "-format",method,"-a",x,"-b",y,
                                        "-tile-cols",str(width),"-out",dest,"-json","-verify",
                                        *(["-pack-output"] if packed else []),"mul").stdout)
                assert dest.read_bytes() == ref
                assert record["verified_elements"] == m*n
                if width:
                    assert record["output_sha256"] == hashlib.sha256(ref).hexdigest()
                    assert record["max_product_bytes"] == 4*m*width
                    parts = record["tiles"]
                    assert [r["first_column"] for r in parts] == list(range(0,n,width))
                    assert [r["n"] for r in parts] == [min(width,n-j) for j in range(0,n,width)]
                    for r in parts:
                        assert r["verified_elements"] == m*r["n"] and r["version"] == 27
                        assert r["max_normalized_error"] == 0 and r["different_from_rounded_fp64"] == 0
                        assert r["stream"] == packed and r["verifier"] == "go-fp64"
                    for key in ("encoded_bytes", "returned_bytes", "device_us", "transfer_compute_ns"):
                        assert record[key] == sum(r[key] for r in parts)
                print(f"PASS {method} {m}x{k}x{n} width={width} return_packed={packed} exact={m*n}",flush=True)
        print("PASS virtual SD and UART, all assembled products matched independent integer sums")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client",default="build/fmctl")
    parser.add_argument("--generator",default="build/fmfiles")
    opts=parser.parse_args()
    verify(opts.client,opts.generator)
