"""Audit paired timings from the single-thread PMM1 register and panel studies."""
import argparse
import csv
from datetime import datetime
from math import sqrt
from pathlib import Path
from statistics import median

import chain_native as cn
import single
from armprobe.report import require

COMPARISONS = (("renamed", "serial"), ("staged", "renamed"), ("paired", "staged"),
               ("ahead", "paired"), ("staged", "serial"), ("paired", "serial"),
               ("ahead", "serial"))


def references(mode):
    if mode == "confirm":
        return (("serial-chain","serial-two"),("local-chain","local-two"),
                ("local-chain","serial-chain"),("local-two","serial-two"),
                ("local-chain","dense"),("local-chain","csr"),("local-chain","sgemm"),
                ("cover-generic","local-chain"),("local-cover","cover-generic"),
                ("local-cover","local-chain"),("local-cover","local-two"),
                ("local-cover","dense"),("local-cover","csr"),("local-cover","sgemm"))
    if mode == "core":
        return COMPARISONS
    if mode == "issue":
        return COMPARISONS+(("stride","staged"),("paired","stride"),("scaled","paired"),
                            ("split","scaled"),("extract","split"),("scaled","serial"),
                            ("split","serial"),("extract","serial"))
    return ([("local-chain", x) for x in cn.methods(mode) if x != "local-chain"] +
            [("local-chain-bytes", "local-two-bytes"), ("local-two", "dense")])


def load(folder, mode):
    jobs = cn.schedule(mode)
    require((folder/"plan.csv").read_text() == cn.csv_text(jobs), "changed process schedule")
    known = cn.archive(mode)
    with (folder/"raw.csv").open() as stream:
        data = list(csv.DictReader(stream))
    group = single.collect(data)
    require(len(group) == len(jobs), "incomplete process set")
    blocksize = 2*cn.pairs(mode)*len(cn.methods(mode))
    require(len(data)==len(jobs)*blocksize, "wrong row count")
    verified = {}
    previous = None
    for i, job in enumerate(jobs):
        name, window, order = job["case"], job["window"], str(job["order_seed"])
        key = name, "", order, "", ""
        require(key in group, "missing invocation")
        block = group[key]
        require(len(block)==2*cn.pairs(mode) and set(block[0, 0]) == set(cn.methods(mode)), "incomplete methods")
        counts = set()
        for pos, r in enumerate(data[i*blocksize:(i+1)*blocksize]):
            method = r["method"]
            require((r["order_seed"],r["mode"],r["case"],int(r["window"]),r["goarch"]) ==
                    (order, mode, name, window, "arm64"), "wrong timing block")
            at, index = divmod(pos, len(cn.methods(mode)))
            require((int(r["pair"]),int(r["pass"]),int(r["position"])) ==
                    (*divmod(at, 2), index), "mistimed pass")
            stamp = datetime.fromisoformat(r["start"])
            require(previous is None or stamp > previous, "time order")
            previous = stamp
            template = {"sgemm":"dense","serial-chain":"local-chain","serial-two":"local-two",
                        "cover-generic":"local-cover"}.get(method,method)
            base = known[name]["local-chain" if mode in ("core","issue") else template]
            require(all(r[k]==base[k] for k in ("m","k","n","inputs","answer")), "guest input identity")
            require(int(r["products"]) == (16 if mode=="rotate" else 1), "wrong product count")
            left = 4*int(base["m"])*int(base["k"]) if method=="sgemm" else int(base["retained_B"])
            work = -1 if method=="sgemm" else int(base["work_B"])//2
            require((int(r["left_B"]),int(r["work_B"]))==(left,work), "wrong plan or workspace")
            require(int(r["cpu_ns"]) > 0 and int(r["thread_ns"]) > 0 and
                    r["probe_reps"]==block[0,0][method]["probe_reps"], "CPU or probe missing")
            cap = int(r["cap"])
            require((mode=="first" and cap>=int(r["reps"])) or
                    (mode!="first" and cap==0), "invalid allocation cap")
            counts.add(int(r["groups"]))
        require(len(counts)==1, "different exception counts")
        count = counts.pop()
        if mode in ("core","issue"):
            # Every row has at most three leftovers in one segment.
            require(0 <= int(known[name]["local-chain"]["records"])-4*count <= 3*int(base["m"]),
                    "impossible number of sparse groups")
        else:
            require(count==0, "unexpected group counter")
        verified.setdefault(name, []).append(block)
    require(set(verified)==set(known) and all(len(v)==cn.WINDOWS for v in verified.values()),
            "incomplete cases")
    return verified


def admissible(rows, percent, spread):
    for r in rows:
        wall = int(r["wall_ns"])
        for k in ("cpu_ns","thread_ns"):
            if 100*abs(int(r[k])-wall) > percent*wall:
                return False
    probes = [v for r in rows for v in single.probes(r)]
    return 100*max(probes) <= (100+spread)*min(probes)


