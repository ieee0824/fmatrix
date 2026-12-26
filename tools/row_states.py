"""Exact wire sizes and matched original / permuted public inputs for prefix state tables."""
from argparse import ArgumentParser
from hashlib import sha256
from pathlib import Path
from random import Random
import struct

from armprobe.product_cases import Problem, frame
from armprobe.report import require
from exploration.rivals.sixteenth.codec import expand
import factor_inputs
import row_categories
import row_compact
import row_match
from row_order import output
import row_public
import row_recovery

ROOT = row_public.ROOT/"states"
ORACLE = Path(expand.__file__).parent
NAMES = ("dense", "csr", "ones-or-csr", "direct8", "panel-byte", "panel-four",
         "natural3", "three", "few", "naturalappend", "sparse3", "sparsefew", "bytes3", "bytesfew")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 4 for b in NAMES[:i]]
PROFILES = (("natural3", "natural3"), ("three", "short3"), ("few", "short"))


def problems():
    proof = {r["case"]: r for r in row_compact.read(ORACLE/"fixture-panel.csv")}
    for ds in row_categories.DATA:
        for original, p, _ in row_categories.matrices(ds):
            ref = proof.pop(p.case)
            for mixed in (False, True):
                name = "states-"+p.case+("-mixed" if mixed else "-plain")
                m, k = p.m, p.k
                order = list(range(k))
                if mixed:
                    Random(71267+k).shuffle(order)
                a = bytes(p.a[i*k+j] for i in range(m) for j in order)
                b = [p.b[4*j+t] for j in order for t in range(4)]
                q = Problem(name, m, k, 4, a, b)
                buf, ih, ah = frame(q)
                require(ih == ref["permuted_inputs" if mixed else "source_inputs"] and
                        ah == original["answer"] == ref["answer"], "changed public pair")
                row = dict(case=name, suite=ds.name+("-mixed" if mixed else "-plain"), source=p.case,
                           m=m, k=k, n=4, nnz=original["nnz"], inputs=ih, answer=ah)
                yield row, q, buf
    require(not proof, "unused public inputs")


def profile():
    lookup = {(r["case"], int(r["permuted"]), r["mode"]): r
              for f in ("public.csv", "permuted.csv") for r in row_compact.read(ORACLE/f)}
    cache = {}
    for row, p, buf in problems():
        m, k = p.m, p.k
        g, s = row_public.panels(p)
        row.update(panels=g, slots=s)
        sig = expand.signatures(p.a, m, k)
        key = k, tuple(sorted(p.a[i*k:(i+1)*k] for i in range(m)))
        if key not in cache:
            cache[key] = expand.solve(sig, m)
        for name, mode in PROFILES:
            cost, adds, count, number, groups = cache[key][mode]
            image = expand.pack(sig, m, groups)
            out = expand.unpack_and_check(image, m, k, p.a, p.b, buf[-16*m:])
            oracle = lookup[row["source"], int(p.case.endswith("-mixed")), mode]
            require(out["peak"] <= 256 and (cost+7)//8 == out["total_B"] and
                    all(str(v) == oracle[x] for x, v in out.items()), "different reference "+p.case)
            # A sparse command writes two counts then one ID per arithmetic
            # child. The bias additions do not have a parent operand.
            live = flips = 0
            for group in groups:
                classes = [(1 << m)-1]
                for j in group:
                    classes, flip, *_ = expand.extend(classes, sig[j])
                    live += 1
                    flips += flip
            sparse = 1+3*count+3*live+adds-flips
            values = dict(groups=count, order=number, width=out["bits"], header=out["header_B"],
                          work=out["work_B"], adds=adds, flips=flips, append=sparse,
                          scanned=out["build_states"], writes=out["build_writes"],
                          sha256=sha256(image).hexdigest())
            row.update({name+"_"+v: x for v, x in values.items()})
        yield row


def archive(write=False):
    refs = {r["case"]: r for r in row_compact.read(ROOT/"profiles.csv")}
    require(len(refs) == len({r["inputs"] for r in refs.values()}) == 48, "state roster")
    if write:
        row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
        for row, p, buf in problems():
            r = refs[p.case]
            require(all(str(v) == r[k] for k, v in row.items()), "state fixture")
            raw = bytearray(32)+buf
            struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
            factor_inputs.check(raw, r)
            (row_match.FIXTURES/(p.case+".pmm1")).write_bytes(raw)
    return refs


def costs(r):
    m, k, z, g, s = (int(r[v]) for v in ("m", "k", "nnz", "panels", "slots"))
    stride = (k+15) & ~15
    unit = (m+31)//32*s
    base = {"dense": (m*stride, 4*stride), "csr": (4*z+4*m, 0), "ones-or-csr": (2*z+4*m, 0),
            "direct8": (z, 0), "panel-byte": (2*g+32*unit, 64*g), "panel-four": (2*g+16*unit, 64*g)}
    for compact, sparse, byte in (("natural3", "naturalappend", None),
                                  ("three", "sparse3", "bytes3"), ("few", "sparsefew", "bytesfew")):
        n, bits, header, commands, work = (int(r[compact+"_"+x]) for x in
                                           ("groups", "width", "header", "append", "work"))
        base[compact] = (header+(m*bits+7)//8, work)
        base[sparse] = (commands+(m*bits+7)//8, work)
        if byte:
            base[byte] = (commands+m*n, work)
    return base


def cap(method, r):
    estimate = (8*int(r["m"])*int(r["k"])+(64 << 10)
                if method.removeprefix("setup-") in NAMES[:6] else 2 << 20)
    return max(1, min(2048, (24 << 20)//estimate))


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "state input set")
    for name, row in refs.items():
        wanted = costs(row)
        if setup:
            wanted = {"setup-"+m: cost for m, cost in wanted.items()}
        require(actual[name] == wanted, f"{name}: state plans {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+m for m in NAMES)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"profiles.csv", profile(), args.check)
        print("verified", len(archive(True)), "state inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-states", "row-states-pack",
                                                         archive(), PAIRS), args.check)
