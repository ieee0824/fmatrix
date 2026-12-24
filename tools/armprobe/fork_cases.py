"""Reassign the final halfword and bill each changed row independently."""
from dataclasses import dataclass
import random

if __package__:
    from . import shared_cases as sc
else:
    import shared_cases as sc


CODES = tuple(sc.SHARED+j for j in range(3, 9))
FIELDS = ["replace_slot", "repeated"]
TOTALS = {"fork_tail": 16, "fork_crossing": 12, "fork_random": 10, "fork_edge": 8, "fork_public": 16}
SUITES = tuple(TOTALS)


@dataclass(frozen=True)
class Choice:
    counts: sc.bc.PairCounts
    slot: int = 0
    repeated: int = 0


def config_name(c):
    return ("count-" if c < CODES[3] else "charge-")+sc.ORDERS[(c-sc.SHARED) % 3]


def oracle(rows, code):
    order = sc.ORDERS[(code-sc.SHARED) % 3]
    pairs = sc.pairing(rows, order)
    base = sc.reference(rows, order)
    if len(pairs) < 2 or pairs[-1][1] != -1:
        return Choice(base)
    table = {j: q for q, pair in enumerate(pairs) for j in pair if j >= 0}
    lengths = [len({table[j] for j in row}) for row in rows]
    if sum(lengths) == sum((len(row)+1)//2 for row in rows):
        return Choice(base)
    # Encode for every column the set of rows it appears in.
    cols = {j: 0 for j in table}
    for i, row in enumerate(rows):
        for j in row:
            cols[j] |= 1 << i
    u = pairs[-1][0]
    price = (lambda n: n) if code < CODES[3] else (lambda n: (n//8)*35+(n % 8)*7)
    best = (sum(map(price, lengths)), sum(lengths))
    changed = lengths
    slot = repeated = 0
    for t, (a, b) in enumerate(pairs[:-1]):
        for first, center, last in ((b, a, u), (a, b, u), (a, u, b)):
            old1, old2 = cols[a] | cols[b], cols[u]
            new1 = cols[first] | (cols[center] & ~cols[last])
            new2 = cols[last]
            # Count two records if both leaves are occupied, one if
            # either leaf or only the center is occupied.
            dec = old1 & old2 & ~(new1 & new2)
            inc = new1 & new2 & ~(old1 & old2)
            if inc.bit_count() > dec.bit_count() or inc == dec == 0:
                continue
            trial = lengths.copy()
            for bits, delta in ((inc, 1), (dec, -1)):
                while bits:
                    bit = bits & -bits
                    trial[bit.bit_length()-1] += delta
                    bits ^= bit
            score = sum(map(price, trial)), sum(trial)
            if score < best:
                best, changed, slot, repeated = score, trial, t+1, center+1
    n = sc.bc.PairCounts(0, sum(changed), len(changed), sum(bool(v) for v in changed),
                         sum(v//8 for v in changed), sum(v % 8 for v in changed))
    return Choice(n, slot, repeated)


def configuration(c, meta, shapes, arena):
    if c not in CODES:
        conf, expected = sc.configuration(c, meta, shapes, arena)
        return dict(conf, replace_slot=0, repeated=0), expected
    f = shapes[meta["case"], c]
    original = sc.SHARED+(c-sc.SHARED) % 3
    conf, size = sc.configuration(original, meta, {(meta["case"], original): f.counts}, arena)
    conf.update(layout=config_name(c), replace_slot=f.slot, repeated=f.repeated)
    return conf, (*size[:3], f.slot, f.repeated-1 if f.slot else 0xffffffff, arena)


def crossing(k, n, name, m=128):
    rnd = random.Random(88031+k+n)
    data = []
    for i in range(m):
        # Every row touches all other columns. Rows of types (u,a)
        # and (u,b) permit two different reassignment choices.
        row = [rnd.randint(-7, 7) or -8 for _ in range(k)]
        row[int(i < n)] = 0
        data.extend(row)
    return sc.lc.Problem(name, m, k, data, [rnd.randrange(-128, 128) for _ in range(k)])


def problems(suite):
    if suite == "fork_tail":
        for d in range(2, 18):
            yield crossing(2*d-1, 64, f"tail-{d:02}")
    elif suite == "fork_crossing":
        for k in (3, 9, 17, 31, 63, 95):
            p = crossing(k, 93, f"cross-{k:02}")
            yield p
            yield sc.permuted(p)
    elif suite == "fork_random":
        for k in (15, 31, 63, 95, 127):
            for n in (k//4, k//2):
                p = sc.synthetic("random", n, 197, k)
                p.name = f"random-{k:03}-{n:03}"
                yield p
    elif suite == "fork_edge":
        for k in (1, 2, 4, 7, 8, 32767, 32768):
            if k < 3:
                yield sc.lc.full(5, k)
            else:
                yield crossing(k, 2, f"edge-{k:05}", 5)
        yield sc.lc.Problem("all-zero", 7, 3, [0]*21, [-128]*3)
    elif suite == "fork_public":
        for p in sc.lc.problems("images"):
            active = sorted(set().union(*sc.support(p)))
            for size in sorted({15, min(len(active) | 1, 63), len(active)-1}):
                if size > len(active):
                    continue
                keep = active[:size]
                a = [p.left[i+j] for i in range(0, len(p.left), p.k) for j in keep]
                q = sc.lc.Problem(f"{p.name}-cut-{size}", p.m, size, a, [p.right[j] for j in keep])
                yield q
                yield sc.permuted(q)
    else:
        raise ValueError(suite)


def series(suite):
    return sc.collect(suite, problems(suite), TOTALS[suite], CODES, oracle)
