"""Simulate two exact searches using the saved byte-projection cardinalities."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from itertools import combinations, product
from pathlib import Path

from armprobe.report import require


ROOT = Path(__file__).resolve().parents[1] / "results" / "row-order"
LIMIT = 256
OVER = LIMIT + 1
UNKNOWN, FIT, LARGE = range(3)


def bits(mask):
    while mask:
        bit = mask & -mask
        yield bit
        mask ^= bit


def search(n, small, batch):
    """Only orders, singles/pairs and requested *bits* are visible here.

    Yield (axis, targets) before learning the answers. Axis zero denotes
    one direct projection. Record a derivation edge for each implied mask.
    """
    full = (1 << n) - 1
    require(len(small) == 1+n+n*(n-1)//2 and
            all(0 <= x <= full and x.bit_count() <= 2 and
                1 <= q <= (OVER if x.bit_count() == 2 else LIMIT) for x, q in small.items()),
            "planner needs exactly the empty, single and pair supports")
    status = bytearray(full + 1)
    proof = []

    def mark(x, accepted):
        require(status[x] == UNKNOWN, "target already known")
        state = FIT if accepted else LARGE
        status[x] = state
        stack = [x]
        while stack:
            u = stack.pop()
            for bit in bits(u if accepted else full ^ u):
                v = u ^ bit
                if status[v] == UNKNOWN:
                    status[v] = state
                    proof.append((u, v))
                    stack.append(v)
                else:
                    require(status[v] == state, "inconsistent monotone answer")

    for x, q in small.items():
        if q <= LIMIT:
            status[x] = FIT
        else:
            mark(x, False)

    cols = list(bits(full))
    score = {i: sum(256*small[i | j]//small[j] for j in cols if i != j) for i in cols}
    cols.sort(key=lambda i: (-score[i], i))
    order = [0]
    for i in cols:
        order += [x | i for x in order]

    def children(axis):
        return tuple(axis | i for i in cols if not axis & i and status[axis | i] == UNKNOWN)

    def degree(axis):
        return len(children(axis))

    for y in order:
        if status[y] != UNKNOWN:
            continue
        if not batch:
            accepted, = yield 0, (y,)
            mark(y, accepted)
            if not accepted:
                continue
            for i in cols:
                z = y | i
                if status[z] == UNKNOWN:
                    accepted, = yield 0, (z,)
                    mark(z, accepted)
                if status[z] == FIT:
                    y = z
            continue

        # Every immediate subset is earlier in this order. Were any of
        # them too large, y itself would already be marked LARGE.
        axis = max((y ^ i for i in cols if y & i), key=degree)
        while targets := children(axis):
            require(status[axis] == FIT, "axis has no admissible dictionary")
            answers = yield axis, targets
            for z, accepted in zip(targets, answers, strict=True):
                mark(z, accepted)
            passed = [z for z in targets if status[z] == FIT]
            if not passed:
                break
            axis = max(passed, key=degree)
        require(status[y] != UNKNOWN, "batch missed its seed")
    require(UNKNOWN not in status, "unfinished frontier")
    return proof


def interact(n, small, batch, ask):
    engine = search(n, small, batch)
    answers = None
    while True:
        try:
            axis, targets = engine.send(answers)
        except StopIteration as end:
            return end.value
        answers = ask(axis, targets)


def byte_mask(x):
    return sum(255 << (8*(i.bit_length()-1)) for i in bits(x))


def measure(rows, axis, targets):
    """Small literal check. Retain masked words as representatives."""
    if not axis:
        x, = targets
        mask = byte_mask(x)
        seen = set()
        for row in rows:
            seen.add(row & mask)
            if len(seen) == OVER:
                break
        return {x: seen}

    # Each class needs only one common first row. Store other values of
    # each child separately, and stop extending it as soon as it fails.
    base = byte_mask(axis)
    masks = {x: byte_mask(x) for x in targets}
    first = {}
    extra = {x: set() for x in targets}
    for row in rows:
        key = row & base
        if key not in first:
            first[key] = row
            continue
        for x, mask in masks.items():
            if len(first) + len(extra[x]) <= LIMIT and (first[key] ^ row) & mask:
                extra[x].add(row & mask)
    for x, mask in masks.items():
        extra[x].update(row & mask for row in first.values())
    return extra


def simulate(n, small, batch, card, rows=None):
    """Check both the transcript and which representatives can be used."""
    trace = []
    known = dict(small)
    stats = Counter()
    reps = {}

    def ask(axis, targets):
        require(targets and (batch or (not axis and len(targets) == 1)), "bad request")
        if batch:
            require(axis.bit_count() >= 2 and all(x & axis == axis and
                    (x ^ axis).bit_count() == 1 for x in targets), "bad batch")
        if rows is not None:
            reps.update(measure(rows, axis, targets))
        answers = []
        for x in targets:
            require(x.bit_count() >= 3 and x not in known, "duplicate or low-order query")
            known[x] = card.get(x, OVER) if rows is None else min(OVER, len(reps[x]))
            answers.append(known[x] <= LIMIT)
        trace.append((axis, targets, tuple(answers)))
        stats["passes"] += 1
        stats["queries"] += len(targets)
        stats["passed"] += sum(answers)
        return tuple(answers)

    proof = interact(n, small, batch, ask)
    # A second run has no access to the oracle, to the set of admissible
    # masks, or even to the actual cardinality of a queried triple.
    records = iter(trace)

    def replay(axis, targets):
        a, t, answers = next(records)
        require((axis, targets) == (a, t), "request depends on unrevealed data")
        return answers

    require(interact(n, dict(small), batch, replay) == proof and next(records, None) is None,
            "transcript replay differs")
    # Only now consult the archive to simulate projection of a parent's
    # representatives. Never consult it to answer implied rejections.
    for u, v in proof:
        require(u in known and v not in known and (u ^ v).bit_count() == 1, "bad derivation")
        if known[u] <= LIMIT:
            require(v & u == v, "projection must remove one column")
            if rows is None:
                known[v] = card.get(v, OVER)
            else:
                mask = byte_mask(v)
                reps[v] = {row & mask for row in reps[u]}
                known[v] = len(reps[v])
            require(1 <= known[v] <= known[u], "invalid projected size")
            stats["derived"] += 1
            stats["short_rows"] += known[u]
        else:
            require(v & u == u, "rejection must add one column")
            known[v] = OVER
    require(len(known) == 1 << n and all(known[x] == card.get(x, OVER) for x in range(1 << n)),
            "incomplete cardinality recovery")
    return stats


def literal_check():
    # Two panels with the same single and pair counts, opposite answers
    # for columns (0, 1, 3), and enough wide keys to exercise projection.
    n = 6
    small = {x: 7**x.bit_count() for x in range(1 << n) if x.bit_count() <= 2}
    for t in (0, 1):
        rows = [int.from_bytes(bytes((x, y, z, (x+y+t*z) % 7, (x+2*y) % 7,
                                      (x+3*y) % 7)), "little")
                for x, y, z in product(range(7), repeat=3)]
        card = {}
        for x in range(1 << n):
            mask = byte_mask(x)
            card[x] = min(OVER, len({row & mask for row in rows}))
        require(card[0b1011] == (OVER if t else 49), "triple did not switch")
        for batch in (False, True):
            stats = simulate(n, small, batch, card, rows)
            require(stats["derived"] > 0, "literal projection not exercised")


def panels():
    # Ignore the saved triples and every other statistic of higher order.
    with (ROOT / "corpus128" / "cases.csv").open() as f:
        for r in DictReader(f):
            keep = [i for i, used in enumerate(map(int, r["active"].split())) if used] or [0]
            pos = {j: 1 << i for i, j in enumerate(keep)}
            small = {0: 1}
            for width, field in ((1, "single"), (2, "pair")):
                for group, q in zip(combinations(range(int(r["k"])//8), width),
                                    map(int, r[field].split()), strict=True):
                    if all(i in pos for i in group):
                        small[sum(pos[i] for i in group)] = q
            yield r["case"], int(r["m"]), len(keep), small


def check():
    literal_check()
    saved = defaultdict(dict)
    with (ROOT / "widekeys" / "keys.csv").open() as f:
        for r in DictReader(f):
            q = saved[r["case"]]
            x, v = int(r["mask"]), int(r["q"])
            require(x > 0 and x not in q and 1 <= v <= LIMIT, "invalid saved support")
            q[x] = v
    base = defaultdict(Counter)
    with (ROOT / "widekeys" / "census.csv").open() as f:
        for r in DictReader(f):
            b = base[r["case"]]
            if int(r["width"]) >= 3:
                b.update({k: int(r[k]) for k in ("measured", "possible", "reads")})

    totals = Counter()
    require(len(saved) == len(base) == 14, "unexpected corpus size")
    print("case baseline near_queries near_short batch_passes batch_queries batch_short")
    for name, m, n, small in panels():
        card = saved.pop(name)
        card[0] = 1
        require(max(card) < 1 << n, "mask exceeds panel width")
        b = base.pop(name)
        counts = [simulate(n, small, batch, card) for batch in (False, True)]
        for mode, st in zip(("near", "batch"), counts):
            require(st["passed"] + st["derived"] == b["possible"], "admission count")
            st["rows"] = m * st["passes"]
            st["target_rows"] = m * st["queries"]
            totals.update({mode + "_" + k: v for k, v in st.items()})
        totals.update(b)
        a, c = counts
        print(name, b["measured"], a["queries"], a["short_rows"],
              c["passes"], c["queries"], c["short_rows"])
    require(not saved and not base, "missing panel")
    expected = dict(measured=18574, possible=16850, reads=121119863,
                    near_queries=5556, near_passed=3364, near_derived=13486,
                    near_short_rows=2501966, near_rows=37371437,
                    batch_passes=2077, batch_queries=7260, batch_passed=5341,
                    batch_derived=11509, batch_short_rows=2051564,
                    batch_rows=13721449, batch_target_rows=47669777)
    for field, value in expected.items():
        print(field, totals[field])
        require(totals[field] == value, "unexpected total for " + field)


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check", required=True, action="store_true")
    cli.parse_args()
    check()
