"""Cache-set certificates for dictionary reads. Run directly for exact checks."""
from collections import Counter, defaultdict
from fractions import Fraction
from functools import lru_cache

from armprobe.report import require


@lru_cache(None)
def initial(ways, h, missing):
    return sum((Fraction(ways, ways-h+j) for j in range(1, missing+1)), Fraction(0))


# 60 times the bound, for four ways. Interference counts are per set.
TAIL = (60, 75, 100, 150, 300)
EXT = (0, 15, 40, 90, 240)
INIT = (0, 60, 140, 260, 500)


def prices(freq, external):
    """If a new line has frequency f, the best cost is min(cost[i]+slope[i]*f)."""
    top = sorted(freq, reverse=True)[:4]+[0]*4
    tail = sum(freq)
    fixed, covered = [60*tail], []
    for h in range(1, 5):
        base = INIT[h]+EXT[h]*external
        covered.append(base + TAIL[h]*tail)
        tail -= top[h-1]
        fixed.append(base + TAIL[h]*tail)
    return (*fixed, min(covered))


def bounds(freq, external):
    return prices(freq, external)[:5]


def cost(freq, external):
    return min(bounds(freq, external))


def uniform(ways, order, marked, start):
    """Propagate integer probability masses with common denominator ways**step."""
    states = {frozenset(start): 1}
    mass, hot, cold = 1, 0, 0
    for line in order:
        nxt = defaultdict(int)
        mass *= ways
        hot *= ways
        cold *= ways
        for contents, weight in states.items():
            if line in contents:
                nxt[contents] += weight*ways
                continue
            if line in marked:
                hot += weight*ways
            else:
                cold += weight*ways
            if len(contents) < ways:
                nxt[contents | {line}] += weight*ways
            else:
                for victim in contents:
                    nxt[contents - {victim} | {line}] += weight
        require(sum(nxt.values()) == mass, "probability mass")
        states = nxt
    lost = sum(n*initial(ways, len(marked), len(marked-state))
               for state, n in states.items())
    return Fraction(hot, mass), Fraction(cold, mass), lost/mass


def lru(ways, order, start=()):
    stack = list(start)
    missed = []
    for ref in order:
        if ref in stack:
            stack.remove(ref)
        else:
            missed.append(ref)
            if len(stack) == ways:
                stack.pop()
        stack.insert(0, ref)
    return missed


def partitions(n, prefix=(), kinds=0):
    """All length-n words, up to renaming by first appearance."""
    if not n:
        yield prefix
    else:
        for x in range(kinds+1):
            yield from partitions(n-1, prefix+(x,), max(kinds, x+1))


def interference(order, external, h):
    """Units of 1/(ways-h+1) for read-allocating external references."""
    last, result = {}, 0
    for i, x in enumerate(order):
        if x in external:
            result += min(h, i-1-last[x]) if x in last else h
            last[x] = i
    return result


