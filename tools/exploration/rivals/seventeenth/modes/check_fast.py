"""Audit FAST.md against direct row assignments and factorizations."""
from itertools import accumulate, product
from math import gcd, lcm


def prime_factor(n):
    return next(p for p in range(2, n+1) if not n % p)


def vote(counts, g):
    e = sum(min(x, g-x) for x in counts)
    o = sum(x*2 > g for x in counts)
    z = sum(x*2 < g for x in counts)
    return e, o, z


def audit_words():
    one, guard = 0x0001000100010001, 0x8000800080008000
    def pack(values):
        return sum(x << (16*j) for j, x in enumerate(values))
    for bits in product((0, 1), repeat=4):
        x = int.from_bytes(bytes(bits), "little")
        assert (x | (x << 24)) & one == pack(bits[i] for i in (0, 2, 1, 3))
    for g in (2, 3, 4, 127, 128, 255, 256, 32766, 32767):
        cases = {0, 1, g//2-1, g//2, g//2+1, g-1, g}
        for bins in product(cases, repeat=4):
            f = pack(bins)
            c = g*one-f
            x = (f | guard)-c
            a = (x-one) & guard
            lo = a-(a >> 15)
            exact = [pack(t) for t in zip(*(vote([v], g) for v in bins))]
            assert exact == [f ^ ((f ^ c) & lo), a >> 15, (~x & guard) >> 15]
            if g == 2:
                assert exact[:2] == [f & one, (f-(f & one)) >> 1]
            if g == 3:
                assert exact[:2] == [(f ^ (f >> 1)) & one, (f >> 1) & one]


def audit(x):
    m = len(x)
    w = sum(x)
    tables = {(1, 1): x}
    for g in range(2, m):
        if m % g:
            continue
        r, p = m//g, prime_factor(g)
        for a in range(1, g+1):
            if g % a:
                continue
            b = g//a
            # Direct row-by-row histogram, in the original order.
            raw = [0]*r
            for t, bit in enumerate(x):
                raw[t//a % r] += bit
            tables[a, b] = raw
            e, o, z = vote(raw, g)
            fee = min(o, 1+z)
            for left in (False, True):
                if (a if left else b) % p:
                    continue
                old = tables[(a//p, b) if left else (a, b//p)]
                folded = [sum(old[i*p:i*p+p] if left else old[i::r])
                          for i in range(r)]
                assert folded == raw
                if g == 2:
                    assert (o, z) == ((w-e)//2, (m-w-e)//2)
                h = g//p
                last, yes, no = vote(old, h)
                top = sorted((v if 2*w <= m else h-v for v in old), reverse=True)
                if last == min(w, m-w) or top[0]+top[1] <= h:
                    assert (e, fee) == (min(w, m-w), int(2*w > m))
                points = {t for n in (yes, len(old)-no)
                          for t in (n//p, (n+p-1)//p)}
                gap = 1 if h % 2 else 2
                for c in (3, 11):
                    def lower(y):
                        excess = max(0, yes-p*y, p*y+no-len(old))
                        return c*(last + gap*excess) + min(y, 1+r-y)
                    assert min(map(lower, points)) == min(map(lower, range(r+1)))
                    assert min(map(lower, points)) <= c*e + fee
    return len(tables)-1


def header(z):
    total = 0
    a = b = 0
    while z > 1:
        p = prime_factor(z)
        z //= p
        a += p == 2
        b += p == 3
        if p > 3:
            total += p+2
    return total + 6*(a//2) + 4*(a%2) + 5*b - int(a%2 and b > 0)


def audit_header(m):
    # Enumerate all paths, each with every allowed split.
    def visit(t, cost, splits):
        if t == m:
            yield from ((cost+8*(q+m//q), q) for q in splits)
        for r in range(2, m//t+1):
            if m % (t*r) == 0:
                yield from visit(t*r, cost+r+2, splits+[t] if t > 1 else splits)
    qs = [q for q in range(2, m) if m % q == 0 and q*q <= m]
    if qs:
        q = max(qs)
        assert min(visit(1, 0, [])) == (header(q)+header(m//q)+8*(q+m//q), q)


def progression(first, step, length, h):
    if step < 0:
        first += (length-1)*step
        step = -step
    if not step:
        return tuple(length*w for w in vote([first], h))
    gap = h-2*first
    z = max(0, min(length, (gap+2*step-1)//(2*step)))
    k = max(0, min(length, gap//(2*step)+1))
    def total(j):
        return j*first+step*j*(j-1)//2
    return 2*total(k)+(length-k)*h-total(length), length-k, z


def audit_template(m, a, f, u, v):
    p = a*len(f)
    g, r = gcd(p, v), v//u
    s, d, h = gcd(a, g), gcd(u, g), m//r
    n, c, repeat = g//s, a//s, r//(g//d)
    assert len(f) % n == 0
    diff = [0]*(n+1)
    diff[0] = (c//n)*sum(f)
    for z in range(n):
        weight = sum(f[z::n])
        lo = z*c % n
        hi = lo+c%n
        diff[lo] += weight
        diff[min(n, hi)] -= weight
        if hi > n:
            diff[0] += weight
            diff[hi-n] -= weight
    bins = list(accumulate(diff[:-1]))
    pre = list(accumulate(bins, initial=0))
    def prefix(t):
        periods, tail = divmod(t, g)
        j, off = divmod(tail, s)
        return periods*a*sum(f)+s*pre[j]+off*bins[j]
    def count(start):
        return (m//lcm(p, v))*(prefix(start+u)-prefix(start))
    # Actual assignments, including a pair of neighboring flipped cells.
    raw, changes = [0]*r, [0]*r
    for t in range(m):
        j, value = t//u % r, f[t//a % len(f)]
        raw[j] += value
        if t in (0, 1, m//2, m-1):
            changes[j] += 1-2*value
    assert raw == [count(j*u % g) for j in range(r)]
    totals = [0, 0, 0]
    for lo in range(0, g, s):
        cut = lo+(-u)%s
        for left, right in ((lo, cut), (cut, lo+s)):
            first = (left+d-1)//d
            length = (right+d-1)//d-first
            if not length:
                continue
            base = count(first*d)
            step = count((first+1)*d)-base if length > 1 else 0
            for i, val in enumerate(progression(base, step, length, h)):
                totals[i] += repeat*val
    assert tuple(totals) == vote(raw, h)
    for j, e in enumerate(changes):
        if e:
            old = count(j*u % g)
            raw[j] += e
            for i, (after, before) in enumerate(zip(vote([old+e], h), vote([old], h))):
                totals[i] += after-before
    assert tuple(totals) == vote(raw, h)


if __name__ == "__main__":
    audit_words()
    print("packed columns")
    for m in range(4, 129):
        audit_header(m)
    print("headers through 128")
    for m, a, n in ((60, 4, 3), (72, 3, 4), (90, 6, 5), (96, 8, 4), (126, 9, 2)):
        checked = 0
        for f in product((0, 1), repeat=n):
            for v in range(2, m+1):
                if m % v == 0:
                    for u in range(1, v):
                        if v % u == 0 and (u, v) != (1, m):
                            audit_template(m, a, f, u, v)
                            checked += 1
        print(m, a, n, checked, "template checks")
    for m in (4, 6, 8, 9, 10, 12):
        count = sum(audit(x) for x in product((0, 1), repeat=m))
        print(m, count, "edge checks")
    for m in (15, 18, 25, 27, 32, 60, 90, 256, 512, 514):
        for x in ([0]*m, [1]*m, [t%2 for t in range(m)],
                  [int((t//3 + 7*t) % 13 < 5) for t in range(m)]):
            edges = audit(x)
        print(m, edges, "edges per column")
    for m in (4, 16, 512, 12960):
        s = d = b = 0
        for g in range(2, m):
            if not m % g:
                n = sum(g % a == 0 for a in range(1, g+1))*(m//g)
                s += n
                d += n*(prime_factor(g)-1)
                b += m//g * prime_factor(g)
        if m == 12960:
            assert (s, d, b) == (137340, 174844, 81010)
        else:
            assert s == d == 3*m - 2*(m.bit_length()-1) - 4
        print(m, "fold", d, "prefix", m+2*b+s)
