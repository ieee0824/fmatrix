"""Exercise every v35 Go encoder via a private UART with a 128-row tail."""
import csv
from pathlib import Path
from tempfile import TemporaryDirectory
from virtual import board,makecard

packed = ["slab-d%d-w%d"%(d,n) for d,n in
          ((64,24),(64,32),(64,40),(80,16),(80,24),(80,32),(96,16),(96,24),
           (96,32),(128,16),(128,24),(160,16),(48,40),(32,64))]
dynamic = ["%s-d%d-w%d"%(kind,d,n) for kind in ("weight","unpacked")
           for d,n in ((64,32),(80,24),(96,24),(96,32))]
with TemporaryDirectory() as d:
    image=Path(d)/"test.img"
    makecard(image)
    with board(image) as run:
        methods=packed+dynamic
        hashes=set()
        for i in range(0,len(methods),4):
            group=methods[i:i+4]
            r=run("-resident16","-kind","random","-shapes","132x100x40","-bench-reps","1",
                  "-only",",".join(group),"-rounds","2","-verify-log","bench")
            rows=list(csv.DictReader(r.stdout.splitlines()))
            assert len(rows)==3*len(group)
            assert {v["method"] for v in rows}==set(group)
            verified=[v.split("sha256=")[1].split()[0] for v in r.stderr.splitlines() if v.startswith("verified ")]
            assert len(verified)==len(group)
            hashes.update(verified)
            print("verified",",".join(group),flush=True)
        assert len(hashes)==1
        print("PASS 22 encoders and double slots, 132x100x40",hashes.pop())
