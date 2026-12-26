"""Compare bounded variants of 13-block certificates, then overlay directly."""
from itertools import permutations
from random import Random
import sys
import sparse, half, fuse
from thirteen import C13


def variant(index):
    one = C13['one']
    two = sparse.palette(1)
    a, b, c, d = two
    if 1 <= index <= 3:
        # Remove one repeated edge, leaving 12 x 11 mixed entries.
        d.pop(index)
    elif 4 <= index <= 9:
        # Move one repeated edge to another three-clique.
        k, jump = divmod(index-4, 2)
        two[(k+1+jump) % 3].append(d.pop(1+k))
    elif 10 <= index <= 11:
        two = sparse.palette(index-8)
    else:
        two = sparse.palette(index+7)
    rng = Random(index+1)
    s = half.solve(4, one, two, None, rng, 700)
    return dict(one=one, two=two, sides=s) if s else None


def intersections(w):
    rows = list(map(set, w["sides"]))
    return [[len(x & y) for x in rows] for y in rows]


def orders(first, second):
    ww = (first, second)
    overlap = list(map(intersections, ww))
    capacities = [[224-55*len(a)-11*len(b) for a, b in zip(w["one"], w["two"])]
                  for w in ww]
    # An occupied target must be able to hold the forced opposite triples.
    # For group q those include every triple appearing in neither of the
    # two forbidden source groups, plus 16 prefix entries from those groups.
    for p in permutations(range(4)):
        if p[0]:
            continue
        for q in permutations(range(4)):
            slack = []
            for i in range(4):
                slack.append(capacities[1][q[i]]-53-overlap[0][p[i]][p[(i-1)%4]])
                slack.append(capacities[0][p[i]]-53-overlap[1][q[(i+2)%4]][q[(i+3)%4]])
            if min(slack) >= 0:
                yield (min(slack), sum(slack), p, q)


def run(start, stop, attempts, limit):
    rng = Random(701)
    certs = {0: C13}
    print("baseline", intersections(C13), flush=True)
    for idx in [0]+list(range(start, stop+1)):
        if idx:
            w = variant(idx)
            if not w:
                print("no certificate", idx, flush=True)
                continue
            certs[idx] = w
            print("certificate", idx, intersections(w), flush=True)
        for uid, first in certs.items():
            second = certs[idx]
            options = sorted(orders(first, second), reverse=True)
            if not options:
                continue
            print("pair", uid, idx, "orders", len(options), flush=True)
            for _, _, p, q in options[:attempts]:
                x, dx = fuse.local(first, p, q, 0, rng, limit, second)
                y, dy = fuse.local(second, q, p, 1, rng, limit, first)
                print("overflow", p, q, dx, dy, flush=True)
                if x is None or y is None:
                    continue
                for _ in range(3):
                    both = [fuse.pack(first, x, rng), fuse.pack(second, y, rng)]
                    if all(both):
                        print("one", first["one"], "two", first["two"], second["two"])
                        return fuse.make((first, second), both)


if __name__ == "__main__":
    run(*(list(map(int, sys.argv[1:])) or [1, 6, 2, 200]))
