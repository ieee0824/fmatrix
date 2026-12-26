"""Decide whether reference count and the ARM1176 decoder cost can be minimized together."""
import argparse
import csv
import json
from pathlib import Path

from armprobe.report import require
import row_arm as arm
import row_certify as cert
import row_order as bench

REPORT = cert.REPORT/"joint-optimum"


def mixed(r, rows, path, find):
    groups = cert.index(rows)
    require(max(map(len, groups)) <= 256, "wide transition in mixed objective")
    name = r["case"]
    if find:
        import row_arm_search as search
        from row_search import Problem
        d = Problem(name, r["inputs"], rows, discount=1, multiplier=2)
        ref = json.loads((cert.PROOFS/(name+".json")).read_text())
        path.parent.mkdir(parents=True, exist_ok=True)
        search.prove(d, ref, path, 500)
    item = json.loads(path.read_text())
    require((item["inputs"], item["case"]) == (r["inputs"], name), "wrong mixed witness")
    degrees = [2*len(g)-1 for g in groups]
    pairs = [(i, j, 2*delta) for i, j, delta in cert.edges(groups)]
    value = cert.lower_bound(degrees, pairs, item["price"], item["odd"])
    leaves = 0
    if "branches" in item:
        other, leaves, _ = cert.branch_bound(degrees, pairs, item["branches"])
        value = max(value, other)
    lower = cert.round_up(value, sum(degrees), cert.lattice(degrees, pairs))
    _, stats = arm.evaluate(rows, arm.expand(rows, item["seq"]), reads=True)
    refs, _, _, cost = stats
    require(9*refs+cost == 15*len(rows)+degrees.count(1)+9*lower, name+": mixed lower bound")
    return refs, cost, leaves


def prepare(folder, find):
    with (arm.REPORT/"plans.csv").open() as f:
        rows_by_name = {r["case"]: r for r in csv.DictReader(f)}
    needed = set()
    for r, rows, _, _ in cert.cases():
        name = r["case"]
        a = rows_by_name.pop(name)
        ref, cost = int(a["min_refs"]), int(a["min_insns"])
        leaves = 0
        x, y = ref, cost
        if int(a["ref_insns"]) == cost:
            how = "reference-witness"
        elif int(a["arm_refs"]) == ref:
            how = "arm-witness"
        elif max(map(len, rows)) > 256:
            # The subset DP uses (instructions, reads) as its lexicographic key.
            how = "subset"
            y, order = arm.directed(rows)
            _, stats = arm.evaluate(rows, order)
            x = stats[0]
            require(y == stats[3] == cost, name+": directed mismatch")
        else:
            needed.add(name)
            how = "mixed"
            x, y, leaves = mixed(r, rows, folder/(name+".json"), find)
        require(x >= ref and y >= cost, name+": individual optimum")
        yield dict(case=name, how=how, leaves=leaves, min_refs=ref, min_insns=cost,
                   witness_refs=x, witness_insns=y, joint=int((x, y) == (ref, cost)))
    require(not rows_by_name and needed == {p.stem for p in folder.glob("*.json")},
            "incomplete joint problem set")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=REPORT)
    g = p.add_mutually_exclusive_group()
    g.add_argument("--check", action="store_true")
    g.add_argument("--search", action="store_true", help="requires the optional solver environment")
    args = p.parse_args()
    results = list(prepare(args.dir/"certificates", args.search))
    bench.output(args.dir/"plans.csv", results, args.check)
    print(sum(r["joint"] for r in results), "simultaneous optima out of", len(results))
    for r in results:
        if not r["joint"]:
            print(r)


if __name__ == "__main__":
    main()