def verify_traces():
    checks = 0
    for ways in range(1, 6):
        for order in partitions(6):
            for h in range(ways+1):
                marked = set(range(h))
                rate = Fraction(h, ways-h+1)
                for n in sorted({0, ways, ways//2}):
                    start = tuple(range(-n, 0))
                    hot, cold, end = uniform(ways, order, marked, start)
                    require(hot+end <= initial(ways, h, h)+rate*cold, "uniform")
                    misses = sum(x in marked for x in lru(ways, order, start))
                    other = sum(x not in marked for x in order)
                    require(misses <= h+rate*other, "LRU")
                    charge = interference(order, set(order)-marked, h)
                    require(charge <= other*h, "external runs")
                    require((hot-initial(ways, h, h))*(ways-h+1) <= charge, "uniform runs")
                    require((misses-h)*(ways-h+1) <= charge, "LRU runs")
                    checks += 1
    return checks


def lru_change(a, h, g, t):
    """Largest jump in LRU risk for t common marks out of h old and g new."""
    removed, added = h-t, g-t
    rise = max(Fraction(added, a-h+1), Fraction(removed, a-g+1))
    return added+t*min(1, rise)


def verify_lru_change():
    # Stack words in MRU order, identified by membership in the two sets.
    # Absent slots can be filled below the last line with unrelated dummies.
    from itertools import product
    checked = 0
    for a in range(1, 7):
        # 1 = old only, 2 = new only, 3 = both. 0 has neither mark.
        words = list(product(range(4), repeat=a))
        for h in range(a+1):
            for g in range(a+1):
                for t in range(min(h, g)+1):
                    best = None
                    for w in words:
                        if w.count(1) > h-t or w.count(2) > g-t or w.count(3) > t:
                            continue

                        def risk(flag, size):
                            d, extra = a-size+1, 0
                            score = size*d
                            for k in w:
                                if k & flag:
                                    score -= max(0, d-extra)
                                else:
                                    extra += 1
                            return Fraction(score, d)

                        delta = risk(2, g)-risk(1, h)
                        if best is None or delta > best:
                            best = delta
                    require(lru_change(a, h, g, t) == best, "sharp LRU change")
                    checked += 1
    return checked


def verify_arithmetic():
    switches = 0
    for a in range(1, 18):
        for h in range(a+1):
            for k in range(h+1):
                f = initial(a, h, k)
                if k:
                    require((f-initial(a, h, k-1))*(a-h+k) == a, "marked miss")
                if k < h:
                    require((initial(a, h, k+1)-f)*(h-k)*(a-h+1) <= h*a, "other miss")
                for g in range(a+1):
                    for r in range(max(0, g-h), g+1):
                        require(initial(a, g, min(g, k+r))-f <= initial(a, g, r), "change marks")
                        switches += 1
    for h in range(5):
        require(60*initial(4, h, h) == INIT[h], "initial")
        require(60*h == EXT[h]*(5-h) and TAIL[h] == EXT[h]+60, "rate")
    for order in partitions(7):
        counts = list(Counter(order).values())
        for u in (0, 2, 9):
            base = prices(counts, u)
            for f in (0, 1, 2, 3, 7, 31):
                via = min(n+s*f for n, s in zip(base, (*TAIL, 0), strict=True))
                require(via == cost(counts+[f], u), "affine extension")
    return switches


def verify_limits():
    # Miss counts for deterministic words converge to the full-start certificate.
    for h in range(1, 5):
        hot = tuple(range(h))
        target = initial(4, h, h)+Fraction(2*h, 5-h)
        prev = -1
        for turns in (1, 4, 16, 64):
            loop = hot*turns
            seq = loop+(4,)+loop+(5,)+loop
            seen, other, _ = uniform(4, seq, set(hot), range(-4, 0))
            require(other == 2 and prev <= seen <= target, "recovery sequence")
            prev = seen
        require(target-seen <= Fraction(1, 1000000), "near sharp at 64 cycles")


def verify_examples():
    require(bounds([2, 2, 2, 1], 0) == (420, 435, 440, 410, 500), "later improvement")
    require("".join(lru(4, "dxdbacx", "abcx")) == "dxcx", "other hits can age x")
    # Thirty-five distinct external lines, but five repeated reads of
    # the fourth line are hits that age the only marked line in LRU.
    repeated = [7*j+x if x >= 0 else -1 for j in range(5)
                for x in (0, 1, 2, 3, -1, 3, 4, 5, 6, -1)]
    external = set(range(35))
    require(lru(4, repeated).count(-1) == 10 and interference(repeated, external, 1) == 40,
            "counting distinct stream lines alone is insufficient")
    seq = "XYZPQRWXYZ"*40
    for first, expected in (("XYZ", 7), ("XY", 203)):
        trace = [[x for x in seq if (x in first) == side] for side in (False, True)]
        require(sum(len(lru(4, s)) for s in trace) == expected, "top2 does not order misses")
    word = "dDdAzBzdazCzCBbzcADbCbzc"
    for side, score, actual in (("abcdz", 1210, Fraction(6299, 512)),
                                ("abcd", 1145, Fraction(107224825, 8388608))):
        trace = [[x for x in word if (x in side) == b] for b in (False, True)]
        bound = sum(cost(list(Counter(s).values()), 0) for s in trace)
        mean = sum(uniform(4, s, set(), range(-4, 0))[1] for s in trace)
        require(score == bound and actual == mean, "smaller bound, higher mean")


if __name__ == "__main__":
    print(verify_arithmetic(), "marked-set changes checked")
    print(verify_lru_change(), "LRU maxima over stack types checked")
    print(verify_traces(), "traces and initial conditions checked")
    verify_limits()
    verify_examples()
    print("near-sharp sequences and reversals checked")
