"""Model transposed 32-byte scans and deterministic selection from raw binary rows."""
import argparse
import csv
from fractions import Fraction
from functools import lru_cache
from hashlib import sha256
from itertools import combinations, product
from pathlib import Path
from random import Random
from statistics import median
from struct import Struct


ROOT = Path(__file__).resolve().parents[1]
BASE = ROOT / "results/row-order/opening"
FIXTURES = ROOT / "build/row-groups-inputs"
INPUT = Struct("<8I")
RIGHT = Struct("<4b")
OUTPUT = Struct("<4i")
SAMPLES = 16
SELECT = 4 + SAMPLES*(8+8*5+3) + 6
# Reference constants are the pinned guest counts. The candidate replaces
# ADD #12 by the transpose body in the note, leaving wrapper costs fixed.
TRANSPOSE = 2 + 4*(8*5+3) + 1
FIXED = 289 - 1 + TRANSPOSE


def require(ok, message):
    if not ok:
        raise ValueError(message)


def table(b):
    require(len(b) == 512, "right shape")
    result = [None]*128
    for base in range(0, 128, 32):
        for j in range(8):
            for u in range(4):
                target = base + 31 - (8*u+j)
                result[target] = RIGHT.unpack_from(b, 4*(base+4*j+u))
    require(all(x is not None for x in result), "missing entry")
    return result


def multiply(a, b):
    """Simulate each CLZ-indexed lookup. Lane totals use Python integers."""
    require(len(a) and len(a) % 128 == 0, "left shape")
    t = table(b)
    out = bytearray()
    degrees = []
    check = 0
    for pos in range(0, len(a), 128):
        v0 = v1 = v2 = v3 = hits = 0
        for base in range(0, 128, 32):
            x = 0
            for j, w in enumerate(INPUT.unpack_from(a, pos+base)):
                check |= w
                x |= w << j
            x &= 0xffffffff
            while x:
                idx = 32 - x.bit_length()
                x &= ~(0x80000000 >> idx)
                b0, b1, b2, b3 = t[base+idx]
                v0 += b0
                v1 += b1
                v2 += b2
                v3 += b3
                hits += 1
        out.extend(OUTPUT.pack(v0, v1, v2, v3))
        degrees.append(hits)
    require(check & 0xfefefefe == 0, "nonbinary")
    return bytes(out), degrees


def strata(m, q):
    require(1 <= q <= m, "sample count")
    for j in range(q):
        lo, hi = j*m//q, (j+1)*m//q
        yield hi-1-(hi-lo)//2, hi-lo


def estimate(d, q):
    return sum(d[i]*width for i, width in strata(len(d), q))


def radius(m, q):
    return (m-q+2*q-1)//(2*q)


def variation(d):
    return sum(abs(x-y) for x, y in zip(d, d[1:]))


def spread(m, n, h):
    """At most h-1 unobserved entries on each end, 2h-1 in each gap."""
    require(n <= m <= 2*h*n-1, "capacity")
    spare = m-n
    nodes = []
    for i in range(n):
        gap = min(spare, 2*h-1 if i else h-1)
        nodes.append((nodes[-1]+1 if nodes else 0)+gap)
        spare -= gap
    require(m-1-nodes[-1] == spare < h, "right gap")
    return nodes


def twice(d, nodes):
    total = 2*(sum(d[i] for i in nodes) + nodes[0]*d[nodes[0]] +
               (len(d)-1-nodes[-1])*d[nodes[-1]])
    for i, j in zip(nodes, nodes[1:]):
        total += (j-i-1)*(d[i]+d[j])
    return total


