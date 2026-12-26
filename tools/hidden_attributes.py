"""Permute one-hot columns before the Go planner receives a single row."""
import argparse
from array import array
from collections import defaultdict
import csv
import json
from random import Random
from statistics import median
import subprocess

from armprobe.product_cases import Problem, frame
from armprobe.report import require
import row_categories as source
import row_order
import row_groups

ROOT = row_groups.ROOT/"hidden"
PROGRAM = row_order.BUILD/"hidden-columns"
TRIALS = 64


def complete(ds):
    rows = ds.data()
    k, fields = 0, []
    for column in zip(*rows, strict=True):
        values = sorted(set(column))
        fields.append({v: k+j for j, v in enumerate(values)})
        k += len(values)
    k = (k+3) & ~3
    a = array("b", [0])*(len(rows)*k)
    for i, row in enumerate(rows):
        for lookup, v in zip(fields, row, strict=True):
            a[i*k+lookup[v]] = 1
    b = array("b", Random(source.SEED+ds.number).randbytes(4*k))
    return Problem(ds.name+"-full", len(rows), k, 4, a, b)


def permute(p, seq, trial):
    order = list(range(p.k))
    seq.shuffle(order)
    x, y = p.a[:], p.b[:]
    for j, old in enumerate(order):
        x[j::p.k] = p.a[old::p.k]
        y[4*j:4*j+4] = p.b[4*old:4*old+4]
    return Problem(f"{p.case}-{trial}", p.m, p.k, 4, x, y)


def original(ds):
    for info, p, _ in source.matrices(ds):
        if info["layout"] == "sorted":
            yield p, TRIALS, info["answer"]
    full = complete(ds)
    yield full, 1, frame(full)[2]


def inputs(ds, full_only=False):
    for original_case, count, answer in original(ds):
        if full_only and count != 1:
            continue
        seq = Random(26260000+1000*ds.number+original_case.m)
        seen = set()
        for trial in range(count):
            p = permute(original_case, seq, trial)
            buf, digest, actual = frame(p)
            require(actual == answer and digest not in seen, p.case+": permutation")
            seen.add(digest)
            r = dict(dataset=ds.name, case=p.case, m=p.m, k=p.k, degree=ds.features, trial=trial,
                     full=int(count == 1), inputs=digest, answer=answer)
            yield r, p, buf


def verify(r):
    m, k, d, applied, g, s, a, b = (int(r[h]) for h in
        ("m", "k", "degree", "Applied", "Panels", "Slots", "GroupPanels", "GroupSlots"))
    unit = 16*((m+31)//32)
    require(g*16 >= k and a*16 >= k and s >= d and b >= d and
            int(r["PlainB"]) == 66*g+unit*s and int(r["GroupB"]) == 66*a+unit*b+5*applied*k
            and int(r["MinimumB"]) == min(m*d, int(r["GroupB"])), "storage or shape")
    if applied:
        require((int(r["Balanced"]) == 1 or r.get("Status") == "colored") and int(r["Largest"]) <= 16 and b == d and
                int(r["GroupB"]) < int(r["PlainB"]), "invalid reordering")
    else:
        require((g, s) == (a, b), "changed fallback")


def run(color):
    row_order.BUILD.mkdir(exist_ok=True, parents=True)
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-o", PROGRAM, "./cmd/columngroups"], check=True)
    with subprocess.Popen([PROGRAM]+(["-color"] if color else []), stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        for ds in source.DATA:
            for r, p, buf in inputs(ds):
                proc.stdin.write(buf)
                proc.stdin.flush()
                result = json.loads(proc.stdout.readline())
                cost, g, s = row_groups.panels(p)
                require((cost, g, s) == (result["PlainB"], result["Panels"], result["Slots"]),
                        p.case+": changed fixed-order optimum")
                r.update(result)
                verify(r)
                yield r
        proc.stdin.close()
        require(proc.wait() == 0, "Go verifier failed")


def summary(rows):
    groups = defaultdict(list)
    for r in rows:
        verify(r)
        groups[r["dataset"], int(r["m"])].append(r)
    require(len(groups) == 16 and len(rows) == 4*(3*TRIALS+1), "roster")
    for (ds, m), items in groups.items():
        first = items[0]
        require(len(items) == (1 if int(first["full"]) else TRIALS) and
                all(len({i[k] for i in items}) == 1 for k in
                    ("k", "degree", "answer", "Rank", "Classes", "Largest", "Balanced")), "group invariants")
        require(len({i["inputs"] for i in items}) == len(items), "duplicate")
        record = dict(dataset=ds, m=m, k=first["k"], degree=first["degree"], trials=len(items),
                   rank=first["Rank"], classes=first["Classes"], largest=first["Largest"],
                   balanced=first["Balanced"], applied=sum(int(i["Applied"]) for i in items),
                   plain_equal=sum(int(i["Slots"]) == int(i["degree"]) for i in items),
                   after_equal=sum(int(i["GroupSlots"]) == int(i["degree"]) for i in items),
                   plain_slots=median(int(i["Slots"]) for i in items),
                   group_slots=median(int(i["GroupSlots"]) for i in items),
                   ratio=f"{median(int(i['PlainB'])/int(i['GroupB']) for i in items):.8f}")
        if "Status" in first:
            for status in ("colored", "budget", "impossible", "width", "multiple"):
                record[status] = sum(i["Status"] == status for i in items)
            record["max_steps"] = max(int(i["Steps"]) for i in items)
        yield record


def compare(rows):
    with (ROOT/"cases.csv").open() as f:
        for r, old in zip(rows, csv.DictReader(f), strict=True):
            require(all(str(r[k]) == v for k, v in old.items() if k not in
                        ("Applied", "GroupPanels", "GroupSlots", "GroupB", "MinimumB")), "changed control")
            require(r["Status"] in ("balanced", "colored", "impossible", "budget", "width", "multiple")
                    and (r["Status"] == "balanced") == bool(int(r["Balanced"]))
                    and int(r["GroupB"]) <= int(old["GroupB"]) and 0 <= int(r["Steps"]) <= 4096,
                    "changed selection")
            if r["Status"] != "colored":
                require(all(str(r[k]) == v for k, v in old.items()), "fallback moved")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    parser.add_argument("--color", action="store_true")
    args = parser.parse_args()
    folder = ROOT/"color" if args.color else ROOT
    if args.offline:
        with (folder/"cases.csv").open() as f:
            rows = list(csv.DictReader(f))
    else:
        rows = list(run(args.color))
    if args.color:
        compare(rows)
    if not args.offline:
        row_order.output(folder/"cases.csv", rows, args.check)
    row_order.output(folder/"summary.csv", summary(rows), args.offline or args.check)
    print("verified", len(rows), "column permutations")


if __name__ == "__main__":
    main()