def ns(r):
    return single.ns(r)/int(r["products"])


def measure(blocks, method, ref):
    times, bases, ratios, window_speed, passed, strict, stable_windows = [], [], [], [], [], [], set()
    passes = [[], []]
    thread = []
    for w, block in enumerate(blocks):
        local = []
        for i in range(len(block)//2):
            a,b = ([block[i,d][k] for d in (0,1)] for k in (method,ref))
            t,u = sqrt(ns(a[0])*ns(a[1])),sqrt(ns(b[0])*ns(b[1]))
            times.append(t)
            bases.append(u)
            ratios.append(u/t)
            def cpu(r):
                return int(r["thread_ns"])/int(r["reps"])/int(r["products"])
            thread.append(sqrt(cpu(b[0])*cpu(b[1])/(cpu(a[0])*cpu(a[1]))))
            local.append(u/t)
            for d in (0,1):
                passes[d].append(ns(b[d])/ns(a[d]))
            if admissible(a+b,5,10):
                passed.append(u/t)
                stable_windows.add(w)
            if admissible(a+b,2,5):
                strict.append(u/t)
        window_speed.append(median(local))
    enough = len(passed) >= 12 and len(stable_windows)==cn.WINDOWS
    def fmt(v):
        return f"{v:.8f}"
    x,y = blocks[0][0,0][method], blocks[0][0,0][ref]
    extra = {"thread_speed":fmt(median(thread))} if x.get("mode") in ("issue","confirm") else {}
    return dict(method=method, reference=ref, groups=x["groups"], **extra,
                left_B=x["left_B"], ref_left_B=y["left_B"], work_B=x["work_B"], ref_work_B=y["work_B"],
                time_ns=f"{median(times):.3f}",ref_ns=f"{median(bases):.3f}",speed=fmt(median(ratios)),
                min_window=fmt(min(window_speed)),max_window=fmt(max(window_speed)),
                forward=fmt(median(passes[0])),reverse=fmt(median(passes[1])),
                passed=len(passed),windows=len(stable_windows),enough=int(enough),
                stable=fmt(median(passed)) if passed else "NA",
                strict_n=len(strict),strict=fmt(median(strict)) if strict else "NA",
                **{f"window_{w}":fmt(speed) for w, speed in enumerate(window_speed)})


def aggregate(rows, mode="core"):
    supported = [r for r in rows if int(r["enough"])]
    def avg(records, key):
        values = [float(r[key]) for r in records if r[key]!="NA"]
        return f"{median(values):.8f}" if values else "NA"
    extra = {"thread_speed":avg(rows,"thread_speed")} if mode in ("issue","confirm") else {}
    return dict(cases=len(rows),speed=avg(rows,"speed"),**extra,
                wins=sum(float(r["speed"])>1 for r in rows),
                all_windows_faster=sum(float(r["min_window"])>1 for r in rows),
                min_speed=f'{min(float(r["speed"]) for r in rows):.8f}',
                max_speed=f'{max(float(r["speed"]) for r in rows):.8f}',
                supported=len(supported),stable_speed=avg(supported,"stable"),
                stable_wins=sum(float(r["stable"])>1 for r in supported),
                passed_pairs=sum(int(r["passed"]) for r in rows),
                total_pairs=len(rows)*cn.pairs(mode)*cn.WINDOWS,strict_speed=avg(rows,"strict"),
                strict_pairs=sum(int(r["strict_n"]) for r in rows),
                forward=avg(rows,"forward"),reverse=avg(rows,"reverse"))


def render(folder, mode):
    cases = load(folder, mode)
    known = cn.archive(mode)
    def family(name):
        suite = known[name]["dense"]["suite"]
        return suite+"-shuffle" if suite!="shuffle" and name.endswith("-shuffle") else suite
    suites = sorted({family(name) for name in cases})
    rows, grouped = [], []
    for method, ref in references(mode):
        for suite in suites:
            selected = [dict(suite=suite, case=name, **measure(blocks,method,ref))
                        for name,blocks in sorted(cases.items()) if family(name)==suite]
            rows.extend(selected)
            grouped.append(dict(suite=suite,method=method,reference=ref,**aggregate(selected,mode)))
    return {"paired.csv":cn.csv_text(rows),"groups.csv":cn.csv_text(grouped)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cn.OUT)
    p.add_argument("--modes", nargs="+", choices=cn.ALL_MODES, default=cn.ALL_MODES)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    for mode in args.modes:
        folder = args.dir/mode
        for name,text in render(folder, mode).items():
            if args.check:
                require((folder/name).read_text()==text,f"stale {folder/name}")
            else:
                (folder/name).write_text(text)


if __name__ == "__main__":
    main()
