"""Compare the cyclic-gap formulas with explicit scores at every centre."""
from itertools import combinations_with_replacement, accumulate
from random import Random


def f(x):
    return x*x//4


def check(length, slots, rng):
    n = len(slots)
    ring = range(length)
    # Keep the positions as a list, including duplicated slots.
    assert sorted(slots) == list(slots)
    dist = [[min(abs(i-j), length-abs(i-j)) for j in ring] for i in ring]
    plain = [tuple(accumulate(sorted(dist[p][j] for j in slots), initial=0)) for p in ring]
    both = [tuple(accumulate(sorted([dist[p][j] for j in slots]+[x+1 for x in dist[p]]), initial=0))
            for p in ring]
    counts = [[sum((j-i)%length < w for j in slots) for i in ring] for w in range(1, length+1)]

    def spans(k):
        return tuple(slots[(j+k)%n]+((j+k)//n)*length-slots[j] for j in range(n))

    gaps = [spans(k) for k in range(n+length+1)]
    if n:
        for k, ds in enumerate(gaps):
            assert sum(ds) == k*length
            for w, a in enumerate(counts, 1):
                assert sum(max(0, k-b) for b in a) == sum(max(0, d-w) for d in ds)
    for k in range(n+1):
        assert sum(row[k] for row in plain) == sum(f(d) for d in gaps[k])
    for r in range(1, length+n+1):
        best = -10**12
        for t in range(max(0, r-n), min(r, length)+1):
            k = r-t
            fixed = r*f(length)-sum(f(x) for x in gaps[k])-length*(f(t)+t)
            assert fixed == r*f(length)-sum(row[k] for row in plain)-sum(
                sum(sorted(row)[:t])+t for row in dist)
            best = max(best, fixed)
        direct = r*f(length)-sum(row[r] for row in both)
        assert direct >= best
        if n:
            cost = 0
            for level in range(length//2+1):
                w = min(length, 2*level+1)
                k = max(0, r-max(0, 2*level-1))
                cost += sum(max(0, d-w) for d in gaps[k])
            assert direct == r*f(length)-cost
        else:
            assert direct == best
    if n >= 2:
        # Test the paired construction with t ordinary cycle vertices.
        a = rng.randrange(1, n//2+1)
        t = rng.randrange(1, length+1)
        r = n-a+t
        base = rng.choices(ring, k=r)
        y = list(slots)
        rng.shuffle(y)
        pairs = list(zip(y[:a], y[a:2*a], strict=True))
        value = sum(sum(row[i] for i in base)-sum(min(row[i], row[j]) for i, j in pairs)
                    - sum(row[i] for i in y[2*a:])-sum(sorted(row)[:t])-t for row in dist)
        gain = sum((dist[i][j]*(length-dist[i][j])+1)//2 for i, j in pairs)
        assert value == t*f(length)+gain-length*(f(t)+t)
    return n+length


if __name__ == "__main__":
    rng = Random(600313)
    tests = scenarios = 0
    for length in range(3, 10):
        for n in range(6):
            for y in combinations_with_replacement(range(length), n):
                tests += check(length, y, rng)
                scenarios += 1
    for length in (10, 11, 14, 15, 16, 23, 24, 37):
        for n in (1, 3, length-1, length, length+9):
            for y in ((length-1,)*n, sorted(rng.choices(range(length), k=n))):
                tests += check(length, y, rng)
                scenarios += 1
    print("cyclic transport", scenarios, "layouts,", tests, "target counts")
