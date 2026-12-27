"""Full-width two-axis check with a bit-sliced column counter.

Every input bit occupies one bit of an arbitrary-precision Python integer.
There is no transposed rank directory, reciprocal or lag test as in Go.
"""
from collections import Counter


def packed(col):
    return int(bytes(v+48 for v in col[::-1]), 2)


def tally(planes, mask, size):
    # Compare all counts in parallel with floor(size/2), highest bit first.
    # Subtract the savings of the strictly positive lines from total ones.
    eq, high = mask, 0
    for i in range(max(len(planes), size.bit_length())-1, -1, -1):
        digit = planes[i] if i < len(planes) else 0
        if (size//2) >> i & 1:
            eq &= digit
        else:
            high |= eq & digit
            eq &= ~digit
    ones = high.bit_count()
    ties = eq.bit_count() if size % 2 == 0 else 0
    savings = 2*sum((digit & high).bit_count() << i for i,digit in enumerate(planes))-size*ones
    return savings, ones, mask.bit_count()-ones-ties


def fees(x, m, b):
    mask = (1 << b)-1
    planes = []
    errors = ones = zeros = 0
    for start in range(0, m, b):
        word = (x >> start) & mask
        v = word.bit_count()
        size = min(m-start, b)
        errors += min(v, size-v)
        ones += 2*v > size
        zeros += 2*v < size
        digit = 0
        while word:
            if digit == len(planes):
                planes.append(word)
                break
            planes[digit], word = planes[digit] ^ word, planes[digit] & word
            digit += 1
    high = min(ones, 1+zeros), errors
    rows, tail = divmod(m, b)
    front = (1 << tail)-1
    s, u, z = tally(planes, mask ^ front, rows)
    if tail:
        t, v, w = tally(planes, front, rows+1)
        s, u, z = s+t, u+v, z+w
    return high, (min(u,1+z), x.bit_count()-s)


def solve(x, m, k, factors=False):
    assert len(x) == m*k
    columns = Counter(packed(x[j::k]) for j in range(k))
    best = {3:None, 11:None}
    for b in sorted(range(2, m), key=lambda q:q+(m+q-1)//q):
        if factors and m % b:
            continue
        fixed = 4+9*(b+(m+b-1)//b)
        alive = {c:[fixed, 0] for c in best if best[c] is None or fixed <= best[c][0]}
        if not alive:
            break
        for bits, copies in columns.items():
            pair = fees(bits, m, b)
            for c in list(alive):
                v, e = min((w+c*d,d) for w,d in pair)
                alive[c][0] += v*copies
                alive[c][1] += e*copies
                if best[c] is not None and alive[c][0] > best[c][0]:
                    del alive[c]
            if not alive:
                break
        for c,parts in alive.items():
            item = (*parts,b)
            if best[c] is None or item < best[c]:
                best[c] = item
    return best


def check():
    count = 0
    for m in range(3,11):
        for x in range(1<<m):
            for b in range(2,m):
                want = []
                for inner in (False,True):
                    groups = {}
                    for t in range(m):
                        key = t%b if inner else t//b
                        groups.setdefault(key,[]).append((x>>t)&1)
                    rows = list(groups.values())
                    e = sum(min(w.count(0),w.count(1)) for w in rows)
                    o = sum(2*sum(w)>len(w) for w in rows)
                    z = sum(2*sum(w)<len(w) for w in rows)
                    want.append((min(o,1+z),e))
                assert fees(x,m,b) == tuple(want)
                count += 1
    print("checked",count,"binary strings and widths")


if __name__ == "__main__":
    check()
