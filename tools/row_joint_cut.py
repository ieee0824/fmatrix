"""Independent support enumeration for fixed disjoint column panels vs two shared lookups."""
from argparse import ArgumentParser
from itertools import combinations

from armprobe.report import require
from row_joint import ROOT, pieces
from row_order import output


def local(family, width):
    choices = {sum(1 << j for j in row[:8]) for row in pieces(family) if row[0] < width}
    counts = {w: set() for w in range(width+1)}
    for mask in range(1 << width):
        values = {mask & x for x in choices}
        counts[mask.bit_count()].add((len(values-{0}), 0 in values))
    return counts


def splits(n, parts, limit):
    if not n:
        yield (0,)*parts
        return
    if parts:
        for w in range((n+parts-1)//parts, min(limit, n)+1):
            for tail in splits(n-w, parts-1, w):
                yield (w,)+tail


def projected(family, count, width, slots, target):
    data = local(family, width)
    minimum = [min(x for x, _ in data[w]) for w in range(width+1)]
    require(minimum == target, "local projection sizes")
    # If any two components can be zero, every singleton projection
    # and the all-zero projection occur. Pairs occur without that premise.
    for size in slots:
        best, feasible, tried = None, [], 0
        for partition in splits(size, count, width):
            tried += 1
            zero = sum(all(can for _, can in data[w]) for w in partition)
            # At width 26 the allocation 2 x 13 leaves just one
            # unobserved block. It can hide the second, not both.
            require(zero >= 2 or partition == (2,)*13+(0,), "empty component")
            g = [minimum[x] for x in partition]
            score = int(zero >= 2)+sum(g)+sum(a*b for a, b in combinations(g, 2))
            if score <= 256:
                feasible.append(partition)
            if not best or score < best[0]:
                best = (score, partition)
        largest = slots[-1] == size
        if largest:
            require(not feasible, "possible large panel")
        if size == 25:
            require(set(feasible) == {(9, 9, 7)+(0,)*11, (9, 9)+(1,)*7+(0,)*5}, "25-column certificates")
        yield dict(family=family, local_width=width, projection=size, allocations=tried,
                   minimum=best[0], attains=" ".join(map(str, best[1])), fits=len(feasible))


def panels(family):
    if family == "drop1":
        for i in range(6):
            yield set(range(i*18, (i+1)*18)) | set(range(108+3*i, 111+3*i))
    else:
        groups = [set() for _ in range(7)]
        groups[0].update(range(7))
        for i in range(3):
            groups[i+4].add(i+7)
        for j in range(1, 12):
            start = 10*j
            if j <= 6:
                owner = (j+1)//2
                part = {0, 1, 5, 6}
                groups[owner].update(start+i for i in part)
                for group, off in zip((i for i in range(7) if i != owner), sorted(set(range(10))-part), strict=True):
                    groups[group].add(start+off)
            else:
                for i in range(4):
                    groups[i].add(start+i)
                for i in range(3):
                    groups[i+4].update([start+4+2*i, start+5+2*i])
        yield from groups


def certify():
    for family, n, k, cuts, target, fixed in (
            ("drop1", 14, 9, (24, 25, 26), [0, 1, 3, 4, 5, 6, 7, 8, 9, 9], [176]*6),
            ("drop2", 12, 10, (18, 19, 20), [0, 1, 3, 5, 7, 10, 12, 14, 17, 20, 20], [235]*4+[239]*3)):
        groups = list(panels(family))
        rows = [sum(1 << j for j in row) for row in pieces(family)]
        masks = [sum(1 << j for j in g) for g in groups]
        limit = (1 << (n*k))-1
        require(sum(masks) == limit and set.union(*groups) == set(range(n*k)), "missing or shared columns")
        extents = [len({mask & row for row in rows}) for mask in masks]
        require(extents == fixed, str(extents))
        halves = {sum(1 << j for j in row[i:i+8]) for row in pieces(family) for i in (0, 8)}
        encoded = [a | b for a, b in combinations(halves, 2) if not a & b]
        require(set(encoded) == set(rows) and len(encoded) == len(rows), "shared coverage")
        require(len(halves) == (126 if k == 9 else 240), "shared budget")
        for rep in projected(family, n, k, cuts, target):
            yield dict(**rep, panels=len(groups), fixed_entries=sum(extents), common_entries=len(halves),
                       common_reads=2, row_patterns=len(rows))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    output(ROOT/"projections.csv", certify(), args.check)
    print("checked projections of 26400 and 7371 distinct support patterns")
