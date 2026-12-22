"""Check strips, row tails, short reductions and stack copies in all 16 modes."""
import csv
from pathlib import Path
from tempfile import TemporaryDirectory
from virtual import board,makecard

with TemporaryDirectory() as folder:
    image=Path(folder)/"test.img"
    makecard(image)
    with board(image) as run:
        hashes=set()
        for d in (96,80):
            names=[f"block-d{d}-h{s}" for s in (32,64,96,128,192,256,384,"copy128")]
            result=run("-kind","random","-shapes","132x100x40","-only",",".join(names),
                       "-rounds","2","-bench-reps","1","-verify-log","bench")
            rows=list(csv.DictReader(result.stdout.splitlines()))
            assert len(rows)==24
            assert {r["method"] for r in rows}==set(names)
            assert len({r["crc"] for r in rows})==1
            verified=[v.split("sha256=")[1].split()[0] for v in result.stderr.splitlines() if v.startswith("verified ")]
            assert len(verified)==8
            hashes.update(verified)
            print("verified",d,"levels on 132x100x40, input CRC",rows[0]["crc"],flush=True)
        assert len(hashes)==1
        print("PASS 16 row block modes",hashes.pop())
