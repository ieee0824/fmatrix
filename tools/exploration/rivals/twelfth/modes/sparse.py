"""Try 13 or fewer physical mixed pair groups retaining 10 .. 13 distinct pairs."""
from random import Random
import sys
import half
from witness import W4


def palette(v):
    a, b, c, d = [9, 257, 264], [18, 514, 528], [36, 1028, 1056], [192]
    # The active points are (0,3), (1,4), (2,5), (6,7).
    if v <= 3:
        k = v-1
        return [a, b, c, d+[a[k], b[k], c[k]]]
    if v <= 6:
        pairs = [list(x) for x in W4['two']]
        skip = {4: [257, 258], 5: [3, 6], 6: [257, 6]}[v]
        return [[z for z in x if z not in skip] for x in pairs]
    rng = Random(v)
    for x in (a, b, c):
        rng.shuffle(x)
    return [a, b, c, d+[a[0], b[0], c[0]]]


def run(v, lim):
    one = W4['one']
    two = palette(v)
    rng = Random(1)
    s = half.solve(4, one, two, None, rng, lim)
    if s:
        half.finish(4, s, one, two, None, rng)


if __name__ == "__main__":
    run(int(sys.argv[1]), int(sys.argv[2]) if len(sys.argv) > 2 else 1200)
