"""Signed periodic inputs. Reference by ordinary dense products, or
arbitrary precision floor sums when the full vectors are too long.
"""
from dataclasses import dataclass
from math import gcd
import random
import struct

MAX = 2**31-1
SUITES = ("limits", "shapes", "steps", "widths", "fold", "skew", "counts", "long")
METHODS = ("wide", "rle", "pairs", "ordered", "sweep", "walk", "choose", "zero", "original")
SELECT_SUITES = ("independent", "ratios", "uneven", "mixed", "shortcycle", "extended")
BUDGET_SUITES = SELECT_SUITES + tuple("test-"+s for s in SELECT_SUITES)
WALK_SUITES = SUITES + ("directions", "weights", "splits")


@dataclass(frozen=True)
class Pattern:
    step: int
    offset: int
    runs: tuple

    @property
    def p(self):
        return self.runs[-1][0]

    def expand(self, k):
        values = []
        for end, value in self.runs:
            values.extend([value]*(end-len(values)))
        return [values[(self.step*i+self.offset) % len(values)] for i in range(k)]

    def encode(self):
        return struct.pack("<iiII", self.step, self.offset, len(self.runs), 0) + b"".join(
            struct.pack("<ii", t, v) for t, v in self.runs)


def floors(n, m, a, b):
    """Sum floor((a*i+b)/m) with signed b, including a negative offset."""
    result = 0
    while True:
        q, a = divmod(a, m)
        c, b = divmod(b, m)
        result += q*(n-1)*n//2+c*n
        if a*n+b < m:
            return result
        (n, b), (a, m) = divmod(a*n+b, m), (m, a)


