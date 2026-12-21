"""Exact dictionary sizes for the on-device repeated-row fixture.

No division in floating point, no reference to encoder output. A row
multiplied by two has integer coordinates. Normalize by the largest
power of two common to all nonzero magnitudes and fix the first sign.
Two rows share a scaled ID exactly when these primitive rows coincide.
"""
from functools import lru_cache


def stream(seed):
    x = seed
    while True:
        x ^= (x << 13) & 0xffffffff
        x ^= x >> 17
        x ^= (x << 5) & 0xffffffff
        yield x


def primitive(row):
    divisor = min(abs(x) & -abs(x) for x in row if x)
    if next(x for x in row if x) < 0:
        divisor *= -1
    return tuple(x//divisor for x in row)


@lru_cache(maxsize=256)
def representatives(n, vocab, span, seed):
    rng = stream(seed)
    groups = []
    for start in range(0, n, span):
        width = min(n-start, span)
        patterns = []
        for _ in range(vocab):
            words = (next(rng) for _ in range(width))
            patterns.append(tuple(((x & 15)+1) * (1 if x & 16 else -1) for x in words))
        observed = set()
        for _ in range(n):
            x = next(rng)
            scale = (1 << ((x >> 16) & 3)) * (-1 if x >> 31 else 1)
            observed.add((x % vocab, scale))
        exact = {tuple(v*scale for v in patterns[i]) for i, scale in observed}
        scaled = {primitive(row) for row in exact}
        groups.append((width, len(exact), len(scaled)))
    return tuple(groups)


@lru_cache(maxsize=1024)
def layout(n, name, vocab=8, span=64, seed=271):
    if name not in ("fused", "literal-fused", "row16", "literal-row16"):
        raise ValueError("unknown dictionary method")
    index = 1 if name.startswith("literal") else 2
    blocks = []
    for info in representatives(n, vocab, span, seed):
        width, rank = info[0], info[index]
        if not blocks or blocks[-1][0] == 16 or blocks[-1][1]+rank > 128:
            blocks.append([0, 0, 0])
        layer = blocks[-1]
        layer[0] += 1
        layer[1] += rank
        layer[2] += width*rank
    size = 0
    for groups, rows, entries in blocks:
        size += 4*entries
        if name.endswith("row16"):
            size += 4*(1 + groups + (n*groups+1)//2)
        else:
            size += 4*(n+2)*groups
    segments = 1 + len(blocks)*((n+255)//256) if n >= 1024 else 1
    return size, segments
