"""Additional robustness checks; never replace the preregistered paired estimate."""
import argparse
from math import sqrt
from pathlib import Path
from statistics import median

import chain_native as cn
import chain_native_report as report
from armprobe.report import require


def one_window(block, method, ref):
    raw, relative = [], []
    for i in range(len(block)//2):
        times, probes = [], []
        for name in (method,ref):
            a,b = [block[i,d][name] for d in (0,1)]
            times.append(sqrt(report.ns(a)*report.ns(b)))
            # Geometric mean of the two probes on each of the two passes.
            x,y = report.single.probes(a)
            u,v = report.single.probes(b)
            probes.append((x*y*u*v)**0.25)
        ratio = times[1]/times[0]
        raw.append(ratio)
        relative.append(ratio*probes[0]/probes[1])
    return raw,relative


def minus_one(groups, skip):
    return median(x for i,g in enumerate(groups) if i!=skip for x in g)


def row(suite, method, ref, sample):
    raw = [r[0] for r in sample]
    norm = [r[1] for r in sample]
    periods = [median(median(g[w]) for g in raw) for w in range(cn.WINDOWS)]
    omit = [median(minus_one(g,w) for g in raw) for w in range(cn.WINDOWS)]
    full = [median(x for group in g for x in group) for g in raw]
    adjusted = [median(x for group in g for x in group) for g in norm]
    one_less = [median(full[:i]+full[i+1:]) for i in range(len(full))]
    def fmt(x):
        return f"{x:.8f}"
    return dict(suite=suite,method=method,reference=ref,cases=len(raw),speed=fmt(median(full)),
                probe_relative=fmt(median(adjusted)),
                relative_wins=sum(x>1 for x in adjusted),
                min_omit_case=fmt(min(one_less)),max_omit_case=fmt(max(one_less)),
                min_omit_window=fmt(min(omit)),max_omit_window=fmt(max(omit)),
                **{f"window_{i}":fmt(v) for i,v in enumerate(periods)})


def render(folder, mode):
    known = cn.archive(mode)
    cases = report.load(folder,mode)
    by_suite = {}
    for name in sorted(cases):
        suite = known[name]["dense"]["suite"]
        if suite!="shuffle" and name.endswith("-shuffle"):
            suite += "-shuffle"
        by_suite.setdefault(suite,[]).append(cases[name])
    rows = []
    for a,b in report.references(mode):
        for suite in sorted(by_suite):
            sample = []
            for windows in by_suite[suite]:
                x = [one_window(block,a,b) for block in windows]
                sample.append(tuple(zip(*x)))
            rows.append(row(suite,a,b,sample))
    return cn.csv_text(rows)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir",type=Path,default=cn.OUT)
    p.add_argument("--modes",nargs="+",choices=cn.LONG,default=cn.LONG)
    p.add_argument("--check",action="store_true")
    args = p.parse_args()
    for mode in args.modes:
        dest = args.dir/mode/"sensitivity.csv"
        text = render(dest.parent,mode)
        if args.check:
            require(dest.read_text()==text,"stale "+str(dest))
        else:
            dest.write_text(text)


if __name__=="__main__":
    main()
