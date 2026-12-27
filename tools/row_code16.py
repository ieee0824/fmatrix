"""Matched variable-weight panels for 16-bit exact binary support programs."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from functools import lru_cache
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
from exploration.rivals.seventeenth.build import check_fast as theory
import factor_inputs
import row_compact
import row_groups
import row_joint
import row_match
from row_order import output
import row_recovery

ROOT = row_joint.ROOT/"code16"
SIZES = (259, 4099, 65536, 131101)
STYLES = ("all", "ordered", "classic", "extended", "pairs", "five", "special", "corner",
          "noise64", "noise8", "permuted", "random")
NAMES = ("dense", "csr", "ones-or-csr", "slots", "flat5", "wide5", "go16", "code16",
         "linear16", "near16", "side16", "bit17", "bit18", "byte24")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]
PRIMARY = """code16/slots code16/wide5 code16/go16 linear16/code16 near16/code16 near16/slots
    side16/near16 side16/slots side16/wide5 bit17/near16 bit18/near16 byte24/near16
    bit17/side16 bit18/side16 byte24/side16 byte24/bit18 byte24/slots side16/dense
    side16/ones-or-csr side16/csr near16/ones-or-csr near16/dense wide5/flat5 wide5/slots"""


def roster():
    for m in SIZES:
        for style in STYLES:
            yield f"code16-{m}-{style}", m, style, 732050003+m


@lru_cache(None)
def domain():
    table = theory.make_table(40)
    seen, corner = [], []
    for word in range(65536):
        j, i = divmod(word, 256)
        if min(i, j) >= 240:
            a, b, bias = theory.corner40(i, j)
        elif i//6 == j//6:
            a, b, bias = i, 247+j%6, theory.X
        else:
            a, b, bias = i, j, theory.Z if i > j else 0
        require(not table[a] & table[b] and not (table[a] | table[b]) & bias, "overlapping code")
        v = table[a] | table[b] | bias
        seen.append(v)
        if min(i, j) >= 240:
            corner.append(v)
    full = set(seen)
    old, ext = theory.reference(False), theory.reference(True)
    require(old <= ext <= full and len(full) == 65536, "code domain")
    require(Counter(map(int.bit_count, seen)) == dict(enumerate((1, 128, 8128, 24278, 24639, 8362))),
            "code weights")
    order = [6*t+r for t in range(40) for r in (0, 5, 4, 2, 1, 3)]
    order += [243, 241, 242, 244, 245, 240, 254, 246, 253, 255, 247, 252, 251, 249, 248, 250]
    far = {table[x] | table[y] | (theory.Z if i > j else 0)
           for i, x in enumerate(order) for j, y in enumerate(order) if abs(i-j) > 4}
    require(len(far) == 63252 and far <= ext, "fast neighborhood")
    pools = {"all": seen, "classic": sorted(old), "extended": sorted(ext),
             "pairs": [v for v in seen if v.bit_count() == 2],
             "five": [v for v in seen if v.bit_count() == 5],
             "special": sorted(full-ext), "corner": corner}
    return pools, full, (full-ext) | {theory.Z}, far


def columns(mask):
    while mask:
        x = mask & -mask
        yield x.bit_length()-1
        mask ^= x


def sample(m, style, seed):
    pools, full, _, _ = domain()
    rng = Random(seed)
    source = pools.get(style, pools["all"])
    rows = source.copy()
    rng.shuffle(rows)
    if len(rows) < m:
        rows.extend(rng.choices(source, k=m-len(rows)))
        rng.shuffle(rows)
    else:
        del rows[m:]
    if style == "ordered":
        pos = {v: i for i, v in enumerate(source)}
        rows.sort(key=pos.get)
    if style.startswith("noise") or style == "random":
        rng = Random(201*seed)
        replace = range(m)
        if style != "random":
            # All rows of weight <=2 are encodable. Draw replacement
            # positions uniformly among the remaining rows, without replacement.
            eligible = [j for j, v in enumerate(rows) if v.bit_count() > 2]
            replace = rng.sample(eligible, m//int(style[5:]))
        for j in replace:
            d = rows[j].bit_count()
            while True:
                v = sum(1 << i for i in rng.sample(range(128), d))
                if style == "random" or v not in full:
                    rows[j] = v
                    break
    perm = list(range(128))
    if style == "permuted":
        Random(31*seed).shuffle(perm)
        rows = [sum(1 << perm[i] for i in columns(v)) for v in rows]
    return rows, perm


def data(name, m, style, seed):
    rows, perm = sample(m, style, seed)
    return materialize(name, m, style, seed, rows, perm)


def materialize(name, m, style, seed, rows, perm):
    _, full, side, far = domain()
    left = bytearray(128*m)
    for i, v in enumerate(rows):
        for j in columns(v):
            left[128*i+j] = 1
    b = array("b", [0])*512
    original = array("b", Random(seed*13).randbytes(512))
    for i, j in enumerate(perm):
        b[4*j:4*j+4] = original[4*i:4*i+4]
    raw, inputs, answer = row_groups.raw_input(Problem(name, m, 128, 4, bytes(left), b))
    hist = Counter(map(int.bit_count, rows))
    patches = sum(v not in full for v in rows)
    if style.startswith("noise"):
        require(patches == m//int(style[5:]), "incorrect noise rate")
    flags = sum(v in side for v in rows)
    fast = sum(v in far for v in rows)
    info = dict(case=name, suite=style, m=m, k=128, n=4, seed=seed,
                nnz=sum(d*n for d, n in hist.items()), degree=max(hist), distinct=len(set(rows)),
                patches=patches, fixups=flags, fast=fast, inputs=inputs, answer=answer)
    info.update({"d"+str(d): hist[d] for d in range(6)})
    return raw, info


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for spec in roster():
        name, m, style, _ = spec
        raw, r = data(*spec)
        factor_inputs.check(raw, r)
        if style == "all":
            ref = r
        if style in ("ordered", "permuted", "noise64", "noise8", "random"):
            require(all(r["d"+str(i)] == ref["d"+str(i)] for i in range(6)), "changed weights")
        if style == "permuted":
            require(r["answer"] == ref["answer"], "column permutation")
        if style == "all" and m >= 65536:
            require(r["distinct"] == 65536, "full code range not covered")
        (row_match.FIXTURES/(name+".pmm1")).write_bytes(raw)
        yield r


def archive(write=False):
    records = row_compact.read(ROOT/"profiles.csv")
    require(len(records) == 48 and len({r["inputs"] for r in records}) == len(records), "code16 inputs")
    refs = {}
    for spec, r in zip(roster(), records, strict=True):
        name, m, style, seed = spec
        require(spec == (r["case"], int(r["m"]), r["suite"], int(r["seed"])), "code16 roster")
        if write:
            path = row_match.FIXTURES/(name+".pmm1")
            if not path.is_file():
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(data(*spec)[0])
            factor_inputs.check(path.read_bytes(), r)
        refs[name] = r
    return refs


def costs(r):
    m, z, d, f, p = (int(r[k]) for k in ("m", "nnz", "degree", "fixups", "patches"))
    base = {"dense": (128*m, 512), "csr": (4*z+4*m, 0), "ones-or-csr": (2*z+4*m, 0),
            "slots": (1+d*m, 1032 if d else 0), "flat5": (1+5*m, 516), "wide5": (1+5*m, 1032)}
    for method in NAMES[6:]:
        extra = {"side16": 4*f, "bit17": (m+7)//8, "bit18": (m+3)//4, "byte24": m}.get(method, 0)
        base[method] = (9+2*m+extra+9*p, 2080) if p <= m//4 else base["wide5"]
    return base


def cap(method, r):
    if method.removeprefix("setup-") == "dense":
        return 2048
    m = int(r["m"])
    estimate = (8*m*128+(64 << 10) if method.removeprefix("setup-") in NAMES[:3] else 64*m+(8 << 10))
    return max(1, min(2048, (24 << 20)//estimate))


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "code16 input set")
    for name, row in refs.items():
        wanted = costs(row)
        if setup:
            wanted = {"setup-"+m: cost for m, cost in wanted.items()}
        require(actual[name] == wanted, f"{name}: code16 plans {actual[name]} vs {wanted}")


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
        output(ROOT/"profiles.csv", generate(), args.check)
        print("verified", len(archive(True)), "code16 inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-code16", "row-code16-pack",
                                                         archive(), PAIRS), args.check)
