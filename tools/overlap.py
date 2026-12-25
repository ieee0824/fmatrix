"""Validate and measure interleaved scalar and SIMD arithmetic on AArch64."""
import argparse
import csv
from dataclasses import dataclass
from datetime import datetime
import hashlib
import io
from math import sqrt
from pathlib import Path
from statistics import median
import subprocess
import sys

import chain_native as cn
from chain_native_report import admissible
from chain_opcodes import branch_target
from armprobe.report import require
import single

DEFAULT = cn.ROOT/"results"/"chain-overlap"
BUILD = cn.ROOT/"build"/"chain-overlap"
PROGRAM = cn.ROOT/"build"/"overlapbench"
PAIRS,WINDOWS = 24,4
COUNTS = (4096,128)
KINDS = ("mac","add","vec")
CONTROL = ("dotOnly","macOnly","addOnly","vecOnly")
LABELS = ("separate","reverse","half","mix")
HEADER = ("window start pair pass position method reps wall_ns cpu_ns probe_reps pre_ns post_ns "
          "thread_ns case order_seed loops ops_per_side").split()


def methods(kind):
    return (kind+"ThenDot","dotThen"+kind.title(),kind+"Half",kind+"Mix")


NAMES = CONTROL+tuple(t for k in KINDS for t in methods(k))


def eight(kind):
    """Expected opcodes, including both inputs and each individual accumulator."""
    if kind in ("dot","vec"):
        return [0x4f90e300+i+(8 if kind=="vec" else 0) for i in range(8)]
    if kind=="mac":
        return [0x1b000000+(13<<16)+(i<<10)+(14<<5)+i for i in range(4,12)]
    require(kind=="add","unexpected arithmetic")
    return [0x0b000000+(13<<16)+(2<<10)+(i<<5)+i for i in range(4,12)]


def expected():
    b = eight("dot")
    yield "dotOnly",[b*16]
    for kind in KINDS:
        yield kind+"Only",[eight(kind)*16]
    for kind in KINDS:
        a = eight(kind)
        seq,rev,half,mix = methods(kind)
        yield seq,[a*16,b*16]
        yield rev,[b*16,a*16]
        yield half,[a*8+b*8]*2
        yield mix,[[v for pair in zip(a,b) for v in pair]*8]*2


def extract(body):
    index = {int(r[1],16):i for i,r in enumerate(body)}
    ends = [i for i,r in enumerate(body) if r[3]=="BNE"]
    require(ends and int(body[0][1],16)%64==0,"missing loop or misaligned entry")
    groups = []
    for j,i in enumerate(ends):
        start = branch_target(body[i])
        require(start in index and start%64==0 and i-index[start]>1,"alignment or body length")
        ops = [int(r[2],16) for r in body[index[start]:i+1]]
        reg = 2+j
        require(ops[-2]==0xf1000400+33*reg and ops[-1]&15==1,"loop control")
        groups.append(ops[:-2])
    return groups


def schedule():
    return [dict(window=w,loops=n,order_seed=3094200+w*8+i)
            for w in range(WINDOWS) for i,n in enumerate(COUNTS[::1 if w%2==0 else -1])]


@dataclass(frozen=True)
class Study:
    # Immutable descriptions keep the extra controls separate from
    # the original 16 methods, order seeds, and raw CSVs.
    code: tuple
    permutations: tuple
    plan: tuple
    flags: tuple = ()
    count_label: str = "ops_per_side"

    @property
    def names(self):
        return tuple(k for k,_ in self.code)

    @property
    def counts(self):
        return tuple(dict.fromkeys(r["loops"] for r in self.plan))


ORIGINAL = Study(tuple(expected()), tuple(methods(k) for k in KINDS), tuple(schedule()))


def audit(program,study=ORIGINAL):
    records = []
    for name,want in study.code:
        output = subprocess.check_output(["go","tool","objdump","-s","^main[.]"+name+"[.]abi0$",
                                          str(program)],text=True)
        body = [row.split() for row in output.splitlines()[1:] if row.strip()]
        actual = extract(body)
        require(actual==want,f"unexpected opcodes in {name}")
        ops = [v for g in actual for v in g]
        def digest(words):
            return hashlib.sha256(b"".join(x.to_bytes(4,"little") for x in words)).hexdigest()
        records.append(dict(method=name,loops=len(actual),arithmetic=len(ops),
                            sorted_sha256=digest(sorted(ops)),in_order_sha256=digest(ops)))
    for names in study.permutations:
        group = [r for r in records if r["method"] in names]
        require(len(group)==len(names) and len({r["sorted_sha256"] for r in group})==1 and
                len({r["in_order_sha256"] for r in group})==len(names),"permutation audit")
    return records


def run(program,folder,study=ORIGINAL):
    names = study.names
    binary = str(program.resolve())
    records = audit(program,study)
    for n in study.counts:
        text = subprocess.check_output([binary,*study.flags,"-n",str(n),"-check"],text=True)
        require(text.split()==[str(len(names)),str(n)],"incorrect preflight")
    folder.mkdir(parents=True,exist_ok=False)
    (folder/"opcodes.csv").write_text(cn.csv_text(records))
    (folder/"plan.csv").write_text(cn.csv_text(study.plan))
    print("program SHA256",hashlib.sha256(program.read_bytes()).hexdigest(),file=sys.stderr,flush=True)
    with (folder/"raw.csv").open("x",newline="") as stream:
        writer = csv.DictWriter(stream,HEADER[:-1]+[study.count_label],lineterminator="\n")
        writer.writeheader()
        for job in study.plan:
            text = subprocess.check_output([binary,*study.flags,"-n",str(job["loops"]),"-pairs",str(PAIRS),
                                            "-order",str(job["order_seed"])],text=True)
            sample = list(csv.DictReader(io.StringIO(text)))
            require(len(sample)==2*PAIRS*len(names),"sample count")
            writer.writerows(dict(window=job["window"],**r) for r in sample)
            stream.flush()
            print(job,file=sys.stderr,flush=True)


