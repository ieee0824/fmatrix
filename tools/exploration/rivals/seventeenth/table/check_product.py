"""Index and arithmetic models for PRODUCT.md. No assembly or timings."""

from itertools import product


def ceil4(n):
    return (n + 3) // 4


def write4(out, start, values):
    assert 0 <= start <= len(out) - 4 and start % 4 == 0
    assert list(values) == list(range(start, start + 4))
    assert out[start:start + 4] == [None] * 4
    out[start:start + 4] = values


def share4(q):
    """The register banks deliberately overlap, including equal start slots."""
    assert q >= 4
    r = q % 4
    p = [(i * q) % 4 for i in range(4)]
    t = [(-i * q) % 4 for i in range(5)]
    offset = [sum(p[:i]) for i in range(4)]
    regs = [None] * 9
    pos = [i * q + t[i] for i in range(4)]
    fill = [0] * 4
    out = [None] * (4 * q)

    def emit(i, hi, start, stop):
        assert 0 <= start <= stop <= q
        for j in range(start, stop):
            assert 0 <= hi < 4
            k = offset[i]
            regs[k + fill[i]] = hi * q + j
            fill[i] += 1
            if fill[i] == 4:
                write4(out, pos[i], regs[k:k + 4])
                pos[i] += 4
                fill[i] = 0

    # Any whole initial packet is emitted before retained partial packets.
    for whole in (True, False):
        for i in range(4):
            if (t[i] == 0) == whole:
                emit(i, i, t[i], 4)
    assert fill == p
    for j in range(4, q - r, 4):
        for i in reversed(range(4)):
            emit(i, i, j, j + 4 - p[i])
        assert fill == [0] * 4
        for i in range(4):
            emit(i, i, j + 4 - p[i], j + 4)
        assert fill == p
    for i in reversed(range(4)):
        emit(i, i, q - r, q)
        if t[i + 1]:
            emit(i, i + 1, 0, t[i + 1])
        assert pos[i] == (i + 1) * q + t[i + 1]
    assert fill == [0] * 4 and out == list(range(len(out)))


