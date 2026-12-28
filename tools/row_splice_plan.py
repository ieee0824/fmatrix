"""Produce exact ternary cross-block route hints and check unchanged controls."""
from argparse import ArgumentParser
from dataclasses import replace

from row_trit_plan import ROOT as TRIT, build, cases, digest, read, require
from trit_routes import PROBES, decode, probes, routes

ROOT = TRIT.parent/"splice"
BASE = ("dense","csr","straight","unique","step2","step4","path2","path4")
NAMES = BASE+PROBES


def inputs():
    for c in cases():
        yield replace(c,name="splice-"+c.name[5:])


def material(c,names=NAMES):
    streams = routes(c) if set(names).intersection(BASE[2:]) else {}
    if set(names).intersection(PROBES):
        streams.update(probes(c))
    nnz = sum(v!=0 for row in c.rows for v in row)
    zero = sum(not any(row) for row in c.rows)
    for n in names:
        plan = data = b""
        g,t,d,neg = c.m,nnz,0,0
        if n in ("dense","csr"):
            size,w = (128*c.m,1024) if n=="dense" else (4*(nnz+c.m),0)
        else:
            data = streams[n]
            seq = decode(c,n,data)
            plan = data[2:2+2*c.m]
            g = len(seq)
            t = sum(x for x,_,_ in seq)
            d = sum(s!=0 for _,s,_ in seq)
            neg = sum(s<0 for _,s,_ in seq)
            size,w = len(data),4096 if n.endswith("4") else 2048
        yield dict(case=c.name,method=n,groups=g,terms=t,refs=d,reverse=neg,
                   zero=zero,left_B=size,work_B=w,plan_B=len(plan),plan_sha=digest(plan),
                   left_sha=digest(data) if data else ""),plan


def verify_roster():
    old = {(r["case"],r["method"]):r for r in read(TRIT/"plans.csv")}
    n = 0
    for p in read(ROOT/"plans.csv"):
        if p["method"] in BASE:
            c = "trit-"+p["case"][7:]
            require(dict(p,case=c)==old[c,p["method"]],"base stream differs")
            n += 1
    require(n==26*len(BASE),"control count")
    for r,s in zip(read(TRIT/"cases.csv"),read(ROOT/"cases.csv"),strict=True):
        require(r["case"][5:]==s["case"][7:] and all(s[k]==v for k,v in r.items()
                if k not in ("case","aux_B","frame_B","frame")),"control panel differs")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    args = cli.parse_args()
    roster = [dict(r,case="splice-"+r["case"][5:]) for r in read(TRIT/"pilot.csv")]
    build(inputs(),roster,ROOT,args.check,args.frames,material)
    verify_roster()
