"""File-backed left operand, independently evaluated. Private QEMU UART only."""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import struct
import subprocess
from tempfile import TemporaryDirectory

from virtual import board,makecard


def verify(client,generator):
    with TemporaryDirectory() as tmp:
        root=Path(tmp)
        image=root/"card.img"
        makecard(image)
        with board(image,client=client) as run:
            for path,m,k,n in (("diagonal",131,129,69),("wide",97,128,33)):
                src=root/path
                dims=["-m",str(m),"-k",str(k),"-n",str(n)]
                subprocess.run([generator,*dims,"-kind","diagonal","-seed","2011","-dir",src],
                               check=True,capture_output=True)
                a,b=src/"a.f32",src/"b.f32"
                if path=="wide":
                    a.write_bytes(struct.pack(f"<{m*k}f",*((1+2*(i%9))*(1+2*(j%5))
                        for i in range(m) for j in range(k))))
                x=list(map(int,struct.unpack(f"<{m*k}f",a.read_bytes())))
                y=list(map(int,struct.unpack(f"<{k*n}f",b.read_bytes())))
                expected=struct.pack(f"<{m*n}f",*(sum(x[i*k+p]*y[p*n+j] for p in range(k))
                    for i in range(m) for j in range(n)))
                common=[*dims,"-a",a,"-b",b,"-format","consensus","-json"]
                for split in (False,True):
                    cmd=common+([] if not split else ["-tile-rows","68","-tile-cols","24",
                        "-tile-mib","1","-tile-packed","-tile-reuse","-pack-output"])
                    dest=root/f"out-{path}-{split}.f32"
                    plans=[]
                    for version in (28,29):
                        data=json.loads(subprocess.check_output([client,*cmd,"-plan-version",str(version),"plan"]))
                        parts=data["tiles"] if split else [data]
                        want=54 if path=="wide" or version<29 else 56
                        if not all(t["mode"]==want and t["fits"] for t in parts):
                            raise ValueError("unexpected reference width")
                        plans.append(data)
                    actual=json.loads(run(*cmd,"-out",dest,"-verify","mul").stdout)
                    plan=plans[-1]
                    if (actual["verified_elements"]!=m*n or dest.read_bytes()!=expected or
                        actual["encoded_bytes"]!=plan["encoded_bytes"] or
                        actual["input_bytes"]!=4*(m*k+k*n)):
                        raise ValueError("file or accounting differs from independent reference")
                    parts=actual["tiles"] if split else [actual]
                    if split:
                        if (actual["output_sha256"]!=sha256(expected).hexdigest() or
                            not actual["reused_bytes"] or actual["reused_bytes"]!=plan["reused_bytes"] or
                            len(parts)!=2*((n+23)//24) or
                            any(bool(t.get("reused_bytes",0))!=(t["first_column"]>0) for t in parts)):
                            raise ValueError("split or retained prefix")
                    if not all(t["version"]==29 and t["mode"]==want and
                               t["different_from_rounded_fp64"]==0 and t["max_normalized_error"]==0 and
                               t["verified_elements"]==t["m"]*t["n"] for t in parts):
                        raise ValueError("verification or dispatch failed")
                    print(f"PASS {path} shape={m}x{k}x{n} mode={want} tiles={len(parts)}"
                          f" reused={actual.get('reused_bytes',0)} exact={m*n}",flush=True)
        print("PASS v28 plan fallback, automatic 8/16-bit v29 paths, independent integer reference")


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--client",default="build/fmctl")
    p.add_argument("--generator",default="build/fmfiles")
    args=p.parse_args()
    verify(args.client,args.generator)
