"""Check greedy feedback against Go without retaining any generated text."""
import argparse
import csv
from datetime import datetime, timezone
import json
from pathlib import Path
import subprocess
import sys

from audit import need
from reference import ROOT, MODELS, META, read
from wm_trial import recipe


def trial(client, status, manifest, prompt, profiles):
    with manifest.open() as f:
        gold = {r["recipe"]:r for r in csv.DictReader(f)}
    out = csv.writer(sys.stdout,lineterminator="\n")
    out.writerow("utc profile known generated steps weight_bytes device_us request_sha256 logits_sha256".split())
    for profile in profiles:
        ref = gold[recipe(profile)]
        checkpoint, digest = MODELS[ref["split"]]
        path = ROOT.parent / "pi-llm" / "build/more-prose" / checkpoint
        read(path.with_suffix(".json"),META)
        read(path.with_suffix(".safetensors"),digest)
        cmd = [client,"-checkpoint",path,"-profile",profile,"-generate",ref["generated"],"-prompt",prompt]
        plan = json.loads(subprocess.run(cmd+["wm-plan"],capture_output=True,check=True).stdout)
        need(plan["input_tokens"]==int(ref["known"]) and plan["steps"]==int(ref["steps"])
             and plan["weight_bytes"]==int(ref["bytes"]), "plan differs from CPU reference")
        board = subprocess.run([client, "status"],capture_output=True,text=True,check=True)
        need(board.stderr.strip()==status, "unexpected application or generation")
        run = subprocess.run(cmd+["wm"],capture_output=True,check=True)
        print(run.stderr.decode(),file=sys.stderr,end="",flush=True)
        result = json.loads(run.stdout)
        need(all(result[k]==v for k,v in plan.items()) and result["device_us"]>0
             and result["logits_sha256"]==ref["logits_sha256"]
             and ("generated" in result or "generated_bytes" in result), "greedy mismatch")
        out.writerow([datetime.now(timezone.utc).isoformat(),profile,ref["known"],ref["generated"],
                      ref["steps"],ref["bytes"],result["device_us"],plan["request_sha256"],ref["logits_sha256"]])
        sys.stdout.flush()


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("client",type=Path)
    parser.add_argument("status")
    parser.add_argument("manifest",type=Path)
    parser.add_argument("prompt")
    parser.add_argument("profiles",nargs="+")
    args=parser.parse_args()
    trial(args.client,args.status,args.manifest,args.prompt,args.profiles)
