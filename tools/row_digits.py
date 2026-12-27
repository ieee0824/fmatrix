"""Independent reference costs for compressed digit differences with interval repairs."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from dataclasses import replace
import os
from pathlib import Path
from random import Random
import struct
import subprocess

from armprobe.product_cases import Problem, frame
from armprobe.report import require
from exploration.rivals.seventeenth.build.digitcheck import solve
import factor_inputs
import row_cartesian as cart
from row_categories import Dataset
import row_compact
import row_match
from row_order import output
import row_public
import row_recut
import row_recovery

ROOT = cart.ROOT/"digits"
SEED = 202612274
SOURCES = (
    Dataset("car", 19, "car%2Bevaluation", "car.data", "1559d51dcf327f4f8c71b711ceed7fd95a382fc8d8e1998667f4f23b82860403", 1728, 6),
    Dataset("balance", 12, "balance%2Bscale", "balance-scale.data", "4f8ec31ea68c2f9e63f397b4c24cc1e345022b6886ab8f1bd69dd359b230125e", 625, 4, True),
)
CONTROLS = ("dense", "ones-or-csr", "direct-or-csr", "panel-byte", "lut4", "lut8", "expand", "split")
MODES = ("reset", "step", "mix", "work")
NAMES = CONTROLS+MODES+("work-go",)
PAIRS = [(b, a) if a == b+"-go" else (a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join([a+"/"+b for a in MODES for b in CONTROLS]+
                   ["step/reset", "mix/reset", "mix/step", "work/mix", "work/work-go"])


def added():
    for ds in SOURCES:
        data = ds.data()
        m, width = len(data), 0
        ids = []
        for col in zip(*data, strict=True):
            ids.append({x: width+i for i, x in enumerate(sorted(set(col)))})
            width += len(ids[-1])
        k = (width+3) & ~3
        b = array("b", Random(SEED+ds.number).randbytes(4*k))
        for kind in ("original", "edit", "block", "shuffle"):
            order = list(range(m))
            if kind == "shuffle":
                Random(SEED+2*m).shuffle(order)
            count = {"edit": 1, "block": m//16}.get(kind, 0)
            start = m//2-count//2
            a = array("b", [0])*(m*k)
            for i, row in enumerate(order):
                for t, (v, d) in enumerate(zip(data[row], ids, strict=True)):
                    col = d[v]
                    if start <= i < start+count and t == ds.features-1:
                        col = min(d.values())+(col-min(d.values())+1) % len(d)
                    a[i*k+col] = 1
            yield "extra-"+kind, ds.name, kind, count, Problem(f"digit-{ds.name}-{kind}", m, k, 4, a, b)

    for suite, ds, layout, _, p in cart.fixtures():
        if suite != "original" or ds != "nursery" or p.m not in (4320, 12960):
            continue
        order = Random(SEED+p.m).sample(range(p.m), 1024)
        for count in (1, 4, 16, 64, 256, 1024):
            a = p.a[:]
            for i in order[:count]:
                start = i*p.k+24
                block = a[start:start+3]
                require(block.count(1) == 1, "final nursery feature")
                a[start:start+3] = block[-1:]+block[:-1]
            require(sum(x != y for x, y in zip(a, p.a, strict=True)) == 2*count, "overlapping edits")
            yield "scattered", ds, "edits", count, replace(p, case=f"digit-edits-{p.m}-{count}", a=a)

    m, k = 4096, 128
    b = array("b", Random(SEED+20).randbytes(4*k))
    rng = Random(SEED+21)
    halves = [rng.getrandbits(64) for _ in range(k)]
    one = array("b", ((i >> (j % 12)) & 1 for i in range(m) for j in range(k)))
    two = array("b", ((halves[j] >> (i//64 if j%2 else i%64)) & 1 for i in range(m) for j in range(k)))
    edits = two[:]
    for i in rng.sample(range(m), 16):
        edits[i*k+rng.randrange(k)] ^= 1
    iid = array("b", (rng.getrandbits(1) for _ in range(m*k)))
    for kind, count, a in (("copies", 0, one), ("functions", 0, two), ("flips", 16, edits), ("iid", 0, iid)):
        yield "variable", "variable", kind, count, Problem("digit-"+kind, m, k, 4, a, b)


def corpus(write=False, full=False):
    for r in cart.archive(write).values():
        src = {k: r[k] for k in ("case", "suite", "source", "layout", "m", "k", "n", "nnz", "degree", "inputs",
                                  "answer", "panels", "slots", "encoded", "active", "factors", "span")}
        yield dict(src, minimum=r["degree"], edits=int(r["layout"] == "edit"))
    for suite, ds, layout, count, p in added():
        buf, ih, ah = frame(p)
        raw = bytearray(32)+buf
        struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
        z = [sum(p.a[j:j+p.k]) for j in range(0, len(p.a), p.k)]
        row = dict(case=p.case, suite=suite, source=ds, layout=layout, m=p.m, k=p.k, n=4, nnz=sum(z),
                   degree=max(z), inputs=ih, answer=ah)
        if full:
            info = cart.recognize(p)
            fixed, axes = info if info else (0, [])
            q, u = 1, 1
            for d in axes[:-1]:
                u *= d
                if u+p.m//u < q+p.m//q:
                    q = u
            g, s = row_public.panels(p)
            row.update(panels=g, slots=s, encoded=int(bool(info)), active=sum(axes)+fixed,
                       factors="x".join(map(str, axes)) or "-", span=q if info else 0)
        row.update(minimum=min(z), edits=count)
        factor_inputs.check(raw, row)
        if write:
            (row_match.FIXTURES/(p.case+".pmm1")).write_bytes(raw)
        yield row


def generate():
    profiles, checks = [], []
    for r in corpus(True, True):
        name = r["case"]
        m, k, d, lo = (int(r[x]) for x in ("m", "k", "degree", "minimum"))
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        a = raw[64:64+m*k]
        for i, mode in enumerate(MODES, start=1):
            result = solve(a, m, k, mode)
            left, work = (m*d, 0) if d == lo else (m*((k+7)//8), 2048*((k+7)//8))
            score, total, area, writes, patches = result if result else (-1, -1, -1, 0, 0)
            accepted = result is not None and score < left+work
            record = dict(encoded=int(accepted), left=total-area if accepted else left+1, work=area if accepted else work,
                          corrected=writes if accepted else 0, patches=patches if accepted else 0,
                          score=score, proposal=total, proposal_writes=writes, proposal_patches=patches)
            r.update({mode+"_"+key: v for key, v in record.items()})
            checks.append(dict(case=name, m=m, k=k, mode=i,
                               **{key: record[key] for key in ("encoded", "left", "work", "corrected", "patches")}))
        require(r["mix_proposal"] <= min(r["step_proposal"], r["reset_proposal"]), "mix optimum")
        require(r["work_proposal_writes"] <= r["mix_proposal_writes"], "weighted optimum")
        profiles.append(r)
    require(len(profiles) == 64, "digit input count")
    return profiles, checks


def archive(write=False):
    src = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]: r for r in src}
    require(len(refs) == len(src) == len({r["inputs"] for r in src}) == 64, "digit source roster")
    if write:
        for row in corpus(True):
            require(all(str(v) == refs[row["case"]][k] for k, v in row.items()), "different digit fixture")
    return refs


def costs(r):
    m, k, z, d, lo, g, s = (int(r[n]) for n in ("m", "k", "nnz", "degree", "minimum", "panels", "slots"))
    stride = (k+15) & ~15
    bits = m*((k+7)//8)
    out = {"dense": (m*stride, 4*stride), "ones-or-csr": (2*z+4*m, 0),
           "panel-byte": (2*g+32*((m+31)//32)*s, 64*g), "lut4": (bits, 128*((k+3)//4)),
           "lut8": (bits, 2048*((k+7)//8))}
    out["direct-or-csr"] = (z, 0) if d == lo else out["ones-or-csr"]
    for label in ("expand", "split"):
        q = int(r["span"])
        if q:
            size = 9+int(r["active"])+len(r["factors"].split("x"))
            out[label] = size, 8*(q+m//q) if label == "split" else 0
        else:
            out[label] = bits+1, out["lut8"][1]
    for name in MODES:
        out[name] = int(r[name+"_left"]), int(r[name+"_work"])
    out["work-go"] = out["work"]
    return out


def cap(method, r):
    label = method.removeprefix("setup-")
    if label not in CONTROLS[:4]:
        label = "lut8"
    return row_recut.cap("direct" if label == "direct-or-csr" else label, r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 64, "digit plans")
    for name, r in refs.items():
        expected = {("setup-" if setup else "")+x: v for x, v in costs(r).items()}
        require(actual[name] == expected, f"{name}: {actual[name]} != {expected}")


class Pack:
    NAMES = tuple("setup-"+label for label in NAMES)
    PAIRS = [("setup-"+x, "setup-"+y) for x, y in PAIRS]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--prepare", action="store_true")
    ap.add_argument("--download", action="store_true")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--go", action="store_true")
    args = ap.parse_args()
    if args.download:
        for ds in SOURCES:
            ds.data(True)
    if args.prepare:
        profiles, records = generate()
        output(ROOT/"profiles.csv", profiles, args.check)
        output(ROOT/"oracle.csv", records, args.check)
        for mode in MODES:
            print(mode, Counter(r["suite"] for r in profiles if r[mode+"_encoded"]))
    if args.go:
        archive(True)
        env = dict(os.environ, FMATRIX_DIGIT_INPUTS=str(row_match.FIXTURES.resolve()),
                   FMATRIX_DIGIT_ORACLE=str((ROOT/"oracle.csv").resolve()))
        subprocess.run(["go", "test", "-v", "-count=1", "-run", "^TestDigitOracle$", "./internal/indexpanel"],
                       env=env, cwd=Path(__file__).resolve().parents[1], check=True)
    if not (args.go or args.prepare or args.download):
        output(ROOT/"recovery.csv", row_recovery.recovery("row-digits", "row-digits-pack", archive(), PAIRS), args.check)
