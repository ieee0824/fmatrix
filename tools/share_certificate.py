"""Check pair-restricted ARMv6 certificates and the executable bounds on fixed inputs."""
import argparse
from collections import Counter
import csv
import os
from pathlib import Path
import subprocess
import tempfile

from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import factor_inputs
import price_common as pc
from share_dual import residual

PATH = cm.RESULTS/"chain-certificate"/"controls.csv"
RULES = dict(zip((0, 4, 6, 8, 9), pc.price.MENU, strict=True))
FIELDS = ("outside", "fixed", "unshareable", "base_residue", "base_lower", "base_steps", "lower", "steps",
          "queries", "lower_at", "score", "rule", "adjustment", "sets", "terms", "refs", "direct", "build",
          "header", "slots")
META = ("suite", "case", "inputs", "answer")


def coverage(data, m, k):
    """Use explicit pairs and unions, independent of Go's signed last-position state."""
    rows = []
    for i in range(m):
        d = {}
        for j, v in enumerate(data[i*k:(i+1)*k]):
            if v:
                d.setdefault(v, []).append(j)
        rows.extend(d.values() or [[]])
    freq = Counter((x, y) for a in rows for x, y in zip(a, a[1:]) if y-x < 256)
    for row in rows:
        allowed = set()
        for x, y in zip(row, row[1:]):
            if freq[x, y] > 1:
                allowed.update((x, y))
        yield len(row), len(allowed)


def residue(n, covered, a):
    best = residual(n)-a*n
    for u in range(n-covered, n-1):
        best = min(best, 64+residual(u)-a*u)
    return best


def floor(ref, score, correction):
    return min(pc.detail(ref, "share-direct")[-1], 16*int(ref["slots"])+(score+64+correction+15)//16)


def memory(r):
    d, t, v, u, slots = (int(r[k]) for k in ("sets", "terms", "refs", "direct", "slots"))
    return 4*slots+2*(d+t+v+u), 8*d


def check_row(r, ref, raw=None):
    require(all(r[k] == ref[k] for k in META), "changed input")
    n, g, h = (int(ref[k]) for k in ("nnz", "groups", "slots"))
    (outside, fixed, forced, base, lower0, steps0, lower, steps, count, a, score, rule, adj,
     d, t, v, u, build, header, slots) = (int(r[k]) for k in FIELDS)
    require(0 <= fixed <= g and 0 <= forced <= outside <= u <= n and n-outside >= 2*(g-fixed)
            and slots == h and int(ref["floor"]) <= base <= 341*h, "coverage")
    require(0 <= a <= 128 and 0 <= adj <= 128 and 1 <= count <= 9 and rule in RULES
            and (not adj or rule == 9) and (count > 1 or (not a and not adj)), "bad search")
    require(0 <= d <= 65536 and 2*d <= t <= 256*d and 2*d <= v <= 2047*h and bool(d) == bool(v)
            and max(2*t, 2*v) <= n-u <= 256*v and 5*t+4*d <= build <= 5*t+8*d
            and 9*v <= header and steps == 16*h+4*bool(d)+build+header, "wrong plan")
    s0 = pc.scores(ref, "share-a32")[3]
    require(s0+a*outside <= score <= min(pc.scores(ref, x)[3]+a*pc.detail(ref, x)[3]
                                        for x in pc.price.MENU) and
            score <= (73+a)*u+144*v+16*build, "supporting line")
    require(pc.lower_bound(ref) <= lower0 <= lower <= steps <= steps0
            and steps0 == pc.detail(ref, "share-choice")[-1] and lower0 == floor(ref, s0, base)
            and (lower > lower0) == (a > 0) and (lower0 == steps0) == (count == 1), "bound order")
    if not adj:
        winner = RULES[rule]
        require(pc.choice(ref) == winner and steps == steps0 and
                pc.detail(ref, winner)[:5] == (d, t, v, u, build), "not the original winner")
    else:
        require(steps < steps0 or sum(memory(r)) < sum(pc.memory(ref, "share-choice")), "worse tie")
    if raw is None:
        return
    factor_inputs.check(raw, ref)
    m, k = int(ref["m"]), int(ref["k"])
    rows = list(coverage(raw[64:64+m*k], m, k))
    require(len(rows) == g and sum(q for q, _ in rows) == n and
            sum(q-c for q, c in rows) == outside and sum(c == 0 for _, c in rows) == fixed
            and sum(q for q, c in rows if not c) == forced, "different pairs")
    require(sum(residue(q, c, 0) for q, c in rows) == base and
            floor(ref, score, sum(residue(q, c, a) for q, c in rows)) == lower, "different lower bound")


def index(rows, refs, verify=False):
    out = {r["case"]: r for r in rows}
    require(len(out) == len(rows) and out.keys() == refs.keys(), "certificate names")
    for name, r in out.items():
        raw = (cm.FIXTURES/(name+".pmm1")).read_bytes() if verify else None
        check_row(r, refs[name], raw)
    return out


def archive(verify=False):
    with PATH.open() as f:
        return index(list(csv.DictReader(f)), pc.archive(verify), verify)


def merge(refs, output):
    rows = []
    for line in output.splitlines():
        if line.startswith("dual,"):
            _, name, *values = line.split(",")
            rows.append({k: refs[name][k] for k in META} | dict(zip(FIELDS, values, strict=True)))
    index(rows, refs, True)
    return sorted(rows, key=lambda r: r["case"])


def run():
    refs = pc.archive(True)
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="dual-inputs-") as work:
        path = Path(work)/"manifest.csv"
        path.write_text(csv_text([{k: r[k] for k in pc.price.c.BASE} for r in refs.values()]))
        result = subprocess.run(["go", "test", "-tags", "chainbench purego", "-run", "^TestDualArchive$",
                                 "-count=1", "-v", "-timeout", "30m", "./internal/blockdot"],
                                cwd=cm.ROOT, text=True, stdout=subprocess.PIPE,
                                env=dict(os.environ, FMATRIX_DUAL_MANIFEST=str(path)))
    if result.returncode:
        raise RuntimeError(result.stdout[-1200:])
    return merge(refs, result.stdout)


def bounds(rows, refs):
    for name, r in sorted(rows.items()):
        ref = refs[name]
        previous = pc.lower_bound(ref)+pc.FIXED
        pair, lo, old, steps = (int(r[k])+pc.FIXED for k in ("base_lower", "lower", "base_steps", "steps"))
        yield dict(suite=r["suite"], case=name, previous=previous, pair=pair, lower=lo, original=old,
                   steps=steps, saved=old-steps, gap=steps-lo, ratio=f"{steps/lo:.8f}",
                   queries=r["queries"], supporting_price=r["lower_at"], chosen=RULES[int(r["rule"])],
                   adjustment=r["adjustment"], original_B=sum(pc.memory(ref, "share-choice")),
                   size_B=sum(memory(r)))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.verify_inputs:
        text = csv_text(run())
        if args.check:
            require(PATH.read_text() == text, "certificates changed")
        else:
            PATH.parent.mkdir(parents=True, exist_ok=True)
            PATH.write_text(text)
    text = csv_text(list(bounds(archive(), pc.archive())))
    path = PATH.with_name("bounds.csv")
    if args.check:
        require(path.read_text() == text, "bounds changed")
    else:
        path.write_text(text)


if __name__ == "__main__":
    main()
