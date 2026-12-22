"""Check private strict FP32 logits against per-document and aggregate hashes."""
import argparse
from collections import defaultdict
from hashlib import sha256
from pathlib import Path
import csv

from audit import need


def check(directory,manifest,quality):
    digests=defaultdict(sha256)
    count=defaultdict(int)
    with quality.open() as f:
        q={(r["split"],r["method"]):r for r in csv.DictReader(f) if r["scope"]=="all"}
    with manifest.open() as f:
        for r in csv.DictReader(f):
            k=r["split"],r["recipe"]
            n=count[k]
            need(int(r["steps"])==64 and int(r["doc"])==n,"sequence")
            b=(directory/(r["recipe"]+f"-{n:02d}.logits")).read_bytes()
            need(len(b)==64*4352*4 and sha256(b).hexdigest()==r["logits_sha256"],"document")
            digests[k].update(b)
            count[k]+=1
            need(r["bytes"]==q[k]["weight_bytes"] and r["quantized"]==q[k]["quantized"],"size")
    for k,h in digests.items():
        need(64*count[k]==int(q[k]["steps"]) and h.hexdigest()==q[k]["logits_sha256"],"aggregate")
        print(k[0],k[1],count[k],h.hexdigest())
    need(digests,"empty oracle")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    for name in ("directory","manifest","quality"):
        parser.add_argument(name,type=Path)
    args=parser.parse_args()
    check(args.directory,args.manifest,args.quality)
