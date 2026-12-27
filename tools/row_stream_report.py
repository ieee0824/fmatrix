"""Cost of recoding a fixed two-axis prediction. No charge for selecting that prediction twice."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from decimal import Decimal
from statistics import median

from armprobe.report import require
from row_compact import read
from row_divergent_audit import needs_replication
from row_order import output
from row_recovery import first
import row_streams as family
from scan_common import folder


def classify(r):
    roster = "designed" if r["suite"] == "designed" else "inherited"
    branch = "fallback" if not int(r["dual-i_encoded"]) else ("patched" if r["patch_rows"] else "exact")
    yield "all", "all"
    yield "roster", roster
    yield "branch", branch
    yield "population", roster+"-"+branch
    yield "atoms", "yes" if r["atoms_saved"] else "no"
    yield "dataset", r["source"]


def fmt(items):
    return f"{median(items):.6f}" if items else ""


def times(root, names, prefix, refs):
    """Keep picoseconds as integers for a strict break-even test."""
    got = {}
    for r in read(root/"timings.csv"):
        case, method = r["case"], r["method"].removeprefix(prefix)
        key = case, method
        t = Decimal(r["time_ns"])*1000
        require(key not in got and t > 0 and t == int(t), "invalid stream timing")
        require(r["method"] == prefix+method and method in names and case in refs, "wrong plan")
        size, work = family.costs(refs[case])[method]
        require((size, work, size+work) == tuple(int(r[k]) for k in ("left_B","work_B","total_B")),
                "stream size mismatch")
        got[key] = int(t)
    require(len(got) == len(refs)*len(names), "missing timing")
    return got


def verdict(values):
    tags = set(values)
    if {"faster","slower"} <= tags:
        return "reversal"
    if len(tags) == 1 and tags <= {"faster", "slower"}:
        return next(iter(tags))
    return "unresolved"


def earlier(kind):
    root = folder("row-"+kind, True)
    runs = [root, root/"repeat"]
    if needs_replication(kind):
        runs.extend((root/"replication", root/"replication"/"repeat"))
    return runs


def comparisons(path, refs):
    data = {}
    for r in read(path/"comparisons.csv"):
        k = r["case"], r["method"], r["reference"]
        require(k not in data and k[0] in refs, "invalid stream comparison")
        require(r["decision"] in ("faster","slower","inconclusive","insufficient"), "unrecognized decision")
        data[k] = r
    require(set(data) == {(c,a,b) for c in refs for a,b in family.PAIRS}, "stream contrasts")
    return data


def recover(refs, pairs, runs, setup):
    """Cross all estimates conservatively. From the common precomputed dual-i, its surcharge is zero."""
    for c, r in refs.items():
        for a in family.VARIANTS:
            key = c,a,"dual-i"
            savings = [t[c,"dual-i"]-t[c,a] for t in runs]
            fees = [t[c,a] for t in setup]
            votes = [p[key]["decision"] for p in pairs]
            limit = first(max(fees), min(savings))
            yield dict(case=c, suite=r["suite"], m=r["m"], method=a, reference="dual-i",
                       primary=verdict(votes[:2]), product=verdict(votes),
                       min_recode_ns=f"{Decimal(min(fees))/1000:.3f}",
                       max_recode_ns=f"{Decimal(max(fees))/1000:.3f}",
                       min_saved_ns=f"{Decimal(min(savings))/1000:.3f}",
                       max_saved_ns=f"{Decimal(max(savings))/1000:.3f}",
                       strict_from=limit, supported_from=limit if verdict(votes)=="faster" else "")


def summarize(refs, pairs, recovery):
    groups = defaultdict(list)
    for name, r in refs.items():
        for axis, group in classify(r):
            groups[axis,group].append(name)
    for a,b in family.PRIMARY:
        for (axis,group),cases in sorted(groups.items()):
            rows = [[p[c,a,b] for p in pairs] for c in cases]
            decisions = [verdict(v["decision"] for v in line) for line in rows]
            primary = [verdict(v["decision"] for v in line[:2]) for line in rows]
            cnt = Counter(decisions)
            ratios = []
            for case in cases:
                costs = family.costs(refs[case])
                ratios.append(Decimal(sum(costs[a]))/sum(costs[b]))
            both = sum(d=="faster" and z < 1 for d,z in zip(decisions,ratios,strict=True))
            counts = [recovery[c,a] for c in cases if b=="dual-i" and recovery[c,a]]
            ret = dict(method=a, reference=b, axis=axis, group=group, count=len(cases))
            for field in ("speed","thread_speed"):
                for i, data in enumerate(zip(*rows,strict=True), 1):
                    ret[field+str(i)] = fmt([Decimal(r[field]) for r in data])
            ret.update(faster=cnt["faster"], slower=cnt["slower"], undecided=cnt["unresolved"],
                       reversal=cnt["reversal"], primary_faster=primary.count("faster"),
                       primary_slower=primary.count("slower"), size_ratio=fmt(ratios),
                       smaller=sum(z<1 for z in ratios), equal=ratios.count(1), smaller_and_faster=both,
                       reuse_count=len(counts) if b=="dual-i" else "", reuse_median=fmt(counts))
            yield ret


def main(check):
    refs = family.archive()
    use = earlier("streams")
    convert = earlier("streams-pack")
    hashes = {(p/"program.sha256").read_bytes() for p in use+convert}
    require(len(hashes)==1, "stream executable changed")
    require(len(set(family.PRIMARY))==len(family.PRIMARY) and set(family.PRIMARY)<=set(family.PAIRS),
            "comparisons need consistent orientation")
    runs = [times(p,family.NAMES,"",refs) for p in use]
    setup = [times(p,family.VARIANTS,"setup-",refs) for p in convert]
    products = [comparisons(p,refs) for p in use]
    rows = list(recover(refs,products,runs,setup))
    output(family.ROOT/"recovery.csv",rows,check)
    limits = {(r["case"],r["method"]):r["supported_from"] for r in rows}
    output(family.ROOT/"breakdown.csv",summarize(refs,products,limits),check)
    print(len(refs),"inputs,",len(family.PRIMARY),"contrasts,",len(use),"products,",len(convert),"recodes")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    main(parser.parse_args().check)
