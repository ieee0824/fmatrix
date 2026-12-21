"""Compare whole-panel and dense planning under the same 1 MiB data budget."""
import argparse
import json
from pathlib import Path
import subprocess
import sys

from check_rhs import check_log
from products import CASES, digest, inputs

TRIALS = (("raw","vector4-w32h128",False),("fixed","patch16-combined",False),
          ("encoded","patch16-combined",True))
PLAN = Path("results/plan-grid-512.json")
KEYS = ("m","k","n","input_bytes","output_bytes","encoded_bytes","max_request_bytes",
        "max_product_bytes","max_request_plus_product_bytes","budget_bytes","dense_requests_bytes")


def describe(r,name,method,encoded):
    summary = {k:r[k] for k in KEYS}
    pieces = r["tiles"]
    if ((r["m"],r["k"],r["n"]) != (512,512,512) or r["budget_bytes"] != 1<<20
            or r["input_bytes"] != 2<<20 or r["output_bytes"] != 1<<20
            or r["dense_requests_bytes"] != sum(t["input_bytes"]+24 for t in pieces)
            or r["encoded_bytes"] != sum(t["encoded_bytes"] for t in pieces)
            or r["max_request_bytes"] != max(t["encoded_bytes"]+24 for t in pieces)
            or r["max_product_bytes"] != max(t["output_bytes"] for t in pieces)
            or r["max_request_plus_product_bytes"] != max(t["encoded_bytes"]+24+t["output_bytes"] for t in pieces)
            or r["max_request_plus_product_bytes"] > r["budget_bytes"]
            or ("layout_ns" in r) != encoded):
        raise ValueError("bad grid accounting")
    layout = []
    for t in pieces:
        if (t["format"]!=method or not t["fits"] or not t["stream"] or t["k"]!=512
                or t["mode"] != (43 if method=="vector4-w32h128" else 54)
                or t["output_bytes"] != 4*t["m"]*t["n"] or t["input_bytes"]!=4*512*(t["m"]+t["n"])):
            raise ValueError("unexpected grid encoding")
        layout.append([t.get("first_row",0),t["first_column"],t["m"],t["n"],t["encoded_bytes"]])
    if encoded:
        want = [[0,0,512,424],[0,424,512,88]]
    else:
        want = [[i,j,128,256] for i in range(0,512,128) for j in range(0,512,256)]
    if [part[:4] for part in layout] != want:
        raise ValueError("non-contiguous or changed partition")
    return dict(name=name,format=method,layout=layout,**summary)


def verify(rows, expected):
    ref = {}
    check_log(Path("results/m2-rhs-1.log").read_text(),1,ref)
    out = []
    for raw,opts,want in zip(rows,TRIALS,expected,strict=True):
        if (describe(raw,*opts)!=want or raw["verified_elements"]!=512**2
                or raw["output_sha256"] != ref[512,0]):
            raise ValueError("wrong request or output")
        for t in raw["tiles"]:
            if (t["version"]!=27 or t["max_normalized_error"] or t["different_from_rounded_fp64"]
                    or t["verified_elements"]!=t["m"]*t["n"] or t["device_us"]<=0
                    or not 0<t["returned_bytes"]<=t["output_bytes"]):
                raise ValueError("bad computed tile")
        for k in ("device_us","verified_elements","transfer_compute_ns","returned_bytes"):
            if raw[k]!=sum(t[k] for t in raw["tiles"]):
                raise ValueError(f"bad total {k}")
        out.append(dict(name=opts[0], requests=len(raw["tiles"]), input=raw["encoded_bytes"],
                        peak=raw["max_request_plus_product_bytes"], device_us=raw["device_us"],
                        returned=raw["returned_bytes"],layout_ns=raw.get("layout_ns",0),
                        prepare_ns=raw["prepare_ns"],transfer_ns=raw["transfer_compute_ns"],
                        verified=raw["verified_elements"],sha256=raw["output_sha256"]))
    return out


def prepare(client, generator):
    common=[client,*inputs(CASES["diagonal"],generator),"-tile-mib","1","-pack-output"]
    commands,plans=[],[]
    for name,method,encoded in TRIALS:
        cmd=[*common,"-format",method,*(["-tile-packed"] if encoded else [])]
        commands.append(cmd)
        plans.append(describe(json.loads(subprocess.check_output([*cmd,"plan"])),name,method,encoded))
    return commands, plans


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("plan","run","audit"))
    p.add_argument("--client",default="build/fmctl")
    p.add_argument("--generator",default="build/fmfiles")
    p.add_argument("--record",type=Path,default=Path("results/pi-v27-grid.jsonl"))
    p.add_argument("--out",type=Path,default=Path("build/real-v27-grid"))
    args=p.parse_args()
    if args.op=="audit":
        rows=[json.loads(line) for line in args.record.read_text().splitlines()]
        print(json.dumps(verify(rows,json.loads(PLAN.read_text())),indent=2))
        return
    commands,plans=prepare(args.client,args.generator)
    if args.op=="plan":
        print(json.dumps(plans,indent=2))
        return
    if plans!=json.loads(PLAN.read_text()) or args.out.parent!=Path("build"):
        p.error("check input plan or --out build/NEW")
    args.out.mkdir(mode=0o700)
    rows=[]
    for cmd,(name,method,encoded) in zip(commands,TRIALS):
        path=args.out/(name+".f32")
        print(name,file=sys.stderr,flush=True)
        r=json.loads(subprocess.check_output([*cmd,"-out",path,"-verify","mul"]))
        if digest(path)!=r["output_sha256"]:
            raise ValueError("bad file digest")
        print(json.dumps(r),flush=True)
        rows.append(r)
    verify(rows,plans)
    print("PASS three layouts, each output identical to the independent 512-square reference",file=sys.stderr)


if __name__=="__main__":
    main()
