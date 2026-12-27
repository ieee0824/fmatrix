"""Exact count of correction distances for fixed three-table layouts.

Work on fragment counts, not on all C(n,16) physical rows. The marked
column t is its own one-element fragment whenever its transfer is used.
"""
from collections import Counter
from itertools import product
from math import comb, prod
import sys

from check_windows import cases


def frontier(request, allowed):
    options = set()
    for target in allowed:
        removed = sum(max(0, x - y) for x, y in zip(request, target))
        added = sum(max(0, y - x) for x, y in zip(request, target))
        options.add((removed, added))
    best = 999
    frontier = []
    for p, q in sorted(options):
        if q < best:
            frontier.append((p, q))
            best = q
    return tuple(frontier)


def histogram(s, normal, transfer, block, index, extended=False):
    marked = index == 0 and transfer is not None
    groups = sorted({j // s for j in block})
    sizes = [sum(j // s == i for j in block) for i in groups]
    low = [max(0, normal[g] + m - s) for g, m in zip(groups, sizes)]
    high = [min(normal[g], m) for g, m in zip(groups, sizes)]
    if marked:
        pos = groups.index(transfer // s)
        sizes[pos] -= 1
        sizes.append(1)

    def excess(x):
        count = list(x)
        if marked:
            extra = count.pop()
            count[pos] += extra
        return (sum(max(0, a - b) for a, b in zip(count, high)),
                sum(max(0, b - a) for a, b in zip(count, low)))

    def moved(x):
        return marked and x[-1] == 1 and max(excess(x)) == 1 and max(excess(x[:-1] + (0,))) <= 1

    vectors = list(product(*(range(m+1) for m in sizes)))
    if marked:
        keep = [x for x in vectors if max(excess(x)) <= 1 and not moved(x)]
        if extended:
            donor = [x[:-1] + (1,) for x in keep if not x[-1]]
        else:
            donor = [x for x in vectors if moved(x)]
    result = Counter()
    for x in vectors:
        u, v = excess(x)
        if marked:
            base = frontier(x, keep)
            extra = frontier(x, donor)
        else:
            base = ((max(u - 1, 0), max(v - 1, 0)),)
            extra = ((u, v),) if transfer is not None else ()
        weight = prod(comb(m, k) for m, k in zip(sizes, x))
        result[sum(x), base, extra] += weight
    assert sum(result.values()) == 1 << len(block)
    return result


def cost(donor, b, c):
    bp, bq = b[0]
    cp, cq = c[0]
    return min(max(ap + bp + cp, aq + bq + cq) for ap, aq in donor)


def check(name, width, normal, pivot, transfer, blocks, original, final, bits, extended=False):
    tables = [histogram(width, normal, transfer, block, i, extended) for i, block in enumerate(blocks)]
    counts = Counter()
    for (a, wa), (b, wb), (c, wc) in product(*(t.items() for t in tables)):
        if a[0] + b[0] + c[0] not in (15, 16):
            continue
        best = cost(a[1], b[1], c[1])
        if transfer is not None:
            best = min(best, cost(a[2], b[2], c[1]), cost(a[2], b[1], c[2]))
        counts[best] += wa * wb * wc
    total = comb(width * len(normal), 16)
    assert sum(counts.values()) == total
    clean = prod(comb(width, d) for d in normal)
    near = sum(prod(comb(width, d + (h == i) - (h == j)) for h, d in enumerate(normal))
               for i in range(len(normal)) for j in range(len(normal)) if i != j)
    assert counts[0] >= clean + near
    # For grid36 the generator rejects rows with both margins normal;
    # rejecting all rows with the horizontal margin normal gives upper
    # bounds on the fraction requiring patches and on the expected cost.
    far = total - clean
    print(name, "rows by correction distance", sorted(counts.items()))
    print("normal", clean, "one-exchange only", near, "denominator", far)
    print("far upper: fraction requiring >0, >1, >2",
          *(round(sum(v for k, v in counts.items() if k > t) / far, 8) for t in (0, 1, 2)),
          "mean", round(sum(k*v for k, v in counts.items()) / far, 8),
          "words per row, 1/32 far", round(sum(((k+1)//2)*v for k, v in counts.items())/far/32, 8),
          flush=True)


if __name__ == "__main__":
    for case in cases():
        check(*case, extended="--extended" in sys.argv[1:])
