"""Check the R16 scalar vs 16-row ternary setup counts and R17 selector.

No timings, new frames or unobserved inputs. The default audit uses the
published development CSVs. --fixtures also replays the 26 saved frames.
"""

import argparse
import csv
from dataclasses import dataclass
from functools import lru_cache
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack


ROOT = Path(__file__).resolve().parents[1]
BOOK = ROOT / "results/row-order/book"
FRAMES = ROOT / "build/row-groups-inputs"
PAIRS = (("plain2", "tile2"), ("plain4", "tile4"),
         ("pdual2", "tdual2"), ("pdual4", "tdual4"))


def clear(n):
    """Aligned Go 1.27.5 ARM runtime.memclrNoHeapPointers, n positive."""
    assert n > 0
    if n < 4:
        return 9 + 4 * n
    if n < 32:
        return 17 + 4 * (n // 4 + n % 4)
    return 26 + 4 * (n // 32 + n % 32 // 4 + n % 4)


def program_skew(d):
    """Extra cost of an unaligned source in the frame's 4*d byte copy."""
    if not d:
        return 0
    if d <= 4:
        return 5 + 15 * d
    q, r = divmod(d-1, 4)
    return 13 + 13*q + 20*(r+1) - 5*(d//8 + d%8)


def base(m, d, slots, dual, t):
    """ARMv6 scalar minus tile, omitting all data-dependent events."""
    blocks, r = divmod(m, 16)
    q = blocks + bool(r)
    e = slots - 128
    row = 87 - 7*dual + 9*slots + 30*d
    tile = 170 + (16-dual)*slots + 24*d
    if e:
        row += 13 + clear(e)
        tile += 5 + clear(4*e)
    return (337 + 2*dual - 37*(t >= 65536)
            + m*row - q*tile - 4602*blocks
            - (121 + 1044*r)*bool(r) - (14 + 5*dual)*t)


def interval(m, d, slots, dual, t):
    """Enclose the reference difference without reading A or the program."""
    r = m % 16
    f = m-r
    delta = base(m, d, slots, dual, t)
    v = (m - 2*((m+15)//16))*d
    u = min(t, 128*r)
    l = max(0, t-128*f)
    tail = min(d*min(r, t), 128*r-u)
    full = min(d*min(f, t), max(0, 128*f-t))
    lo = delta + min(0, v) - (6+3*dual)*u - 3*tail
    hi = (delta + max(0, v) + 3*d*min(m, t) + 3*full
          + 13*(1-dual)*t - (9-3*dual)*l)
    return lo, hi


def quick(m, d, t):
    return m >= 128 and t <= m*(29+d)


def use_tile(m, d, slots, dual, t):
    """Match indexpanel.TritPreferTile. Does not replace input validation."""
    if not (1 <= m <= 4096 and 0 <= d <= 4096 and 0 <= t <= 128*m
            and 128 <= slots <= (256 if dual else 512)):
        return False
    return quick(m, d, t) or sum(interval(m, d, slots, dual, t)) > 0


@dataclass(frozen=True)
class Events:
    sub: int
    active: int
    hits: int
    neg: int
    tail_pos: int
    tail_neg: int


def difference(m, d, slots, dual, t, events):
    """Reference alignment. No selector call or per-ID wrapper differences."""
    e = events
    return (base(m, d, slots, dual, t)
            + (m - 2*((m+15)//16))*e.sub
            + 3*(e.active + e.hits) + 13*(1-dual)*e.neg
            - 6*e.tail_pos - 9*e.tail_neg)


def fields(filename):
    with (BOOK / filename).open(newline="") as f:
        return list(csv.DictReader(f))


@lru_cache(maxsize=26)
def frame(case, m, expected_hash):
    """Restrict all fixture reads to the corresponding development frames."""
    assert case.startswith("book-") and Path(case).name == case
    raw = (FRAMES / (case+".pmm1")).read_bytes()
    assert sha256(raw).hexdigest() == expected_hash
    a = raw[64:64+128*m]
    cols = [0]*128
    for i, value in enumerate(a):
        if value:
            assert value in (1, 255)
            cols[i%128] |= 1 << (i//128 + m*(value == 255))
    tail = a[128*(m-m%16):]
    offset = 576 + 128*m + ((16*m+31) & ~31)
    return tuple(cols), raw[offset:], tail.count(1), tail.count(255)


def replay(m, slots, dual, cols, program, tail_pos, tail_neg):
    """Independent whole-panel masks. No tile boundaries or index stream."""
    low = (1 << m)-1

    def flip(u):
        return ((u & low) << m) | (u >> m)

    v = list(cols) + [0]*(slots-128)
    live = set(range(128))
    active = minus = hits = 0
    for word, in iter_unpack("<I", program):
        x, y, z = word & 511, word >> 9 & 511, word >> 23
        sub = word >> 19 & 1
        assert not word & (1 << 18 | 7 << 20)
        if dual:
            assert not (x | z | sub) & 1
            x, y, z, sub = x >> 1, y >> 1, z >> 1, y & 1
        assert x != y and x in live and y in live and z < slots
        minus += sub
        active += v[x].bit_count()
        hit = v[x] & (flip(v[y]) if sub else v[y])
        hits += hit.bit_count()
        v[x] ^= hit
        v[y] ^= flip(hit) if sub else hit
        assert not v[z]
        v[z] = hit
        live.add(z)
    assert all(not (u & (u >> m)) for u in v)
    neg = sum((u >> m).bit_count() for u in v)
    t = sum(u.bit_count() for u in v)
    assert t + hits == sum(u.bit_count() for u in cols)
    return t, Events(minus, active, hits, neg, tail_pos, tail_neg)


@dataclass(frozen=True)
class Entry:
    method: str
    case: str
    args: tuple
    scalar: int
    tile: int
    penalty: int
    limits: tuple

    @property
    def selected(self):
        return self.tile if use_tile(*self.args) else self.scalar


def records(fixtures=False):
    cases = fields("cases.csv")
    assert len(cases) == len({r["case"] for r in cases}) == 26
    plans = {(r["case"], r["method"]): r for r in fields("plans.csv")}
    counts = {(r["case"], r["method"], r["phase"]): int(r["insns"])
              for r in fields("arm/counts.csv")}
    for scalar, tile in PAIRS:
        for r in cases:
            case, m = r["case"], int(r["m"])
            a, b = plans[case, scalar], plans[case, tile]
            assert all(a[k] == b[k] for k in a if k not in ("method", "offset"))
            assert counts[case, scalar, "full"] == counts[case, tile, "full"]
            assert a["left_sha"] and not int(a["hints_B"])
            d, s, dual, t = (int(a[k]) for k in ("updates", "slots", "dual", "terms"))
            assert 4*d + (2-dual)*m + 2*t == int(a["left_B"])
            args = (m, d, s, dual, t)
            x = counts[case, scalar, "setup"]
            y = counts[case, tile, "setup"]
            assert int(a["offset"]) % 4 == 0 and int(b["offset"]) % 2 == 0
            penalty = program_skew(d) if int(b["offset"]) % 4 else 0
            # Short-circuit branches for IDs 11, 12 in method4.PrepareBook.
            branch = {"pdual2": 5, "pdual4": 3}.get(scalar, 0)
            delta = x - y + penalty + branch
            lo, hi = interval(*args)
            assert lo <= delta <= hi, (case, scalar, lo, delta, hi)
            if quick(m, d, t):
                assert lo > 0
            if fixtures:
                cols, aux, p, n = frame(case, m, r["frame"])
                for plan in (a, b):
                    off = int(plan["offset"])
                    prog = aux[off:off+4*d]
                    assert sha256(prog).hexdigest() == plan["program_sha"]
                terms, events = replay(m, s, dual, cols, prog, p, n)
                assert terms == t == int(r["nnz"]) - events.hits
                assert difference(*args, events) == delta, (case, scalar)
            yield Entry(scalar, case, args, x, y, penalty, (lo, hi))


def example(m, d, dual, w, negative=False):
    """All rows have width w. Merge d disjoint pairs into their first slot."""
    assert 2*d <= w <= 128
    stride = 1+dual
    prog = b"".join(((stride*x) | ((stride*(x+1)) << 9) | ((stride*x) << 23))
                    .to_bytes(4, "little") for x in range(0, 2*d, 2))
    cols = [((1 << m)-1) << (m*negative)] * w + [0]*(128-w)
    tail = (m%16)*w
    t, events = replay(m, 128, dual, cols, prog, 0 if negative else tail,
                       tail if negative else 0)
    assert t == m*(w-d)
    args = (m, d, 128, dual, t)
    val = difference(*args, events)
    lo, hi = interval(*args)
    assert lo <= val <= hi
    return val


def checks():
    # Same program and metadata, opposite scalar vs tile winner.
    assert example(16, 1, False, 80) == -3803
    assert example(16, 1, False, 80, negative=True) == 12629
    assert use_tile(16, 1, 128, False, 1264)
    # The only command is 0+1 -> 0. One panel skips it, one always hits.
    args = (16, 1, 128, True, 728)
    for hit, expected in ((False, -17), (True, 79)):
        cols = [65535 if hit else 0]*2 + [65535]*(45-hit) + [255]
        cols += [0]*(128-len(cols))
        t, e = replay(16, 128, True, cols, (2 << 9).to_bytes(4, "little"), 0, 0)
        assert t == args[-1] and difference(*args, e) == expected
    assert use_tile(*args)
    assert not use_tile(16, 1, 128, True, 730)  # exact midpoint tie
    assert not use_tile(128, 1, 257, True, 0)
    assert not use_tile(0, 0, 128, False, 0)
    # Worst case over m in the declared domain at the dense endpoint.
    for dual, d in ((False, 61), (True, 90)):
        worst = min((interval(m, d, 128, dual, 128*m)[0], m)
                    for m in range(16, 4097))
        assert worst == (676 if dual else 657, 31)
    print("largest positive width with all +, disjoint merges, normalized count")
    print("d  split16 split31 dual16 dual31")
    for d in range(1, 13):
        limits = []
        for dual in (False, True):
            for m in (16, 31):
                scores = [example(m, d, dual, w) for w in range(2*d, 129)]
                assert all(x > y for x, y in zip(scores, scores[1:]))
                limits.append(2*d - 1 + sum(v > 0 for v in scores))
        print(d, *limits)


def report(entries):
    print("method pairs scalar tile selected virtual_min first_test bound_decides")
    groups = [(n, [e for e in entries if e.method == n]) for n, _ in PAIRS]
    groups += [("d=0", [e for e in entries if not e.args[1]]),
               ("d>0", [e for e in entries if e.args[1]]), ("all", entries)]
    for name, group in groups:
        picked = sum(e.selected for e in group)
        best = sum(min(e.scalar, e.tile) for e in group)
        fast = sum(quick(e.args[0], e.args[1], e.args[4]) for e in group)
        decided = sum(e.limits[0] > 0 or e.limits[1] < 0 for e in group)
        print(name, len(group), sum(e.scalar for e in group),
              sum(e.tile for e in group), picked, best, fast, decided)
    print("program skew:", sum(e.penalty != 0 for e in entries),
          "pairs,", sum(e.penalty for e in entries), "instructions")
    for e in entries:
        if e.limits[0] <= 0 <= e.limits[1]:
            print("uncertain:", e.method, e.case, e.limits,
                  "observed scalar-tile:", e.scalar-e.tile)
    assert len(entries) == 104
    assert min(e.args[1] for e in entries if e.args[1]) == 13
    assert sum(e.selected for e in entries) == 386305232
    assert all(e.selected == min(e.scalar, e.tile) for e in entries)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true",
                     help="replay the 26 local book frames, checking all 104 count differences")
    opt = cli.parse_args()
    report(list(records(opt.fixtures)))
    checks()
    if opt.fixtures:
        print("All 104 setup differences reproduced.")
