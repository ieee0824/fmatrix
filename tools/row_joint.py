"""Shared two-lookup kernels on full supports, sampled inputs and matched relabelings."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from functools import lru_cache
from itertools import combinations
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
from row_joint_bound import ROOT
import row_compact
import row_groups
import row_match
from row_order import output
import row_recovery

NAMES = ("dense", "direct16", "quota5", "quota6", "local6", "circle", "match-one",
         "natural", "separate", "joint", "twobias", "holes", "scalar", "ring", "full", "limited")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 5 for b in NAMES[:i]]
STYLES = ("plain", "mixed", "rare", "eighth", "half")
SIZES = {"drop1": 7371, "drop2": 26400, "control": 26400}


def roster():
    for index, (family, size) in enumerate(SIZES.items()):
        for m in (259, 4099, size, 65539):
            variations = ("random", "library") if family == "control" else STYLES
            for style in variations:
                yield f"joint-{family}-{m}-{style}", family, style, m, 997000003+index*100000+m


def pieces(family):
    width = 9 if family == "drop1" else 10
    bins = []
    for j in range(128//width):
        choices = []
        for omit in combinations(range(width), width-8):
            if width == 10 and omit[0]//5 != omit[1]//5:
                continue
            choices.append(tuple(i+j*width for i in range(width) if i not in omit))
        bins.append(choices)
    return [a+b for left, right in combinations(bins, 2) for a in left for b in right]


def data(name, family, style, m, seed):
    rng = Random(seed)
    if family == "control":
        pool = [tuple(sorted(rng.sample(range(128), 16))) for _ in range(64 if style == "library" else m)]
        rows = [rng.choice(pool) for _ in range(m)] if style == "library" else pool
        changed = 0
    else:
        pool = pieces(family)
        require(len(pool) == len(set(pool)) == SIZES[family], "full support")
        rng.shuffle(pool)
        rows = pool[:m]
        if len(rows) < m:
            rows.extend(rng.choices(pool, k=m-len(rows)))
            rng.shuffle(rows)
        # Sample row numbers without replacement. This avoids synchronizing
        # the noise period with a detector's deterministic sample spacing.
        rate = dict(rare=64, eighth=8, half=2).get(style, 0)
        changed = m//rate if rate else 0
        for i in Random(17*seed).sample(range(m), changed):
            rows[i] = tuple(sorted(rng.sample(range(128), 16)))

    perm = list(range(128))
    if style not in ("plain", "random", "library"):
        Random(seed*31).shuffle(perm)
    rows = [tuple(sorted(perm[j] for j in row)) for row in rows]
    a = bytearray(m*128)
    for i, row in enumerate(rows):
        for v in row:
            a[128*i+v] = 1
    old = array("b", Random(seed*13).randbytes(512))
    b = array("b", [0])*512
    for i, j in enumerate(perm):
        b[4*j:4*j+4] = old[4*i:4*i+4]
    raw, inputs, answer = row_groups.raw_input(Problem(name, m, 128, 4, bytes(a), b))
    return raw, rows, dict(case=name, suite=family+"-"+style, family=family, style=style, m=m,
                           k=128, n=4, degree=16, seed=seed, replaced=changed, distinct=len(set(rows)),
                           inputs=inputs, answer=answer)


def partition(sample):
    # Compare all pairs of *column* supports and flood-fill components.
    columns = [bytearray((len(sample)+7)//8) for _ in range(128)]
    for i, row in enumerate(sample):
        for j in row:
            columns[j][i//8] |= 1 << (i % 8)
    signatures = [int.from_bytes(v, "little") for v in columns]
    totals = [v.bit_count() for v in signatures]
    neighbors = [set() for _ in columns]
    for i, j in combinations(range(128), 2):
        together = (signatures[i] & signatures[j]).bit_count()
        if together and 3*together >= max(totals[i], totals[j]):
            neighbors[i].add(j)
            neighbors[j].add(i)
    group = {}
    for v in range(128):
        if v in group:
            continue
        stack = [v]
        while stack:
            x = stack.pop()
            if x not in group:
                group[x] = v
                stack.extend(neighbors[x])
    return group


def prices(rows, limit=2048):
    m = len(rows)
    count = min(m, limit)
    sample = [rows[i*m//count] for i in range(count)]
    group = partition(sample)
    extent = Counter(group.values())

    @lru_cache(None)
    def halves(row):
        first, last = min(group[j] for j in row), max(group[j] for j in row)
        if first == last:
            return None
        x = tuple(j for j in row if group[j] == first)
        if len(x) == 8:
            y = tuple(j for j in row if group[j] == last)
            if len(y) == 8:
                return x, y
        return None

    out = {}
    counts = Counter(rows)

    def plan(label, natural=False, separate=False):
        parts = (lambda x: (x[:8], x[8:])) if natural else halves
        hist = [Counter() for _ in range(2 if separate else 1)]
        for row in sample:
            pair = parts(row)
            if pair:
                hist[0][pair[0]] += 1
                hist[-1][pair[1]] += 1
        books = [set(sorted(f, key=lambda x: (-f[x], x))[:256]) for f in hist]
        patches = sum(freq for row, freq in counts.items()
                      if (v := parts(row)) is None or v[0] not in books[0] or v[1] not in books[-1])
        entries = sum(map(len, books))
        literal = 2*len(books)+8*entries
        folded = 0
        for book in books:
            for g, size in Counter(group[x[0]] for x in book).items():
                w = extent[g]
                folded += 2+min(size*8, w+(w-8)*size)
        out.update({label+"_"+k: v for k, v in dict(entries=entries, errors=patches,
                    literal=literal, folded=literal if natural else folded).items()})

    if limit == 2048:
        plan("natural", natural=True)
        plan("separate", separate=True)
        plan("joint")
        out["groups"] = sum(v >= 8 for v in extent.values())
    else:
        plan("full" if limit > 2048 else "limited")
    halves.cache_clear()
    return out


def generate():
    row_match.FIXTURES.mkdir(exist_ok=True, parents=True)
    source = {}
    for spec in roster():
        raw, rows, info = data(*spec)
        factor_inputs.check(raw, info)
        (row_match.FIXTURES/(info["case"]+".pmm1")).write_bytes(raw)
        key = info["family"], info["m"]
        if info["style"] == "plain":
            source[key] = info["answer"]
        if info["style"] == "mixed":
            require(source[key] == info["answer"], "permutation changed product")
        info["spills"] = row_match.count(raw, len(rows))["spills"]
        for limit in (2048, 1 << 30, 512):
            info.update(prices(rows, limit))
        yield info


def archive(write=False):
    records = row_compact.read(ROOT/"profiles.csv")
    require(len(records) == len({r["inputs"] for r in records}) == 48, "joint roster")
    refs = {}
    for spec, r in zip(roster(), records, strict=True):
        require(spec == (r["case"], r["family"], r["style"], int(r["m"]), int(r["seed"])), "joint input")
        if write:
            path = row_match.FIXTURES/(r["case"]+".pmm1")
            if not path.is_file():
                path.parent.mkdir(exist_ok=True, parents=True)
                path.write_bytes(data(*spec)[0])
            factor_inputs.check(path.read_bytes(), r)
        refs[r["case"]] = r
    return refs


def costs(r):
    m = int(r["m"])
    base = {"dense": (128*m, 512), "direct16": (16*m, 0), "quota5": (12*m, 8*1107),
            "quota6": (12*m, 8*1575), "local6": (12*m, 8*1575), "circle": (12*m, 8*7232),
            "match-one": row_match.layout(m, int(r["spills"]))}
    for label in NAMES[7:]:
        key = "separate" if label == "twobias" else "joint" if label in ("holes", "scalar", "ring") else label
        entries, changes = (int(r[key+"_"+word]) for word in ("entries", "errors"))
        if changes > m//4 or not entries:
            base[label] = base["direct16"]
            continue
        meta = int(r[key+("_literal" if label in ("natural", "separate", "joint") else "_folded")])
        bits = 2*(entries-1).bit_length()-1 if label == "ring" else 16
        base[label] = 8+meta+(bits*m+7)//8+20*changes, 8*entries
    return base


def cap(method, r):
    m = int(r["m"])
    label = method.removeprefix("setup-")
    estimate = (3*m*128 if label == "dense" else m*16 if label == "direct16" else
                16*m+(128 << 10) if label in NAMES[2:7] else 64*m+(1 << 20))
    return max(1, min(2048, (24 << 20)//estimate))


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "joint input set")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: cost for m, cost in wanted.items()}
        require(actual[name] == wanted, f"{name}: joint plans {actual[name]} vs {wanted}")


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
        print("verified", len(archive(True)), "joint inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-joint", "row-joint-pack",
                                                         archive(), PAIRS), args.check)
