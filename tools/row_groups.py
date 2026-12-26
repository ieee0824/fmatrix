"""Equal-degree binary inputs, hidden column groups and a suffix-DP size oracle."""
import argparse
from array import array
import csv
from random import Random
import struct

from armprobe import probe
from armprobe.product_cases import Problem, frame
from armprobe.report import require
import factor_inputs
import row_order

ROOT = row_order.REPORT/"groups"
FIXTURES = probe.ROOT/"build"/"row-groups-inputs"
SIZES = (256, 1024, 4096, 16384, 65536)
SUITES = ("groups", "permuted", "random")
NAMES = ("dense", "ones-or-csr", "direct8", "panel-four", "panel-byte", "group-four", "group-byte", "smaller")
PAIRS = ([("group-four", x) for x in ("panel-four", "group-byte", "direct8", "ones-or-csr", "dense")]
         +[("group-byte", x) for x in ("panel-byte", "direct8", "dense")]
         +[("smaller", x) for x in ("group-four", "direct8", "dense")]
         +[("panel-four", "direct8"), ("panel-four", "dense")])


def problems(m):
    r = Random(26000000+m)
    k = 128
    a = array("b", [0])*(m*k)
    for i in range(0, m*k, 16):
        for j in r.sample(range(16), 2):
            a[i+j] = 1
    b = array("b", r.randbytes(4*k))
    yield Problem(f"groups-{m}", m, k, 4, a, b)
    order = list(range(k))
    r.shuffle(order)
    x, y = a[:], b[:]
    for j, t in enumerate(order):
        x[j::k] = a[t::k]
        y[4*j:4*j+4] = b[4*t:4*t+4]
    yield Problem(f"permuted-{m}", m, k, 4, x, y)
    z = array("b", [0])*(m*k)
    for i in range(0, m*k, k):
        for j in r.sample(range(k), 16):
            z[i+j] = 1
    yield Problem(f"random-{m}", m, k, 4, z, b)


def dimensions(p):
    # Compute rank with high pivots and invert the order of columns.
    trans = bytes.maketrans(bytes([0, 1]), b"01")
    def mask(i):
        return int(p.a[i:i+p.k].tobytes().translate(trans), 2)
    basis = {}
    origin = mask(0)
    for i in range(0, p.m*p.k, p.k):
        row = mask(i)
        require(row.bit_count() == 16, "not row-regular")
        y = row ^ origin
        while y:
            h = y.bit_length()
            if h not in basis:
                basis[h] = y
                break
            y ^= basis[h]
    return len(basis)


def panels(p):
    # One arbitrary-precision integer per column. Counts fit in base 256
    # without carrying into the next row, even at the largest width.
    cols = [int.from_bytes(p.a[i::p.k].tobytes(), "little") for i in range(p.k)]
    unit = 16*((p.m+31)//32)
    best = [None]*p.k+[(0, 0, 0)]
    for i in reversed(range(p.k)):
        total = 0
        options = []
        for j in range(i+1, min(i+16, p.k)+1):
            total += cols[j-1]
            v = total.to_bytes(p.m, "little")
            hi = next(t for t in range(j-i, -1, -1) if t in v)
            if j-i == 16 and v.count(hi) != p.m:
                continue
            cost, g, s = best[j]
            options.append((cost+66+unit*hi, g+1, s+hi))
        best[i] = min(options)
    return best[0]


def expected(r):
    m, k, g, s = (int(r[x]) for x in ("m", "k", "panels", "slots"))
    z = 16*m
    sizes = {"dense": (m*k, 4*k), "ones-or-csr": (2*z+4*m, 0), "direct8": (z, 0)}
    for prefix in ("panel", "group"):
        extra = 0
        if prefix == "group" and int(r["apply"]):
            g, s, extra = 8, 16, k
        for label, unit in (("four", 16), ("byte", 32)):
            sizes[prefix+"-"+label] = (unit*((m+31)//32)*s+2*g+extra, 64*g+4*extra)
    sizes["smaller"] = min((sizes[x] for x in ("group-four", "direct8")), key=sum)
    return sizes


def raw_input(p):
    buf, inputs, answer = frame(p)
    raw = bytearray(32)+buf
    struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
    return raw, inputs, answer


def generate():
    FIXTURES.mkdir(exist_ok=True, parents=True)
    for m in SIZES:
        for suite, p in zip(SUITES, problems(m), strict=True):
            raw, inputs, answer = raw_input(p)
            if suite == "groups":
                first = answer
            elif suite == "permuted":
                require(answer == first, "permutation changed a product")
            rank = dimensions(p)
            # The eight known independent block indicators (or the all-ones
            # vector) span the kernel if these exact ranks are attained.
            require(rank == (127 if suite == "random" else 120), p.case+": ambiguous kernel")
            cost, g, s = panels(p)
            lower = 8*66 + 16*((m+31)//32)*16
            apply = int(rank == 120 and lower+5*p.k < cost)
            r = dict(suite=suite, case=p.case, m=m, k=p.k, n=p.n, nnz=m*16,
                     rank=rank, panels=g, slots=s, apply=apply, inputs=inputs, answer=answer)
            for key, value in expected(r).items():
                r[key+"_B"] = sum(value)
            require(r["panel-four_B"] == cost and r["group-four_B"] == (lower+5*p.k if apply else cost),
                    "incorrect cost")
            factor_inputs.check(raw, r)
            (FIXTURES/(p.case+".pmm1")).write_bytes(raw)
            yield r


def archive(write=False):
    with (ROOT/"controls.csv").open() as f:
        refs = {p["case"]: p for p in csv.DictReader(f)}
    require(refs.keys() == {f"{s}-{m}" for s in SUITES for m in SIZES}, "missing column inputs")
    for name, r in refs.items():
        for key, value in expected(r).items():
            require(int(r[key+"_B"]) == sum(value), name+": changed size")
        if write:
            path = FIXTURES/(name+".pmm1")
            if not path.exists():
                row_order.output(ROOT/"controls.csv", generate(), True)
            factor_inputs.check(path.read_bytes(), r)
    return refs


def check_plans(refs, plans):
    require(refs.keys() == plans.keys(), "different group roster")
    for name, plan in plans.items():
        want = expected(refs[name])
        require(plan == want, f"{name}: expected {want} got {plan}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    row_order.output(ROOT/"controls.csv", generate(), args.check)
    print("Checked inputs, answers and panel costs:", len(archive(True)))
