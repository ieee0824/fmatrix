"""Try a ten-pair palette with the same 64 by 256 direct windows."""
from itertools import combinations
from random import Random
import sys
import half


def run(seed, limit):
    rng = Random(seed)
    # Every five-set meets one of these four blocks twice.
    one = [[1, 8], [2, 16], [4, 32], [64, 128]]
    blocks = [[1, 8, 256], [2, 16, 512], [4, 32, 1024], [64, 128]]
    two = [[a|b for a, b in combinations(block, 2)] for block in blocks]
    if seed == 2:
        # All ten pairs twice across groups, but still only ten distinct pairs.
        a, b, c, d = two
        two = [a+[b[1], c[1]], b+[c[2], d[0]], c+[a[2], b[2]],
               d+[a[0], a[1], b[0], c[0]]]
    elif seed == 3:
        a, b, c, d = two
        two = [a+[b[1]], b+[c[1]], c+[a[1]], d+[a[0], b[0], c[0]]]
    elif seed > 3:
        # Other placements of the same ten edges. In each row the three
        # points of the owning clique are tried in a fresh order.
        for edges in two:
            rng.shuffle(edges)
        a, b, c, d = two
        two = [a+[b[1], c[1]], b+[c[2], d[0]], c+[a[2], b[2]],
               d+[a[0], a[1], b[0], c[0]]]
    sides = half.solve(4, one, two, None, rng, limit)
    if sides:
        half.finish(4, sides, one, two, None, rng)


if __name__ == "__main__":
    run(int(sys.argv[1]), int(sys.argv[2]) if len(sys.argv) > 2 else 2000)