def adaptive(d, q):
    """For m <= 2*h*(q-1)-1, one extra query resolves integer rounding."""
    h = radius(len(d), q)
    nodes = spread(len(d), q-1, h)
    t = twice(d, nodes)
    if t & 1:
        # An odd half-sum requires an odd gap with unequal endpoint values.
        for i, j in zip(nodes, nodes[1:]):
            if (j-i-1)*(d[i]+d[j]) & 1:
                nodes = sorted(nodes+[(i+j)//2])
                t = twice(d, nodes)
                break
        require(len(nodes) == q and len(set(nodes)) == q, "adaptive query")
    return t//2


def check_adaptive():
    cases = 0
    for m in range(2, 65):
        for q in range(1, m):
            h = radius(m, q)
            can_refine = m <= 2*h*(q-1)-1
            if m < 2*h*q:
                nodes = spread(m, q, h)
                require(all(abs(twice([1]*z+[0]*(m-z), nodes)-2*z) <= 2*h-1
                            for z in range(m+1)), "real estimate")
            if can_refine:
                data = ([1]*z+[0]*(m-z) for z in range(m+1))
                if m <= 8:
                    data = product((0, 1, 128), repeat=m)
                for d in data:
                    require(2*abs(adaptive(d, q)-sum(d)) <= (2*h-1)*variation(d),
                            ("adaptive rounding", d, q))
                    cases += 1
    print("checked adaptive estimates", cases)


def step_tree(m, h):
    """Minimum probes on step inputs with gap limits from the lower bound.

    A fixed side is constant. The active side can still contain the jump.
    Its end flags tell whether the left or right edge touches a sentinel.
    """
    def fixed(n, edge):
        cap = h-1 if edge else 2*h-1
        return max(0, (n-cap+2*h-1)//(2*h))

    @lru_cache(None)
    def active(n, left, right):
        if not (left and right) and n <= (h-1 if left or right else 2*h-2):
            return 0
        return 1+min(max(active(i, left, False)+fixed(n-i-1, right),
                         fixed(i, left)+active(n-i-1, False, right))
                     for i in range(n))
    return active(m, True, True)


def four_rows(k):
    """Exact minimax on a subset of inputs, allowing nonlinear decisions."""
    alphabet = {0, 1, k}

    @lru_cache(None)
    def solve(known):
        unseen = [i for i, x in enumerate(known) if x < 0]
        def read(i, x):
            return known[:i]+(x,)+known[i+1:]
        if len(unseen) == 1:
            # Translate away the known sum. A constant sequence forces an
            # exact answer. All guesses are integer, inside the data range.
            options = [(x, variation(read(unseen[0], x))) for x in alphabet]
            return min(max(Fraction(abs(y-x), v) for x, v in options if v)
                       for y in range(k+1) if all(v or x == y for x, v in options))
        return min(max(solve(read(i, x)) for x in alphabet) for i in unseen)
    return solve((-1,)*4)


def check_lower():
    trials = 0
    for h in range(1, 13):
        def capacity(n):
            return max((2*h-1)*n, 2*h*(n-1)-1)

        for m in range(1, 65):
            q = step_tree(m, h)
            # Either all interior gaps have extra slack or the final probe
            # may be saved to refine one gap. Check both sides of the bound.
            require(capacity(q-1) < m <= capacity(q), ("decision tree", m, h, q))
            trials += 1
    for k in (1, 2, 3, 4, 7, 16, 128):
        require(four_rows(k) == Fraction(k, k+1), ("four-row adversary", k))
    print("checked step decision trees", trials, "and four-row minimax on 7 alphabets")


def trans(m, z):
    return FIXED + 87*m + 6*z


def stream(m):
    return 4782 + 251*m


def price(m, z, est):
    choice = "T" if trans(m, est) < stream(m) else "L"
    old = 289 + 164*m + 7*z
    t, l, wide = trans(m, z), stream(m), 26253+171*m
    cost = SELECT + (t if choice == "T" else l)
    best = min(t, l)
    require(0 <= cost-SELECT-best <= 6*abs(est-z), "selection regret")
    return dict(sparse=old, stream4=l, stream8=wide, transpose=t, chosen=cost,
                best=best, mode=choice, miss=cost-SELECT != best)


def check_gap_bound():
    # Group all step functions by their observations. Each bucket admits
    # any integer prediction. The two constant buckets must be exact there.
    nodes = 0
    for m in range(1, 14):
        for q in range(1, m+1):
            best = m
            for sample in combinations(range(m), q):
                buckets = [[] for _ in range(q+1)]
                for z in range(m+1):
                    buckets[sum(i < z for i in sample)].append(z)
                lower = max(max(buckets[0]), m-min(buckets[-1]),
                            *(len(b)//2 for b in buckets[1:-1]))
                best = min(best, lower)
                nodes += 1
            require(best == radius(m, q), ("lower bound", m, q))
    for m in range(1, 65):
        for q in range(1, m+1):
            weights = list(strata(m, q))
            require(sum(w for _, w in weights) == m, "constant sequence")
            errors = [abs(sum(w for i, w in weights if i < z)-z) for z in range(m+1)]
            require(max(errors) == radius(m, q), ("upper bound", m, q))
    trials = 0
    for m in range(1, 9):
        for d in product(range(3), repeat=m):
            z, v = sum(d), variation(d)
            for q in range(1, m+1):
                require(abs(estimate(d, q)-z) <= radius(m, q)*v, "variation")
                trials += 1
    print("checked point sets", nodes, "and ternary sequence/width pairs", trials)


def check_products():
    rng = Random(202612280626)
    b = bytes(x for j in range(128) for x in (128, 127, j, rng.randrange(256)))
    lines = [bytes(128), bytes([1])*128]
    lines.extend(bytes([0])*i + b"\1" + bytes(127-i) for i in range(128))
    lines.extend(bytes(rng.randrange(2) for _ in range(128)) for _ in range(256))
    expected = bytearray()
    for a in lines:
        expected.extend(OUTPUT.pack(*(sum(c*bval[k] for c, bval in zip(a, RIGHT.iter_unpack(b)))
                                      for k in range(4))))
    values, degrees = multiply(b"".join(lines), b)
    require(values == expected and degrees == list(map(sum, lines)), "dense reference")
    # High invalid bits can be lost by shifting or covered by a valid neighbour.
    for i in range(128):
        for bit in range(1, 8):
            a = bytearray([1])*128
            a[i] |= 1 << bit
            try:
                multiply(a, b)
            except ValueError as err:
                if str(err) != "nonbinary":
                    raise
            else:
                raise ValueError(("accepted bad byte", i, bit))
    print("checked synthetic rows", len(lines), "and invalid bits", 128*7)


def attach(r):
    source = (FIXTURES / (r["case"]+".pmm1")).read_bytes()
    end = 64 + 128*int(r["m"])
    a, b, answer = source[64:end], source[end:end+512], source[end+512:end+512+16*int(r["m"])]
    require(sha256(a+b).hexdigest() == r["inputs"], "input digest")
    require(sha256(answer).hexdigest() == r["answer"], "output digest")
    result, d = multiply(a, b)
    require(result == answer and sum(d) == int(r["nnz"]), ("incorrect", r["case"]))
    sample = sum(width*sum(a[128*i:128*i+128]) for i, width in strata(len(d), SAMPLES))
    require(estimate(d, SAMPLES) == sample, "sampled degree")
    require(abs(sample-sum(d)) <= radius(len(d), SAMPLES)*variation(d), "sample bound")
    return sample


def corpus(fixtures):
    with (BASE/"cases.csv").open() as f:
        data = list(csv.DictReader(f))
    require(len(data) == 27 and sum(r["band"] == "public" for r in data) == 14, "case count")
    with (BASE/"arm/counts.csv").open() as f:
        counts = {(r["case"], r["method"], r["phase"]): int(r["insns"]) for r in csv.DictReader(f)}
    pairs = [("transpose", x) for x in ("sparse", "stream4", "stream8")]
    if fixtures:
        pairs += [("chosen", x) for x in ("sparse", "stream4", "stream8", "best")]
    totals = {}
    for r in data:
        m, z = int(r["m"]), int(r["nnz"])
        sample = attach(r) if fixtures else None
        # Without fixtures the chosen route is unavailable. Only use
        # fields independent of the hypothetical estimate in that case.
        values = price(m, z, sample if fixtures else 0)
        for label in ("sparse", "stream4", "stream8"):
            actual = sum(counts[r["case"], label, phase] for phase in ("setup", "full"))
            require(values[label] == actual, ("baseline", r["case"], label))
        if not fixtures:
            for key in ("chosen", "mode", "miss"):
                del values[key]
        totals[r["case"]] = values
        if fixtures:
            print(f'{r["case"]:23} {z:7} {sample:7} {values["mode"]} '
                  f'{values["chosen"]:8} {values["best"]:8} {int(values["miss"])}')
    for band in ("public", "all"):
        rows = [totals[r["case"]] for r in data if band == "all" or r["band"] == band]
        if fixtures:
            print(band, "T", sum(x["mode"] == "T" for x in rows), "wrong", sum(x["miss"] for x in rows))
        for a, b in pairs:
            ratios = [v[b]/v[a] for v in rows]
            print(band, a, b, sum(x > 1 for x in ratios), f'{median(ratios):.6f}',
                  f'{min(ratios):.6f}', f'{max(ratios):.6f}')
    if fixtures:
        print("verified scalar outputs", 4*sum(int(r["m"]) for r in data))


def counterexample():
    m = 1024
    d = [128]*m
    for i, _ in strata(m, SAMPLES):
        d[i] = 0
    p = price(m, sum(d), estimate(d, SAMPLES))
    require(p["miss"] and p["mode"] == "T", "adversarial rows")
    print("counterexample", m, sum(d), p["chosen"], p["best"])


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="also verify every local input and output")
    args = cli.parse_args()
    check_products()
    check_gap_bound()
    check_adaptive()
    check_lower()
    counterexample()
    corpus(args.fixtures)
