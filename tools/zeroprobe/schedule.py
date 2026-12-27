"""Deterministic complete forward/reverse blocks. Only the board clock is timed."""
import csv
from datetime import datetime, timezone
import gzip
import io
import json
import random

from build_probe import event0, require, ROOT

BASE = ROOT / "results/zero-ram"
PASSES = 4
PAIRS = 2
INFO = "tag id reps pmu left_B work_B allocated_B words".split()
METRICS = "us cycles access miss flags midr cachetype".split()
HEADER = ("series round position case pair order rank method".split() + INFO +
          [name + "_" + field for name in ("setup","product") for field in METRICS])


def header(family):
    return [name.replace("_access","_"+event0(family)) for name in HEADER]


def schedule(cases, series):
    rng = random.Random(20261227000 + series)
    for rnd in range(1, PASSES+1):
        order = list(cases)
        rng.shuffle(order)
        for pos, case in enumerate(order, 1):
            for pair in range(1,PAIRS+1):
                plan = list(case["methods"])
                rng.shuffle(plan)
                for flip in (0,1):
                    for rank, method in enumerate(plan[::-1] if flip else plan,1):
                        prefix = [series,rnd,pos,case["case"],pair,flip,rank,method["method"]]
                        yield prefix,case,method


def paths(folder,series):
    return [folder/f"run{series}.{suffix}" for suffix in ("csv.gz","json")]


def utc():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def acquire(link, cases, proof, start, folder):
    for series in (start, start+1):
        raw,receipt = paths(folder, series)
        tmp = raw.with_suffix(".partial")
        began = utc()
        count = 0
        with tmp.open("xb") as fd, gzip.GzipFile(fileobj=fd, filename="", mode="wb", mtime=0) as z, \
                io.TextIOWrapper(z, newline="", encoding="ascii") as f:
            writer = csv.writer(f,lineterminator="\n")
            writer.writerow(header(proof["family"]))
            for prefix,case,m in schedule(cases,series):
                if prefix[4:7]==[1,0,1]:
                    link.load(case)
                response = link.measure(case,m,m["reps"])
                writer.writerow([*prefix,*response])
                count += 1
                if count==1:
                    print("board MIDR",hex(response[20]),"cache",hex(response[21]),
                          "product us",response[15],"cycles",response[16],flush=True)
                if prefix[4:7]==[PAIRS,1,len(case["methods"])]:
                    f.flush()
                    print("series",series,"round",prefix[1],prefix[2],"/",len(cases),
                          case["case"],"rows",count,flush=True)
        require(count==PASSES*PAIRS*2*proof["checked"],"missing samples")
        tmp.rename(raw)
        record = dict(proof, series=series, rows=count, began=began, ended=utc())
        with receipt.open("x") as f:
            json.dump(record, f, indent=2)
            f.write("\n")
        print("recorded",receipt.name,count,flush=True)


def prepare_folder(family, start):
    folder = BASE/family
    folder.mkdir(parents=True,exist_ok=True)
    for i in (start,start+1):
        raw,meta = paths(folder,i)
        require(not any(p.exists() for p in (raw,meta,raw.with_suffix(".partial"))),
                f"preserve the earlier run {i}")
    if start == 3:
        require(all(p.is_file() for i in (1,2) for p in paths(folder,i)), "original pair missing")
    return folder
