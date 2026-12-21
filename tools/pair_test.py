"""Independent bitmask encoder, exact products and malformed v23 frames."""
from random import Random
from struct import pack


def words(*v):
    return pack(f"<{len(v)}I", *v)


def packet(a, bt, shared, mode):
    m, k, n = len(a), len(a[0]), len(bt)
    masks = []
    data = bytearray()
    for x in (a, bt[shared * 32:]):
        for start in range(0, len(x), 32):
            block = x[start:start+32]
            for l in range(0, k, 2):
                flag = 0
                for r, row in enumerate(block):
                    p = bytes(row[l:l+2]).ljust(2, b"\0")
                    if p != b"\0\0":
                        data.extend(p)
                        flag |= 0x80000000 >> r
                masks.append(flag)
    return words(mode, m, k, n, 2, 0, shared, *masks) + data


def verify_pairs(call, proc, version=23):
    rng = Random(1717)
    modes = (33, 34, 52) if version >= 26 else (33, 34)
    for m, k, n, shared in [(1, 1, 1, 1), (1, 8192, 1, 0), (17, 2, 33, 0),
                            (33, 5, 33, 2), (65, 7, 98, 2), (64, 16, 64, 1),
                            (127, 9, 127, 4), (1, 1, 8192, 0), (8192, 1, 1, 0)]:
        a, b = [[[rng.randrange(256) if rng.randrange(4) else 0 for _ in range(k)]
                 for _ in range(h)] for h in (m, n)]
        if k == 8192:
            a[0] = [255] * k
            b[0] = [255] * k
            b[0][-1] = 254
        for i in range(min(n, 32 * shared)):
            b[i] = a[i][:]
        values = [sum(u*v for u, v in zip(x, y)) for x in a for y in b]
        want = pack(f"<{m*n}f", *values)
        for mode in modes:
            req = packet(a, b, shared, mode)
            assert call(proc, 2, req)[16:] == want, (mode, m, k, n)
            call(proc, 2, req[:-2], 4)
            call(proc, 2, req+b"x", 4)
            call(proc, 2, req+bytes(2), 4)
            call(proc, 2, req[:24]+words(257)+req[28:], 4)
    # Each rejection has a valid matching header and length except where
    # intentionally testing the number of values.
    for mode in modes:
        req = packet([[5]], [[5]], 1, mode)
        for bad in (req[:-1]+b"\x01", req[:-2]+bytes(2), req[:28]+words(1)+req[32:],
                    req[:28]+words(0), req[:28], req[:24],
                    req[:12]+words(2)+req[16:]):
            if bad == req[:28]+words(0):
                assert call(proc, 2, bad)[16:] == pack('<f', 0)
            else:
                call(proc, 2, bad, 4)
    if version >= 26:
        # One depth pair per right-list length, 1..32. Shuffling column
        # indices catches errors that a prefix mask or constant value hides.
        a = [[rng.randrange(1, 256) for _ in range(64)] for _ in range(5)]
        b = [[0]*64 for _ in range(32)]
        for g in range(32):
            for j in rng.sample(range(32), g+1):
                b[j][2*g:2*g+2] = [rng.randrange(1, 256), rng.randrange(1, 256)]
        ref = pack("<160f", *(sum(x*y for x, y in zip(row, col)) for row in a for col in b))
        assert call(proc, 2, packet(a, b, 0, 52))[16:] == ref
        print("verified 2x2 SMLAD updates, odd tails and list lengths 1..32", flush=True)
    print("verified adjacent byte pairs, partial symmetry, invalid masks and padding, k=8192", flush=True)
