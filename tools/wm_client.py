"""Go client checks for W2 input replacement and greedy decoding on QEMU."""
from pathlib import Path
import argparse
import csv
import json
from tempfile import TemporaryDirectory
from virtual import board, makecard


def main():
    ap=argparse.ArgumentParser()
    ap.add_argument("--client",default="build/fmctl")
    ap.add_argument("--checkpoint",required=True)
    ap.add_argument("--oracle",required=True)
    ap.add_argument("--corpus",default="tools/pixel/dev.txt")
    args=ap.parse_args()
    with TemporaryDirectory() as d:
        image=Path(d)/"model.img"
        makecard(image)
        with board(image,client=args.client) as run:
            opts=["-checkpoint",args.checkpoint]
            out=run(*opts,"-wm-input",args.corpus,"-wm-steps","4","-wm-docs","2",
                     "-wm-oracle",args.oracle,"-rounds","2",
                     "-only","w8/original,w8,w4","wm-bench",timeout=420)
            records=list(csv.DictReader(out.stdout.splitlines()))
            assert len(records)==18
            for r in records:
                assert int(r["version"])>=33 and r["oracle"]=="true" and int(r["steps"])==4
            assert len({r["logits_sha256"] for r in records})==4
            print("PASS exact logits across two prefixes, two schedules, W8/W4, 12 repeats",flush=True)
            files=[]
            for i,profile in enumerate(["w4/original","w4"]):
                path=Path(d)/f"greedy{i}"
                result=run(*opts,"-prompt","雨","-profile",profile,"-generate","5","-out",path,"wm",timeout=300)
                rec=json.loads(result.stdout)
                assert rec["input_tokens"]==1 and rec["steps"]==5
                files.append((path.read_bytes(),rec["logits_sha256"]))
            assert files[0]==files[1]
            print("PASS greedy 5 positions, untrimmed and optimized logits match")


if __name__=="__main__":
    main()
