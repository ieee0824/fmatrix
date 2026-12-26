"""Rebuild the mask-specific dense ranks and price alternative masks exactly."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from struct import unpack_from

from armprobe.report import require
import factor_inputs
import row_intervals as ri
import row_match
from row_order import output

ROOT = ri.ROOT/"shapes"
NAMES = (*ri.NAMES, "shape4")
PAIRS = [("shape4", b) for b in ri.NAMES]


def check_plans(refs, actual):
    ri.check(refs, actual, NAMES)


class Pack:
    NAMES = (*ri.Pack.NAMES, "setup-shape4")
    PAIRS = [("setup-shape4", b) for b in ri.Pack.NAMES]

    @staticmethod
    def check_plans(refs, actual):
        ri.check(refs, actual, Pack.NAMES)


def greedy(xs):
    todo = set(xs)
    while todo:
        x = min(todo)
        mask = sum(1 << j for j in range(4) if x+j in todo)
        todo.difference_update(range(x, x+4))
        yield x, mask


def loop_cost(s):
    # A64 assembly loop only. One amortized loop-control instruction,
    # ignoring initial dispatch, odd counts and an optional d=57 suffix.
    return 10 if s <= 3 else 11 if s == 15 else 12


def optimum(xs, count_first):
    occupied = sum(1 << i for i in xs)
    states = {0: (0, 0)}
    for i in range(128):
        nxt = {}
        for done, (a, b) in states.items():
            if done & 1 or not (occupied >> i) & 1:
                options = (0,)
            else:
                # Any subset of the next three still unused starts,
                # including a choice that crosses a later descriptor.
                live = occupied >> i & 14 & ~done
                options = [mask for mask in range(1, 16, 2) if mask & 14 & ~live == 0]
            for mask in options:
                k = (done | mask) >> 1
                x, y = (1, loop_cost(mask)) if mask else (0, 0)
                if not count_first:
                    x, y = y, x
                candidate = (a+x, b+y)
                if k not in nxt or candidate < nxt[k]:
                    nxt[k] = candidate
        states = nxt
    return states[0]


def audit(ref, r):
    name, m, h = r["case"], int(r["m"]), int(r["last"])
    raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
    factor_inputs.check(raw, ref)
    rhs = unpack_from("<512b", raw, 64+m*128)
    want = unpack_from(f"<{4*m}i", raw, 64+m*128+512)
    rows = list(ri.selected(raw, m))
    used = defaultdict(set)
    for row in rows:
        for d, x in row:
            if d < 57:
                used[d].add(x)
    u, k = int(r["U"]), int(r["Kmin"])
    regions = 1+int(u > 2048)+int(u > 4096)
    shapes, counts = [], Counter()
    greedy_cost = minimum_cost = tied_cost = minimum_k = 0
    for d, xs in used.items():
        region = min(regions-1, int(d > 16)+int(d > 32))
        items = list(greedy(xs))
        cost = sum(loop_cost(mask) for x, mask in items)
        steps, tied = optimum(xs, True)
        best, bigger = optimum(xs, False)
        require(steps == len(items) <= bigger and best <= tied <= cost, "DP order")
        greedy_cost += cost
        tied_cost += tied
        minimum_cost += best
        minimum_k += bigger
        for x, mask in items:
            shapes.append((region, mask, d, x))
            counts[mask >> 1] += 1
    ranks, table = {}, []

    def push(d, x):
        require((d, x) not in ranks, "repeated store")
        ranks[d, x] = len(table)
        table.append(tuple(rhs[4*x+j]+rhs[4*((x+d)%128)+j] for j in range(4)))

    for region, mask, d, x in sorted(shapes):
        y = (d+x) % 128
        desc = (y << 8) | x
        require((desc >> 8)-(desc & 255) in (d, d-128), "descriptor")
        for t in range(4):
            if mask >> t & 1:
                push(d, x+t)
    require(len(table) == u and len(shapes) == k, "two minima")
    if h:
        for x in range(0, 128, 2):
            push(57, x)
    for i, row in enumerate(rows):
        ids = [ranks[e] for e in row]
        require(ids[0] < 2048 and max(ids[2:]) < 4096 and ids[1] < 8192, "field width")
        require(tuple(map(sum, zip(*(table[t] for t in ids)))) == want[4*i:4*i+4], "product")
    left, work = ri.sizes(ref, r)["shape4"]
    require(work == 8*len(table) and left == 12*m+2*k+16*regions+1, "bytes")
    return dict(case=name, m=m, inputs=r["inputs"], U=u, K=k, last=h, regions=regions,
                **{"mask"+str(j): counts[j] for j in range(8)},
                left_B=left, work_B=work, total_B=left+work, arm_inner=7*(u+k),
                a64_est=greedy_cost, a64_tied=tied_cost, a64_min=minimum_cost, K_min_cost=minimum_k)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    refs, _ = ri.records(True)
    rows = [audit(refs[key], r) for key, r in ri.ledger().items()]
    output(ROOT/"plans.csv", rows, args.check)
    print(len(rows), "plans", sum(r["m"] for r in rows), "rows", sum(r["K"] for r in rows), "descriptors",
          sum(r["U"] for r in rows), "live pairs")
