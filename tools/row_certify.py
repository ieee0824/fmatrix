"""Check free-order reference certificates with integer arithmetic, without an LP solver."""
import argparse
import csv
import json
from math import gcd
from pathlib import Path

from armprobe.report import require
from chain_native import csv_text
from scan_bound_inputs import cases

ROOT = Path(__file__).resolve().parents[1]
REPORT = ROOT/"results"/"row-order"
PROOFS = REPORT/"certificates"
SCALE = 10**6


def index(rows):
    return sorted(set(tuple(r) for r in rows if r), key=lambda r: (len(r), r))


def edges(groups):
    # Deliberately ignore the Go prefix index. Examine every pair of sets.
    bits = [sum(1 << j for j in row) for row in groups]
    for i, x in enumerate(bits):
        size = len(groups[i])
        for j in range(i+1, len(bits)):
            twice = 2*(x & bits[j]).bit_count()
            if twice > size:
                yield i, j, size+len(groups[j])-twice


def lattice(degrees, pairs):
    unit = 0
    for u, v, d in pairs:
        for x in (u, v):
            if degrees[x] > d:
                unit = gcd(unit, degrees[x]-d)
    return max(1, unit)


def lower_bound(degrees, pairs, prices, cuts=()):
    n = len(degrees)
    require(len(prices) == n and all(type(x) is int and x >= 0 for x in prices), "bad row prices")
    parent = list(range(n+1))

    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x

    value = -2*sum(prices)
    weights = {(i, j): d*SCALE+prices[i]+prices[j] for i, j, d in pairs}
    for nodes, boundary, multiplier in cuts:
        require(type(multiplier) is int and multiplier > 0, "invalid cut price")
        require(len(nodes) == len(set(nodes)) and all(type(i) is int and 0 <= i < n for i in nodes),
                "invalid vertex set")
        s = set(nodes)
        f = set(map(tuple, boundary))
        require(len(f) == len(boundary) and len(f) % 2 == 1 and
                all(type(i) is int and type(j) is int and (i, j) in weights and ((i in s) != (j in s))
                    for i, j in f), "invalid odd boundary")
        for i, j in weights:
            if (i in s and j in s) or (i, j) in f:
                weights[i, j] += multiplier
        value -= multiplier*(len(s)+len(f)//2)
    tree = [(d*SCALE+prices[i], i, n) for i, d in enumerate(degrees)]
    tree.extend((w, i, j) for (i, j), w in weights.items())
    count = 0
    for w, i, j in sorted(tree):
        a, b = find(i), find(j)
        if a != b:
            parent[b] = a
            value += w
            count += 1
            if count == n:
                break
    require(count == n, "disconnected graph")
    return value


def round_up(value, total, unit):
    # Any optimum restarts on nonprofitable arcs. Its savings are multiples of unit.
    return total - (SCALE*total-value)//(SCALE*unit)*unit


def apply(groups, sequence, rows, partial, answer):
    require(len(sequence) == len(groups) and all(type(i) is int for i in sequence)
            and sorted(sequence) == list(range(len(groups))), "not a permutation")
    outputs = {(): [0]*4}
    prior = set()
    acc = [0]*4
    cost = starts = 0
    for i in sequence:
        row = groups[i]
        now = set(row)
        if len(now ^ prior) >= len(row):
            prior = set()
            acc = [0]*4
            starts += 1
        cost += len(now ^ prior)
        for sign, change in ((-1, prior-now), (1, now-prior)):
            for j in change:
                for lane in range(4):
                    acc[lane] += sign*partial[4*j+lane]
        outputs[row] = acc.copy()
        prior = now
    require([x for r in rows for x in outputs[tuple(r)]] == answer, "wrong reconstructed product")
    return cost, starts


def verify(control, rows, partial, answer, plan, record):
    name = control["case"]
    require(record["case"] == name and record["inputs"] == control["inputs"], "changed source "+name)
    groups = index(rows)
    degrees = list(map(len, groups))
    pairs = list(edges(groups))
    require((len(groups), len(pairs)) == (int(plan["unique"]), int(plan["edges"])), name+": graph")
    total = sum(degrees)
    unit = lattice(degrees, pairs)
    value = lower_bound(degrees, pairs, record["price"], record.get("odd", ()))
    lower = round_up(value, total, unit)
    upper, starts = apply(groups, record["seq"], rows, partial, answer)
    previous_low, previous_high = int(plan["lower"]), int(plan["free"])
    lo, hi = lower, upper
    require(previous_low <= lo <= hi <= previous_high, name+": inconsistent or weaker bounds")
    return dict(case=name, groups=len(groups), edges=len(pairs), unit=unit,
                independent=total, go_lower=previous_low, go_upper=previous_high,
                tree_scaled=value, proof_lower=lower, witness_upper=upper, starts=starts,
                lower=lo, upper=hi, gap=hi-lo, saved_min=previous_high-hi, saved_max=previous_high-lo)


def render(folder):
    with (REPORT/"plans.csv").open() as f:
        plans = {r["case"]: r for r in csv.DictReader(f)}
    expected = {k for k, v in plans.items() if int(v["edges"])}
    require(expected == {p.stem for p in folder.glob("*.json")}, "unexpected certificate set")
    results = []
    for r, rows, partial, answer in cases():
        name = r["case"]
        if name in expected:
            cert = json.loads((folder/(name+".json")).read_text())
        else:
            n = len(index(rows))
            cert = dict(case=name, inputs=r["inputs"], seq=list(range(n)), price=[0]*n)
        results.append(verify(r, rows, partial, answer, plans.pop(name), cert))
    require(not plans, "missing controls")
    return csv_text(results)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=PROOFS)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    text = render(args.dir)
    path = args.dir.parent/"bounds.csv"
    if args.check:
        require(path.read_text() == text, "different reference intervals")
    else:
        path.write_text(text)
    print(text, end="")


if __name__ == "__main__":
    main()
