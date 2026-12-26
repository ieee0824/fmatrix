"""Reference encoder/decoder for one unsigned column ID and its state operations."""
from collections import Counter
from itertools import product
from random import Random


def ternary(values):
    return bytes(sum(x*3**j for j, x in enumerate(values[i:i+5])) for i in range(0, len(values), 5))


def trits(data, n):
    assert len(data) == (n+4)//5
    return tuple(data[i//5]//(3**(i % 5)) % 3 for i in range(n))


def representation(n, count, inverse):
    length = (n+7)//8
    return min((count, 0), (n-count, 1) if inverse else (n+1, 1), (length, 2))


def emit(n, group, inverse):
    length, mode = representation(n, len(group), inverse)
    if mode == 2:
        return sum(1 << i for i in group).to_bytes(length, "little")
    return bytes(sorted(set(range(n))-group if mode else group))


def read(data, n, count, inverse):
    length, mode = representation(n, count, inverse)
    v = data[:length]
    if mode == 2:
        mask = int.from_bytes(v, "little")
        group = {i for i in range(n) if mask >> i & 1}
    else:
        group = set(range(n))-set(v) if mode else set(v)
    assert len(group) == count
    return group, data[length:]


def encode(column, flags, no_bias):
    n = len(flags)
    assert 1 <= n <= 256 and n+flags.count(2) <= 256 and any(flags)
    if n <= 5:
        return bytes([column])+ternary(flags)
    p = flags.count(1)
    direction = int(not no_bias and p > flags.count(0))
    split = {i for i, x in enumerate(flags) if x == 2}
    changed = {i for i, x in enumerate(flags) if x == 1-direction}
    s, r = len(split), len(split)+len(changed)
    positions = emit(n, split, True)+emit(n, changed, False)
    forms = [bytes([s, p if s else p-1])+positions]
    if s == n:
        forms.append(bytes([129]))
    symbols = [(1 if i in split else 2 if i in changed else 0) for i in range(n)]
    forms.append(bytes([130+direction])+ternary(symbols))
    if r <= 9:
        forms.append(bytes([132+r*(r+1)+2*s+direction])+positions)
    return bytes([column])+min(forms, key=len)


def decode(n, data, no_bias):
    col, op, buf = data[0], data[1], data[2:]
    if n <= 5:
        return col, trits(data[1:], n)
    if op == 129:
        assert not buf
        return col, (2,)*n
    if op in (130, 131):
        d = op-130
        return col, tuple((d, 2, d ^ 1)[x] for x in trits(buf, n))
    if op <= 128:
        s = op
        p = buf[0]+int(not s)
        buf = buf[1:]
        a = n-p-s
        d = int(not no_bias and p > a)
        c = a if d else p
    else:
        assert 132 <= op <= 241
        r = max(j for j in range(10) if j*(j+1) <= op-132)
        s, d = divmod(op-132-r*(r+1), 2)
        c = r-s
    split, buf = read(buf, n, s, True)
    correction, buf = read(buf, n, c, False)
    assert not buf and not split & correction
    return col, tuple(2 if i in split else d ^ int(i in correction) for i in range(n))


def main():
    totals = Counter()

    def check(flags):
        n = len(flags)
        for no_bias in (False, True):
            b = encode(n-1, flags, no_bias)
            assert decode(n, b, no_bias) == (n-1, flags)
            c = flags.count(1) if no_bias else min(flags.count(1), flags.count(0))
            assert len(b) <= min(3+flags.count(2)+c, 2+(n+4)//5)
            totals["small" if n <= 5 else "ordinary" if b[1] <= 128 else
                   "double" if b[1] == 129 else "dense" if b[1] <= 131 else "short"] += 1

    for n in range(1, 9):
        for flags in product(range(3), repeat=n):
            if any(flags):
                check(flags)
    rng = Random(264381)
    for n in range(9, 257):
        for s in sorted({0, 1, min(n, 256-n), min(n, 256-n)//2}):
            if s+n > 256:
                continue
            for p in sorted({0, 1, (n-s)//2, n-s, n-s-1}):
                if not 0 <= p <= n-s or s+p == 0:
                    continue
                flags = [2]*s+[1]*p+[0]*(n-s-p)
                rng.shuffle(flags)
                check(tuple(flags))
    assert len(encode(0, (2,)*40+(1,)*10+(0,)*14, False)) == 15
    assert len(totals) == 5
    print("column round trips", sum(totals.values()), dict(totals))


if __name__ == "__main__":
    main()
