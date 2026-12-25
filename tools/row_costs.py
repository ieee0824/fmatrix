"""Independently count row-pricing coverage and identify executable candidates."""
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
import share_certificate as sc
from share_row_prices import secant

PATH = cm.RESULTS/"chain-row-prices"/"controls.csv"
METHODS = ("row-whole", "row-union", "row-pair", "row-line", "row-chord")
ORIGINAL = pc.price.MENU
SHORT = ("share-direct", "share-traffic", "share-a32", "row-pair", "row-chord")
DETAIL = ("sets", "terms", "refs", "direct", "build", "header", "score", "lower", "steps")
FIELDS = (["duplicate", "covered", "matched", "items"]+[n+"_"+x for n in METHODS for x in DETAIL])


def accounting(data, m, k):
    rows = []
    for i in range(m):
        parts = {}
        for j, c in enumerate(data[i*k:(i+1)*k]):
            if c:
                parts.setdefault(c, []).append(j)
        rows.extend(tuple(x) for x in parts.values() or [()])
    repeats = Counter(rows)
    freq = Counter(a[i:i+d] for a in rows for d in (2, 3)
                   for i in range(len(a)-d+1) if a[i+d-1]-a[i] < 256)
    for a in rows:
        union = set()
        best = [0]
        for j in range(1, len(a)+1):
            val = best[-1]
            for d in (2, 3):
                if j >= d and freq[a[j-d:j]] >= 2:
                    val = max(val, best[j-d]+d)
                    union.update(a[j-d:j])
            best.append(val)
        yield len(a), len(union), best[-1], bool(a and repeats[a] > 1)


def corrections(rows):
    totals = [0]*len(METHODS)
    raw = [0]*len(METHODS)
    for n, c, match, dup in rows:
        prices = (295 if dup else -73, 295 if n == c else 0,
                  (127 if n == 2 else 295) if n == c else 0, secant(n, c), secant(n, match))
        for i, a in enumerate(prices):
            totals[i] += sc.residue(n, match if i == 4 else c, a)
            raw[i] += (73+a)*n
    return totals, raw


def detail(r, method):
    if method in ORIGINAL:
        values = pc.detail(r, method)
        return values[:4]+(values[-1],)
    return tuple(int(r[method+"_"+f]) for f in ("sets", "terms", "refs", "direct", "steps"))


def storage(d, t, v, u, slots):
    return 4*slots+2*(d+t+v+u), 8*d


def memory(r, method):
    return storage(*detail(r, method)[:4], int(r["slots"]))


def choose(r, menu):
    return min(menu, key=lambda m: (detail(r, m)[-1], sum(memory(r, m))))


def check(r, raw=None):
    z, groups, h = (int(r[k]) for k in ("nnz", "groups", "slots"))
    data = tuple(int(r[k]) for k in FIELDS[:4])
    dup, covered, whole, match = data
    require(0 <= dup <= groups and 0 <= whole <= covered <= groups and 2*whole <= match <= z,
            "row eligibility")
    if raw is not None:
        m, k = int(r["m"]), int(r["k"])
        factor_inputs.check(raw, r)
        rows = list(accounting(raw[64:64+m*k], m, k))
        require(len(rows) == groups and data == (sum(d for n, c, x, d in rows),
                sum(n == c and n > 0 for n, c, x, d in rows), sum(n == x and n > 0 for n, c, x, d in rows),
                sum(x for n, c, x, d in rows)), "eligibility changed")
        corr, direct = corrections(rows)
    upper = min(detail(r, m)[-1] for m in ORIGINAL+METHODS)
    for i, name in enumerate(METHODS):
        d, t, v, u, build, header, score, lower, steps = (int(r[name+"_"+f]) for f in DETAIL)
        require(0 <= d <= 65536 and 2*d <= t <= 256*d and 2*d <= v <= 2047*h and bool(d) == bool(v)
                and 0 <= u <= z and max(2*t, 2*v) <= z-u <= min(match, 256*v)
                and 5*t+4*d <= build <= 5*t+8*d and header >= 9*v, "invalid group plan")
        require(steps == 16*h+4*bool(d)+build+header and lower <= upper and
                16*build+144*v <= score <= 16*build+144*v+368*u, "row-pricing bill")
        if raw is not None:
            require(score <= direct[i] and lower == sc.floor(r, score, corr[i]), "row bound mismatch")


def index(rows, refs, verify=False):
    data = {x["case"]: x for x in rows}
    require(data.keys() == refs.keys() and len(data) == len(rows), "row-pricing inputs")
    out = {}
    for name, r in data.items():
        ref = refs[name]
        require(all(str(r[k]) == str(ref[k]) for k in sc.META), "changed row inputs")
        out[name] = ref | r
        check(out[name], (cm.FIXTURES/(name+".pmm1")).read_bytes() if verify else None)
    return out


def archive():
    with PATH.open() as stream:
        return index(list(csv.DictReader(stream)), pc.archive())


def merge(refs, stdout):
    rows = []
    for line in stdout.splitlines():
        if line.startswith("group,"):
            _, name, *values = line.split(",")
            rows.append({k: refs[name][k] for k in sc.META} | dict(zip(FIELDS, values, strict=True)))
    index(rows, refs, True)
    return sorted(rows, key=lambda r: r["case"])


def run_go(refs, test, var):
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="group-inputs-") as folder:
        path = Path(folder)/"manifest.csv"
        path.write_text(csv_text([{k: r[k] for k in pc.price.c.BASE} for r in refs.values()]))
        result = subprocess.run(["go", "test", "-tags", "chainbench purego", "-run", "^"+test+"$",
                                 "-count=1", "-v", "-timeout", "45m", "./internal/blockdot"],
                                cwd=cm.ROOT, text=True, stdout=subprocess.PIPE,
                                env=dict(os.environ, **{var: str(path)}))
    if result.returncode:
        raise RuntimeError(result.stdout[-1200:])
    return result.stdout


def bounds(refs, certs):
    for name, r in sorted(refs.items()):
        cert = certs[name]
        proposed = ("row-whole", "row-pair", "row-chord")
        old, new = choose(r, ORIGINAL), choose(r, SHORT)
        lo = max(int(cert["lower"]), *(int(r[m+"_lower"]) for m in proposed))
        hi = min(int(cert["steps"]), *(detail(r, m)[-1] for m in proposed))
        require(lo <= hi and old == pc.choice(r), "crossed bounds")
        yield dict(suite=r["suite"], case=name, old=old, new=new, old_steps=detail(r, old)[-1]+pc.FIXED,
                   new_steps=detail(r, new)[-1]+pc.FIXED, old_B=sum(memory(r, old)), new_B=sum(memory(r, new)),
                   cert_steps=int(cert["steps"])+pc.FIXED, best_steps=hi+pc.FIXED, lower=lo+pc.FIXED, gap=hi-lo)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.verify_inputs:
        refs = pc.archive(True)
        text = csv_text(merge(refs, run_go(refs, "TestRowQuoteArchive", "FMATRIX_ROW_MANIFEST")))
        if args.check:
            require(PATH.read_text() == text, "different row plans")
        else:
            PATH.parent.mkdir(parents=True, exist_ok=True)
            PATH.write_text(text)
    text = csv_text(list(bounds(archive(), sc.archive())))
    path = PATH.with_name("bounds.csv")
    if args.check:
        require(path.read_text() == text, "different row bounds")
    else:
        path.write_text(text)


if __name__ == "__main__":
    main()