def read(folder,study=ORIGINAL):
    names = study.names
    require((folder/"plan.csv").read_text()==cn.csv_text(study.plan),"changed schedule")
    with (folder/"opcodes.csv").open() as f:
        records = list(csv.DictReader(f))
    require(len(records)==len(names),"missing opcodes")
    for r,(name,want) in zip(records,study.code,strict=True):
        words = [x for loop in want for x in loop]
        require(r["method"]==name and int(r["loops"])==len(want) and
                int(r["arithmetic"])==len(words),"bad loop metadata")
        for k,seq in (("sorted_sha256",sorted(words)),("in_order_sha256",words)):
            require(hashlib.sha256(b"".join(x.to_bytes(4,"little") for x in seq)).hexdigest()==r[k],
                    "changed opcode digest")
    with (folder/"raw.csv").open() as f:
        reader = csv.DictReader(f)
        require(reader.fieldnames==HEADER[:-1]+[study.count_label],"raw header")
        rows = list(reader)
    size = PAIRS*2*len(names)
    require(len(rows)==size*len(study.plan),"row count")
    times,blocks = [],{n:[] for n in study.counts}
    for j,job in enumerate(study.plan):
        n = job["loops"]
        current = rows[size*j:size*(j+1)]
        for i,r in enumerate(current):
            require(all(str(v)==r[k] for k,v in job.items()) and int(r["case"])==n and
                    int(r[study.count_label])==128*n and r["method"] in names,"wrong batch")
            group,position = divmod(i,len(names))
            require(tuple(int(r[k]) for k in ("pair","pass","position"))==(*divmod(group,2),position),
                    "wrong order")
            require(int(r["cpu_ns"])>0 and int(r["thread_ns"])>0 and
                    r["probe_reps"]==current[0]["probe_reps"],"bad clock")
            times.append(datetime.fromisoformat(r["start"]))
        data = single.collect(current)
        require(len(data)==1 and len(next(iter(data.values())))==2*PAIRS,"incomplete window")
        blocks[n].append(next(iter(data.values())))
    require(all(x<y for x,y in zip(times,times[1:])),"time order")
    return blocks


def fmt(t):
    return f"{t:.8f}"


def analyze(blocks,kind,n):
    names = methods(kind)
    all_names = names+(kind+"Only","dotOnly")
    windows = []
    for w,block in enumerate(blocks):
        pairs = []
        for pair in range(PAIRS):
            batch = {name:[block[pair,p][name] for p in range(2)] for name in all_names}
            def value(key,field="wall_ns"):
                x,y = (int(r[field])/int(r["reps"]) for r in batch[key])
                return sqrt(x*y)
            times = [value(name) for name in all_names]
            separate,reverse,half,mix,a,b = times
            main = batch[names[0]]+batch[names[3]]
            ref = main+batch[all_names[-1]]+batch[all_names[-2]]
            stable = admissible(main,5,10)
            strict = admissible(main,2,5)
            ab_ok = admissible(ref,5,10)
            row = dict(loops=n,kind=kind,window=w,pair=pair,stable=int(stable),strict=int(strict),
                       solo_ok=int(ab_ok),speed=separate/mix,reverse_speed=reverse/mix,
                       half_speed=half/mix,thread_speed=value(names[0],"thread_ns")/value(names[3],"thread_ns"),
                       solo_sum_speed=(a+b)/mix,seq_over_sum=separate/(a+b),
                       residual=(mix-max(a,b))/min(a,b))
            for name,t in zip(LABELS+("a","b"),times,strict=True):
                row[name+"_ns"]=t
            pairs.append(row)
        windows.append(pairs)
    rows = [r for window in windows for r in window]
    passing = [r for r in rows if r["stable"]]
    strict = [r for r in rows if r["strict"]]
    solos = [r for r in rows if r["solo_ok"]]
    def center(sample,k):
        return fmt(median(v[k] for v in sample)) if sample else "NA"
    summary = dict(loops=n,kind=kind,total=len(rows),passed=len(passing),strict_n=len(strict),
                   solo_n=len(solos),supported=int(len(passing)>=12 and
                       len({v["window"] for v in passing})==WINDOWS),
                   stable=center(passing,"speed"),strict=center(strict,"speed"),
                   stable_residual=center(solos,"residual"))
    for i,window in enumerate(windows):
        summary[f"window_{i}"] = center(window,"speed")
    for k,v in rows[0].items():
        if isinstance(v,float):
            summary[k]=center(rows,k)
    return summary,[{k:fmt(v) if isinstance(v,float) else v for k,v in r.items()} for r in rows]


def render(folder):
    blocks = read(folder)
    pairs,summary = [],[]
    for n,g in blocks.items():
        for kind in KINDS:
            s,p = analyze(g,kind,n)
            summary.append(s)
            pairs.extend(p)
    return {"summary.csv":cn.csv_text(summary),"paired.csv":cn.csv_text(pairs)}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path)
    ap.add_argument("--program",type=Path,default=PROGRAM)
    ap.add_argument("--audit",action="store_true")
    ap.add_argument("--run",action="store_true")
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    folder = args.dir or (BUILD if args.run else DEFAULT)
    if args.audit:
        print(cn.csv_text(audit(args.program)),end="")
        return
    if args.run:
        run(args.program,folder)
    for name,text in render(folder).items():
        if args.check:
            require((folder/name).read_text()==text,"stale "+name)
        else:
            (folder/name).write_text(text)


if __name__=="__main__":
    main()