def reverse(q, width, groups=2):
    """Eight hi vectors per group. Use actual post-index displacements."""
    a = groups * 8
    assert q > 0 and width in (4, 8, 16)
    tiles = max(0, (q - 4) // width)
    out = [None] * (a * q)
    if tiles == 0:
        # Whole lo is resident, including q=1,2,3.
        assert q + 8 <= 32
        pos, queue = 0, []
        for i in range(a):
            for j in range(q):
                queue.append(i * q + j)
                if len(queue) == 4:
                    write4(out, pos, queue)
                    pos += 4
                    queue = []
        assert not queue and pos == a * q
        return
    phase = [(-i * q) % 4 for i in range(9)]
    t = max(phase)
    for tile in range(tiles + 1):
        b = tile * width
        last = tile == tiles
        lo = (list(range(b, q)) + list(range(t)) if last
              else list(range(b, b + width + t)))
        assert len(lo) + 8 <= 32 and max(lo) < q
        pos = b
        for i in range(a):
            x, y = phase[i % 8:i % 8 + 2]
            length = q - b - x + y if last else width
            delta = b + 4 if last else q + y - x - width + 4
            assert length >= 4 and length % 4 == 0 and delta >= 4
            assert pos == i * q + x + b
            for j in range(0, length, 4):
                queue = []
                for z in range(x + j, x + j + 4):
                    h = i + (b + z >= q)
                    assert h // 8 == i // 8
                    assert lo[z] == (b + z) % q
                    queue.append(h * q + lo[z])
                write4(out, pos, queue)
                pos += delta if j + 4 == length else 4
        assert pos == a * q + b  # not dereferenced after final post-index
    assert out == list(range(len(out)))


def residual(q, s, tail):
    """One to three whole hi blocks, with or without a short final one."""
    assert q >= 4 and 1 <= s <= 3 and 0 <= tail < q
    lengths = [q] * s + ([tail] if tail else [])
    n = sum(lengths)
    out = [None] * n
    phase = [(-i * q) % 4 for i in range(len(lengths))]
    pos = [min(i * q + x, n) for i, x in enumerate(phase)]
    queues = [[] for _ in lengths]

    def append(i, h, j):
        assert 0 <= j < lengths[h]
        queues[i].append(h * q + j)
        if len(queues[i]) == 4:
            write4(out, pos[i], queues[i])
            pos[i] += 4
            queues[i].clear()

    for j in range(0, q, 4):
        for i, size in enumerate(lengths):
            for u in range(max(j, phase[i]), min(j + 4, size)):
                append(i, i, u)
    for i, queue in enumerate(queues):
        if i + 1 < len(lengths):
            for u in range(min(phase[i + 1], lengths[i + 1])):
                assert u < 4  # retained head
                append(i, i + 1, u)
        if queue:
            assert 0 < len(queue) < 4 and pos[i] + len(queue) == n
            assert out[pos[i]:] == [None] * len(queue)
            out[pos[i]:] = queue
    assert out == list(range(n))


def sx(x, bits):
    top = 1 << (bits - 1)
    return (x & (top - 1)) - (x & top)


def pack16(a, b):
    return (a & 0xffff) | ((b & 0xffff) << 16)


def arm32(l, h):
    reg = [None] * 16
    reg[8], reg[9], reg[11], reg[12] = h
    reg[5], reg[7] = pack16(l[0], l[1]), pack16(l[2], l[3])
    for op in (0xe6b84075, 0xe6bb6077, 0xe6b95875, 0xe6bc7877):
        assert op & 0xfff003f0 == 0xe6b00070
        n, d, m = op >> 16 & 15, op >> 12 & 15, op & 15
        rot = 8 * (op >> 10 & 3)
        assert rot in (0, 16)
        reg[d] = reg[n] + sx(reg[m] >> rot, 16)
    assert reg[4:8] == [a + b for a, b in zip(l, h)]


def sign_check():
    for x, y, a, b in product((-128, -1, 0, 1, 127), repeat=4):
        lo, hi = (x, y), (a, b)
        low, high = min(lo) + min(hi), max(lo) + max(hi)
        sums = [u + v for u, v in product(lo, hi)]
        ok = low >= 0 or high < 0
        assert ok == (len({s < 0 for s in sums}) == 1)
        if ok:
            mask = -int(high < 0)
            assert [sx(pack16(s, mask), 32) for s in sums] == sums
    values = (-32768, -16384, -129, -1, 0, 127, 16256, 32767)
    for lo in product(values, repeat=4):
        arm32(lo, (127, -128, -32768, 32767))

    # Distinct lane values with each possible fixed sign pattern.
    for sign in product((0, -1), repeat=4):
        hi = [(100 + c) * (2 * sign[c] + 1) for c in range(4)]
        lo = [i - 8 for i in range(16)]
        even = [v + hi[2 * (i % 2)] for i, v in enumerate(lo[0::2])]
        odd = [v + hi[2 * (i % 2) + 1] for i, v in enumerate(lo[1::2])]
        regs = (even, sign[0::2] * 4, odd, sign[1::2] * 4)
        halves = [x for lane in zip(*regs) for x in lane]
        actual = [sx(pack16(a, b), 32) for a, b in zip(halves[0::2], halves[1::2])]
        assert actual == [hi[i % 4] + x for i, x in enumerate(lo)]


def wide_check():
    for op, width, sgn in ((0x0e211000, 8, 1), (0x0e213000, 8, -1),
                           (0x0e621000, 16, 1), (0x0e623000, 16, -1)):
        variable = (3 << 22) | (31 << 16) | (1 << 13) | 1023
        assert (op & ~variable) == 0x0e201000
        assert op & 1023 == 0  # Vd=Vn=V0
        assert (op >> 16) & 31 == width // 8
        narrow = 8 << ((op >> 22) & 3)
        assert narrow == width
        for v in range(-128, 128):
            for base in (-16384, 0, 16256):
                b = sx(v, narrow)
                y = base - b if op & (1 << 13) else base + b
                assert sx(y, 2 * narrow) == base + sgn * v


def costs(q):
    f, r = divmod(q, 4)
    u, d = divmod(f - 1, 2)
    old = 4 * (9 + 8 * f + 5 * r)
    cross = 5 * q + 12 + 3 * u + d + (r + 1) // 2
    return old, cross + 4 * (r > 0) - r, cross, 4 * (f + r + 3), u + 3


def reverse_cost(a, q, c=16):
    j, g = (q - 4) // c, a // 8
    assert j and a == 8 * g
    b, w = j + 1, q - c * j
    t = max((-i * q) % 4 for i in range(4))
    ld = j * ceil4(c + t) + ceil4(w) + ceil4(t)
    total = 5 * a * q // 4 + 3 * g * b + ld + 3 * b + (3 + (t > 0)) * j
    return total, g * b + j, 8 * (a * b + q + b * t)


if __name__ == "__main__":
    for q in range(1, 258):
        if q >= 4:
            share4(q)
        for c in (4, 8, 16):
            reverse(q, c)
    for q in range(4, 34):
        for s in (1, 2, 3):
            for tail in range(q):
                residual(q, s, tail)
    residual(217, 2, 1)
    sign_check()
    wide_check()
    for q in (4, 5, 7, 8, 64, 217, 256):
        print(q, *costs(q))
    assert reverse_cost(256, 255) == (83324, 527, 35192)
    assert reverse_cost(296, 217)[0] == 82007
    old, _, group, *_ = costs(217)
    assert 302 * (old // 4) + 14 == 134706
    assert 82007 + group + old // 2 + 4 == 84080
    assert 82007 + group + 435 + ceil4(435) + 2 + 5 + 3 * 26 + 1 + 1 == 83815
    print("OK, q=1..257, reverse widths 4/8/16, short tails, A32, ST2/ST4 and wide checks")
