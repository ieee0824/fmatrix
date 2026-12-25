"""Verify storage, logical reads and ARM instruction estimates for the same plans."""
import argparse
from collections import Counter
import csv
import os
from pathlib import Path
import subprocess
import tempfile

from armprobe import price
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import factor_inputs
import raw_common as rc
import share_common as sh

PATH = cm.RESULTS/"chain-price"/"controls.csv"
TRIALS = price.NAMES[-3:]
CUT = ("cut-16", "cut-256", "cut-dp256")
META = price.c.BASE+("binary", "common", "eligible", "csr_B", "unit_B", "pos_B")
DETAIL = ("sets", "terms", "refs", "direct", "build", "referenced", "explicit", "chunks", "tail", "steps")
FIELDS = (["groups", "slots", "floor"]+[m+"_"+f for m in CUT for f in cc.BILLS]
          + [m+"_"+f for m in price.MENU for f in DETAIL]+["chosen"])
FIXED = 98  # Pinned guest wrapper and constant setup, unused when choosing the plan.


def controls(native=False):
    return price.NAMES[:-len(TRIALS)]+(rc.EXTRA if native else ())


def comparisons(native=False):
    out = [(a, b) for a in TRIALS for b in controls(native)]
    out += [("share-choice", "share-a32"), ("share-choice", "share-balanced"),
            ("share-a32", "share-balanced"), ("share-traffic", "share-256")]
    return out


def fixtures():
    return cc.add_fixtures(sh.archive(True), price.series, ["conflict", "loopedge"])


def choice(r):
    return price.MENU[int(r["chosen"])]


def detail(r, method):
    if method == "share-choice":
        method = choice(r)
    return tuple(int(r[method+"_"+f]) for f in DETAIL)


def memory(r, method):
    d, t, v, u = detail(r, method)[:4]
    return 4*int(r["slots"])+2*(d+t+v+u), 8*d


def scores(r, method):
    d, t, v, u, build = detail(r, method)[:5]
    cap, io = 5*d+t+v+u, 5*(d+v)+3*(t+u)
    return cap, io, 7*cap+2*io, 73*u+144*v+16*build