def reference(x, y, k):
    """When the periods coincide and x is invertible, integrate over each
    original interval. No Euclidean sweep, jumps or residue histograms.
    """
    if x.p != y.p or k % x.p:
        raise ValueError("different periods")
    p = x.p
    a = y.step * pow(x.step, -1, p) % p
    phase = y.offset - x.offset*a
    start, total = 0, 0
    for end, value in x.runs:
        above = floors(end-start, p, a, phase+a*start)
        for t, height in y.runs:
            below = floors(end-start, p, a, phase+a*start-t)
            total += value*height*(above-below)
            above = below
        start = end
    return total*(k//p)


def unit(rng, p):
    while True:
        v = rng.randrange(1, p+1)
        if gcd(v, p) == 1:
            return v


def make(rng, p, runs, step=None, offset=None):
    if step is None:
        step = unit(rng, p)
    if offset is None:
        offset = rng.randrange(-p, p)
    ends = sorted(rng.sample(range(1, p), min(p, runs)-1))+[p]
    data = []
    for end in ends:
        v = rng.randrange(-99, 100)
        while data and data[-1][1] == v:
            v = rng.randrange(-99, 100)
        data.append((end, v))
    return Pattern(step, offset, tuple(data))


@dataclass(frozen=True)
class Problem:
    name: str
    k: int
    x: list
    y: list
    methods: tuple


ALL = METHODS[:5]
BASE = ("wide", "rle", "pairs", "sweep")
WIDE = ("wide", "pairs", "sweep")


def examples(suite):
    rng = random.Random(87177+SUITES.index(suite))
    if suite == "limits":
        for k in (1, 2, 3, 7, 15, 16, 17, 23, 31, 32, 33, 63, 65, 95, 101):
            x = [make(rng, k, r, a) for r, a in [(1, 0), (2, -1), (6, 3), (11, -4)]]
            y = [make(rng, k, r, a) for r, a in [(3, 1), (5, 2), (8, -3)]]
            yield Problem(f"tail-{k:03}", k, x, y, ALL)
        yield Problem("extreme", 2, [Pattern(-1, 0, ((1, -MAX-1), (2, MAX)))],
                      [Pattern(1, 0, ((1, -MAX), (2, MAX)))], ALL)
        yield Problem("constant", 8192, [make(rng, 1, 1)], [make(rng, 8192, 51)], ALL)
    if suite == "shapes":
        for m, k, n, r in [(17, 96, 13, 3), (96, 320, 1, 5), (16, 256, 16, 4),
                           (32, 1024, 8, 3), (8, 2048, 8, 8), (128, 4096, 1, 4)]:
            yield Problem(f"shape-{m}-{k}-{n}", k, [make(rng, k, r) for _ in range(m)],
                          [make(rng, k, r) for _ in range(n)], BASE)
    if suite == "steps":
        k = 16384
        x = [make(rng, k, 12, 1) for _ in range(3)]
        y = [make(rng, k, 12, 1) for _ in range(3)]
        for step in (1, -1, 3, -3, 9, 17, 65, 257, 4095, 6259, 8191):
            columns = [Pattern(step, v.offset, v.runs) for v in y]
            yield Problem(f"step-{step}", k, x, columns, ALL if abs(step) == 1 else BASE)
    if suite == "widths":
        for k in (64, 256, 1024, 4096, 16384, 65536, 262144):
            for r in (3, 12):
                x = [make(rng, k, r) for _ in range(3)]
                y = [make(rng, k, r) for _ in range(3)]
                yield Problem(f"width-{k:06}-{r:02}", k, x, y, BASE if k <= 16384 else WIDE)
    if suite == "fold":
        k = 65536
        x = [make(rng, k, 32) for _ in range(2)]
        for d in (1, 4, 16, 32, 128, 512, 4096, 65536):
            yield Problem(f"fold-{d:05}", k, x, [make(rng, d, 16) for _ in range(2)], WIDE)
        k = 3*5*7*256
        x = [make(rng, d, 31) for d in (768, 1280, 5376, k)]
        y = [make(rng, d, 19) for d in (1792, 3840, k)]
        yield Problem("mixed-divisors", k, x, y, BASE)
        x = [make(rng, k, 51, step) for step in (0, 6, 256, 8960)]
        y = [make(rng, k, 45, step) for step in (3, 12, -256)]
        yield Problem("mixed-steps", k, x, y, BASE)
    if suite == "skew":
        k = 65537
        for r in (2, 4, 8, 16, 32):
            x, y = [make(rng, k, r, 1)], [make(rng, k, 128, 25033)]
            yield Problem(f"few-left-{r:03}", k, x, y, WIDE)
            yield Problem(f"few-right-{r:03}", k, y, x, WIDE)
    if suite == "counts":
        k = 65537
        for r in (2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128, 256, 512):
            # Hold period, relative step and offsets fixed.
            x = [make(rng, k, r, 1, 777)]
            y = [make(rng, k, r, 25033, -336)]
            which = WIDE if r <= 128 else ("wide", "sweep")
            yield Problem(f"runs-{r:03}", k, x, y, which)
    if suite == "long":
        for k in (1048573, 2**26, MAX):
            for r in (3, 8, 16, 32, 64):
                x, y = [make(rng, k, r)], [make(rng, k, r)]
                yield Problem(f"long-{k:010}-{r:02}", k, x, y, ("pairs", "sweep"))
        for a in (-1, 1):
            yield Problem(f"same-{a}", MAX, [make(rng, MAX, 128, 1)],
                          [make(rng, MAX, 128, a)], ("pairs", "ordered", "sweep"))


def walk_examples(suite):
    """The original 100 cases with an extra constant-storage method,
    plus matched signals and common steps that need more than one cycle.
    """
    if suite in SUITES:
        for p in examples(suite):
            yield Problem(p.name, p.k, p.x, p.y, p.methods+("walk",))
        return
    rng = random.Random(447712+WALK_SUITES.index(suite))
    k, step = 65537, 25197
    if suite == "directions":
        x, y = make(rng, k, 24, step), make(rng, k, 24, step)
        for u, v in [(1, 1), (1, -1), (1, 3), (3, -1), (2, 3), (3, -5), (5, 8),
                     (8, -13), (13, 21), (21, -34), (34, 55), (55, -89), (89, 144),
                     (144, -233), (1, 25033)]:
            a = step*v*pow(u, -1, k) % k
            t = Pattern(a, y.offset, y.runs)
            yield Problem(f"dir-{u:03}-{v}", k, [x], [t], BASE+("walk",))
    elif suite == "weights":
        for u, v in [(2, 96), (3, 64), (6, 32), (8, 24), (12, 16),
                     (16, 12), (24, 8), (32, 6), (64, 3), (96, 2)]:
            a = step*14227 % k
            yield Problem(f"weight-{u:02}-{v:02}", k, [make(rng, k, u, step)],
                          [make(rng, k, v, a)], WIDE+("walk",))
    elif suite == "splits":
        k = 65536
        x, y = make(rng, k, 24, step), make(rng, k, 24, step)
        for g in (2, 4, 8, 16, 32, 64, 128):
            for sign in (1, -1):
                a = step*(k//g+sign) % k
                t = Pattern(a, y.offset, y.runs)
                yield Problem(f"split-{g:03}-{sign}", k, [x], [t], WIDE+("walk",))
    else:
        raise ValueError(suite)


def selection_examples(suite, seed=51239427):
    """Independent cases, generated after the rule in
    experiments/2026-12-24-run-selection.md was fixed.
    """
    rng = random.Random(seed+SELECT_SUITES.index(suite))
    periods = (43, 124, 243, 773, 1500, 3105, 8191, 16381, 65521, 99879)
    for i in range(24):
        k = rng.choice(periods)
        methods = WIDE+("walk", "choose", "zero")
        if suite == "independent":
            x = [make(rng, k, rng.randint(2, 28))]
            y = [make(rng, k, rng.randint(2, 28))]
        elif suite == "ratios":
            k = rng.choice((773, 8191, 16381, 65521))
            c, e = rng.randint(1, 25), rng.randint(1, 25)*rng.choice((-1, 1))
            a = unit(rng, k)
            x = [make(rng, k, rng.randint(2, 28), a)]
            y = [make(rng, k, rng.randint(2, 28), a*e*pow(c, -1, k) % k)]
        elif suite == "uneven":
            x = [make(rng, k, rng.randint(2, 5))]
            y = [make(rng, k, rng.randint(28, 75))]
            if i % 2:
                x, y = y, x
        elif suite == "mixed":
            k = rng.choice((240, 576, 2040, 4093, 8208, 12289))
            x = [make(rng, k, rng.randint(2, 15)) for _ in range(4)]
            y = [make(rng, k, rng.randint(2, 15)) for _ in range(6)]
            y[0] = Pattern(x[0].step, y[0].offset, y[0].runs)
            y[1] = Pattern(-x[1].step, y[1].offset, y[1].runs)
            y[2] = Pattern(5*x[2].step, y[2].offset, y[2].runs)
        elif suite == "shortcycle":
            d = rng.choice((1, 3, 6, 11, 20, 48, 112, 243, 500))
            p, q = rng.choice(((5, 6), (7, 11), (3, 8), (4, 5)))
            k = p*q*d
            x = [make(rng, d*p, rng.randint(2, 28)) for _ in range(2)]
            y = [make(rng, d*q, rng.randint(2, 28)) for _ in range(2)]
        elif suite == "extended":
            k = rng.choice((2**20+7, 2**24+1, 3**16, 2**30+3, MAX-2))
            methods = methods[1:]
            x = [make(rng, k, rng.randint(2, 10))]
            y = [make(rng, k, rng.randint(2, 10))]
        else:
            raise ValueError(suite)
        yield Problem(f"{suite}-{i:02}", k, x, y, methods)


def budget_examples(suite):
    sample = suite.startswith("test-")
    core = suite.removeprefix("test-")
    for p in selection_examples(core, 90775161 if sample else 51239427):
        name = "test-"+p.name if sample else p.name
        yield Problem(name, p.k, p.x, p.y, p.methods+("original",))
