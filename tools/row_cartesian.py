"""Fixed-order one-hot products, uniform permutations, one-row defects and controls."""
from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict
from itertools import product
from math import prod
from random import Random
import struct

from armprobe.product_cases import Problem, frame
from armprobe.report import require
from exploration.rivals.seventeenth.codec import check_cut_pairs as oracle
import factor_inputs
import row_categories
import row_compact
import row_livecut
import row_match
from row_order import output
import row_public
import row_recovery
import row_recut

ROOT = row_public.ROOT/"cartesian"
CONTROLS = row_recut.NAMES[:6]+("live-unit-two", "live-pair2")
CANDIDATES = ("expand", "expand-go", "split", "split-go")
NAMES = CONTROLS+CANDIDATES
PAIRS = [(b, a) if a == b+"-go" else (a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = " ".join([a+"/"+b for a in ("expand", "split") for b in CONTROLS]+
                   ["split/expand", "expand/expand-go", "split/split-go", "split-go/expand-go"])
LENGTHS = (54, 216, 864, 4320, 12960)
SEED = 20261227


def fixtures():
    for ds in row_categories.DATA:
        data = ds.data()
        width = 0
        ids = []
        for column in zip(*data, strict=True):
            ids.append({x: width+i for i, x in enumerate(sorted(set(column)))})
            width += len(ids[-1])
        k = (width+3) & ~3
        b = array("b", Random(SEED+ds.number).randbytes(4*k))
        nursery = ds.name == "nursery"
        for m in LENGTHS if nursery else (512, min(ds.records, 4096) if ds.name == "connect" else ds.records):
            for layout in (("original", "columns", "reverse", "shuffle", "edit") if nursery else ("original",)):
                order = list(range(m))
                cols = list(range(k))
                if layout == "columns":
                    Random(SEED+2*m).shuffle(cols)
                elif layout == "reverse":
                    order.sort(key=lambda i: data[i][::-1])
                elif layout == "shuffle":
                    Random(SEED+2*m+1).shuffle(order)
                a = array("b", [0])*(m*k)
                for i, r in enumerate(order):
                    for t, (f, value) in enumerate(zip(ids, data[r], strict=True)):
                        j = f[value]
                        if layout == "edit" and i == m//2 and t == len(ids)-1:
                            j = min(f.values())+(j-min(f.values())+1) % len(f)
                        a[i*k+cols[j]] = 1
                rhs = b[:]
                for j, target in enumerate(cols):
                    rhs[4*target:4*target+4] = b[4*j:4*j+4]
                suite = "other" if not nursery else {
                    "original": "original", "columns": "reordered", "reverse": "reordered",
                    "shuffle": "shuffle", "edit": "corrupt"}[layout]
                label = f"cart-{ds.name}-{m}-{layout}"
                yield suite, ds.name, layout, ds.features, Problem(label, m, k, 4, a, rhs)
    for dims in ((2,)*5, (2,)*8, (2,)*12, (7, 5, 3, 2), (7, 5, 3, 2, 4, 3)):
        m, k, degree = prod(dims), 128, 16
        for pos in ([0] if dims[0] == 2 else [0, len(dims)//2, len(dims)-1]):
            order = list(range(1, len(dims)))
            order.insert(pos, 0)
            cols = Random(SEED+m).sample(range(k), k)
            a = array("b", [0])*(m*k)
            for i, digits in enumerate(product(*(range(dims[j]) for j in order))):
                for x, j in zip(digits, order, strict=True):
                    a[i*k+cols[sum(dims[:j])+x]] = 1
                for h in range(degree-len(dims)):
                    a[i*k+cols[sum(dims)+h]] = 1
            layout = "binary" if dims[0] == 2 else f"mixed{pos}"
            name = f"cart-synth-{m}-{layout}"
            rhs = array("b", Random(SEED+3*m).randbytes(4*k))
            yield "synthetic", "synth", layout, degree, Problem(name, m, k, 4, a, rhs)


def problems():
    original = {}
    for suite, source, layout, degree, p in fixtures():
        require(p.a.count(1) == degree*p.m, "one-hot count")
        buf, ih, ah = frame(p)
        raw = bytearray(32)+buf
        struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
        row = dict(case=p.case, suite=suite, source=source, layout=layout, m=p.m, k=p.k, n=4,
                   nnz=degree*p.m, degree=degree, inputs=ih, answer=ah)
        factor_inputs.check(raw, row)
        if layout == "original":
            original[source, p.m] = ah
        if layout == "columns":
            require(ah == original[source, p.m], "column permutation changed the answer")
        yield row, p, raw


def recognize(p):
    """Infer periods from column weights, then compare with reference bit strings."""
    fixed = 0
    groups = defaultdict(list)
    for j in range(p.k):
        col = p.a[j::p.k].tobytes()
        w = col.count(1)
        if not w or w == p.m:
            fixed += bool(w)
            continue
        if p.m % w:
            return None
        radix = p.m//w
        start = col.index(1)
        length = col[start:].find(b"\0")
        if length < 0:
            length = p.m-start
        period = radix*length
        if p.m % period or start % length or start >= period:
            return None
        pattern = bytes(start)+bytes([1])*length+bytes(period-start-length)
        if col != pattern*(p.m//period):
            return None
        groups[length].append((radix, start//length))
    axes = []
    stride = 1
    for step, labels in sorted(groups.items()):
        if step != stride or sorted(labels) != [(len(labels), j) for j in range(len(labels))]:
            return None
        axes.append(len(labels))
        stride *= len(labels)
    return (fixed, axes) if stride == p.m and fixed+len(axes) >= 3 and axes else None


def live_profile(r, p, raw):
    tree = row_recut.column_tree(raw, p.m, p.k)
    signed, units = row_recut.encode(raw, p.m, p.k)
    for name, keys, unit in (("live-pair2", signed, False), ("live-unit-two", units, True)):
        rules, left, shared = -1, 1+p.m*((p.k+7)//8), False
        if sum(len(x) for _, x in keys) <= (63 if unit else 15)*p.m and max(len(x) for _, x in keys) <= 127:
            _, _, script, rows = oracle.plan(keys, width=2)
            if max(map(len, rows)) <= 2:
                rules = len(script)
                shared, groups = row_livecut.compile_groups(tree, keys, p.a, True, unit)
                left = 11+sum(len(op) for g in groups for op in g)+3*rules+2*p.m
        r.update({name+"_rules": rules, name+"_shared": int(shared), name+"_left": left})


def profiles():
    for r, p, raw in problems():
        groups, slots = row_public.panels(p)
        info = recognize(p)
        fixed, axes = info if info else (0, [])
        n = fixed+sum(axes)
        q = 0
        if info:
            spans = [prod(axes[:i]) for i in range(1, len(axes))] or [1]
            q = min(spans, key=lambda s: s+p.m//s)
        r.update(panels=groups, slots=slots, encoded=int(bool(info)), active=n, fixed=fixed,
                 factors="x".join(map(str, axes)) or "-", span=q, pivot=max(axes, default=0),
                 adds=p.m+n-max(axes)-1 if info else 0)
        live_profile(r, p, raw)
        yield r


def archive(write=False):
    src = row_compact.read(ROOT/"profiles.csv")
    refs = {r["case"]: r for r in src}
    require(len(refs) == len(src) == len({r["inputs"] for r in src}) == 40, "Cartesian roster")
    if write:
        row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
        for row, p, raw in problems():
            require(all(str(v) == refs[p.case][k] for k, v in row.items()), "Cartesian fixture")
            (row_match.FIXTURES/(p.case+".pmm1")).write_bytes(raw)
    return refs


def costs(r):
    m, k, d, g, s = (int(r[n]) for n in ("m", "k", "degree", "panels", "slots"))
    stride = (k+15) & ~15
    bits = m*((k+7)//8)
    out = {"dense": (m*stride, 4*stride), "ones-or-csr": (2*m*d+4*m, 0), "direct": (m*d, 0),
           "panel-byte": (2*g+32*((m+31)//32)*s, 64*g), "lut4": (bits, 128*((k+3)//4)),
           "lut8": (bits, 2048*((k+7)//8))}
    for name in CONTROLS[6:]:
        work = 2064 if int(r[name+"_rules"]) >= 0 else out["lut8"][1]
        out[name] = int(r[name+"_left"]), work
    for name in CANDIDATES:
        q = int(r["span"])
        if q:
            left = 9+int(r["active"])+len(r["factors"].split("x"))
            out[name] = left, 0 if name.startswith("expand") else 8*(q+m//q)
        else:
            out[name] = 1+bits, out["lut8"][1]
    return out


def cap(method, r):
    name = method.removeprefix("setup-")
    return row_recut.cap("lut8" if name in CANDIDATES else name.removeprefix("live-"), r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 40, "Cartesian plans")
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
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    if args.prepare:
        data = list(profiles())
        output(ROOT/"profiles.csv", data, args.check)
        print(Counter((r["suite"], r["encoded"]) for r in archive().values()))
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-cartesian", "row-cartesian-pack", archive(), PAIRS),
               args.check)