def lower_bound(r):
    # Either no table, or a global setup and the per-group residue floor.
    units = scores(r, "share-a32")[3]+64+int(r["floor"])
    return min(detail(r, "share-direct")[-1], 16*int(r["slots"])+(units+15)//16)


def validate_detail(r, method, minimum):
    z, h, low = (int(r[f]) for f in ("nnz", "slots", "floor"))
    d, t, v, u, build, hr, hd, chunks, tail, steps = detail(r, method)
    require(0 <= d <= 65536 and 2*d <= t <= 256*d and 2*d <= v <= 2047*h and
            0 <= u <= 4094*h and max(2*t, 2*v, d*minimum) <= z-u <= 256*v
            and bool(d) == bool(v) and 5*t+4*d <= build <= 5*t+8*d, "bad shared counts")
    require(0 <= hr <= min(h, v) and v <= 2047*hr and 0 <= hd <= min(h, u)
            and hd <= chunks <= 16*hd and chunks <= u <= min(256*chunks, 4094*hd)
            and 0 <= tail <= min(3*chunks, u) and (u-tail) % 4 == 0, "loop counts")
    check = (16*h+4*bool(d)+build+9*v+4*hr+hd+16*chunks+18*((u-tail)//4)+6*tail)
    require(steps == check and 16*(steps-16*h-4*bool(d))-scores(r, method)[3] >= low,
            "wrong instruction estimate")


def validate(r):
    m, k, z, g, h, low = (int(r[f]) for f in ("m", "k", "nnz", "groups", "slots", "floor"))
    require(0 < m <= g <= min(m+z, 255*m) and g <= h <= g+z//4094 and
            0 < k <= 65536 and k % 4 == 0 and 0 <= z <= min(m*k, 786443)
            and int(r["n"]) == 4 and 0 <= low <= 341*h, "problem size")
    binary, common = int(r["binary"]), int(r["common"])
    eligible = k <= 16384 and common == z
    require(binary in (0, 1) and 0 <= common <= z and int(r["eligible"]) == int(eligible)
            and int(r["csr_B"]) == 4*(m+z) and int(r["unit_B"]) == 4*m+(2 if binary else 4)*z
            and int(r["pos_B"]) == 4*m+(2 if eligible else 4)*z, "base layout")
    require(0 <= int(r["chosen"]) < len(price.MENU), "plan index")
    for i, method in enumerate(price.MENU):
        validate_detail(r, method, (0, 15, 12, 12, 14)[i])
        if not i:
            d, _, _, u = detail(r, method)[:4]
            require(not d and u == z, "not direct")
        else:
            require(scores(r, method)[i-1] == min(scores(r, x)[i-1] for x in price.MENU), "not optimal")
    c, a = scores(r, "share-balanced")[:2]
    require(5*c <= 7*scores(r, "share-256")[0] and 187*a <= 260*scores(r, "share-traffic")[1],
            "balance bound")
    winner = min(price.MENU, key=lambda method: (detail(r, method)[-1], sum(memory(r, method))))
    require(choice(r) == winner and detail(r, winner)[-1] >= lower_bound(r), "invalid choice")


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == price.SUITES, "bad case set")
    for name, parent in sh.archive().items():
        require(name in refs and all(str(refs[name][k]) == v for k, v in parent.items() if k in refs[name]),
                "different prior input or support cost")
    for r in rows:
        validate(r)
    for blocks, n in price.FAMILY:
        r = refs[f"conflict-{6*blocks}-{n}"]
        require(int(r["k"]) == blocks*6 and int(r["m"]) == n*15+630*(blocks-1)
                and int(r["nnz"]) == n*30*blocks+2520*(blocks-1), "family dimensions")
    for n in (111, 112, 113):
        r = refs["loop-"+str(n)]
        require(detail(r, "share-a32")[0] == int(n > 112) and
                detail(r, "share-choice")[-1] == 29*n+18, "short loop")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        for name, r in fixtures().items():
            require(all(str(r[k]) == refs[name][k] for k in META), "different fixture")
    return refs


def check_plan(plan, r):
    m, k, z = (int(r[f]) for f in ("m", "k", "nnz"))
    work = (4 if "csr3" in plan else 8)*((k+15) & ~15)
    require(plan["dense"] == (m*((k+15) & ~15), work) and plan["csr"] == (4*(m+z), 0) and
            plan["ones-or-csr"] == (int(r["unit_B"]), 0) and
            plan["scale-pos"] == (int(r["pos_B"]), 0), "direct controls")
    require(plan["words-8"][1] == plan["right-paired-8"][1] == (work if z else 0) and
            plan["gather-paired"][1] == plan["scan-both"][1], "scratch")
    if "csr3" in plan:
        require(plan["csr3"] == (4*m+3*z, 0), "packed CSR")
    for method in CUT:
        require(plan[method] == cc.memory(r, method), "cut storage "+method)
    for method in price.MENU+("share-choice",):
        require(plan[method] == memory(r, method), "share storage "+method)


def fresh_counters(ref, method):
    """Share4 on the pinned A32 guest, including stack, metadata and output."""
    h, m = int(ref["slots"]), int(ref["m"])
    d, t, v, u, _, hr, hd, j, _, steps = detail(ref, method)
    sr = 100+4*h+8*hr+4*hd+16*bool(d)
    sw = 108+4*hr
    read = sr+44+4*h+2*d+6*(t+u)+10*v+hr+j
    write = sw+16*m+8*d
    return dict(insns=FIXED+steps, read_B=read, write_B=write, stack_read_B=sr, stack_write_B=sw)


def check_counters(r, expected):
    for key, value in expected.items():
        require(r[key] == value, f"{r['case']} {r['method']} {key}: {r[key]} != {value}")


def check_traffic(r, ref):
    method = r["method"]
    d, t, v, u = detail(ref, method)[:4]
    sh.check_arrays(r, ref, d, t, v, u)
    if r["phase"] == "fresh":
        check_counters(r, fresh_counters(ref, method))


def merge(refs, output, fields=FIELDS, validate_rows=index):
    refs = refs.copy()
    rows = []
    for line in output.splitlines():
        if line.startswith("price,"):
            _, name, *values = line.split(",")
            base = refs.pop(name)
            added = dict(zip(fields, values, strict=True))
            require(all(str(base[k]) == v for k, v in added.items() if k in base), "different prior plan")
            rows.append({k: base[k] for k in META} | added)
    require(not refs, "missing prices")
    validate_rows(rows)
    return sorted(rows, key=lambda r: r["case"])


def run_archive(refs, kind, fields, validate_rows):
    for name, r in refs.items():
        factor_inputs.check((cm.FIXTURES/(name+".pmm1")).read_bytes(), r)
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="price-inputs-") as work:
        path = Path(work)/"manifest.csv"
        path.write_text(csv_text([{k: r[k] for k in price.c.BASE} for r in refs.values()]))
        result = subprocess.run(["go", "test", "-tags", "chainbench purego", "-run", f"^Test{kind}Archive$",
                                 "-count=1", "-v", "-timeout", "30m", "./internal/blockdot"],
                                cwd=cm.ROOT, text=True, stdout=subprocess.PIPE,
                                env=dict(os.environ) | {f"FMATRIX_{kind.upper()}_MANIFEST": str(path)})
    if result.returncode:
        raise RuntimeError(result.stdout[-1200:])
    return merge(refs, result.stdout, fields, validate_rows)


def run():
    return run_archive(fixtures(), "Price", FIELDS, index)


def bounds(refs):
    for name, r in sorted(refs.items()):
        lo = lower_bound(r)
        out = {k: r[k] for k in ("suite", "case")}
        out.update(winner=choice(r), lower_insns=FIXED+lo)
        for method in price.MENU+("share-choice",):
            steps = detail(r, method)[-1]
            c, a = scores(r, method)[:2]
            out.update({method+"_insns": FIXED+steps, method+"_gap": steps-lo,
                        method+"_bytes": 2*c+4*int(r["slots"]), method+"_io": 2*a})
        yield out


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.verify_inputs:
        text = csv_text(run())
        if args.check:
            require(PATH.read_text() == text, "prices changed")
        else:
            PATH.parent.mkdir(parents=True, exist_ok=True)
            PATH.write_text(text)
    refs = archive()
    text = csv_text(list(bounds(refs)))
    path = PATH.with_name("bounds.csv")
    if args.check:
        require(path.read_text() == text, "bounds changed")
    else:
        path.write_text(text)


if __name__ == "__main__":
    main()
