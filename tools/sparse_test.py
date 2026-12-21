"""Independent sparse byte encoders and integer oracles for QEMU."""
from random import Random
from struct import pack


def verify_sparse(call, proc):
    rng = Random(712)

    def words(*x):
        return pack(f"<{len(x)}I", *x)

    def half(x):
        return pack(f"<{len(x)}H", *x)

    def csr(matrix):
        ptr, col, data = [0], [], []
        for row in matrix:
            for j, v in enumerate(row):
                if v:
                    col.append(j)
                    data.append(v)
            ptr.append(len(col))
        body = words(*ptr)+half(col)+bytes(data)
        return body+bytes(-len(body) % 4)

    def stripe(rows, width):
        out = []
        for i in range(0, len(rows), width):
            for col in zip(*rows[i:i+width]):
                t = [v*256+r for r, v in enumerate(col) if v]
                out.append(len(t))
                out.extend(t)
        return out

    def mutate(packet, pos, data):
        call(proc, 2, packet[:pos]+data+packet[pos+len(data):], 4)

    for m, k, n in [(1, 1, 1), (5, 7, 3), (19, 5, 33), (33, 19, 33),
                    (128, 1, 128), (131, 3, 16), (1, 8192, 1)]:
        a, b = [[[rng.randrange(256) if rng.randint(0, 2) == 0 else 0 for _ in range(k)]
                  for _ in range(h)] for h in (m, n)]
        if m == n:
            b = a
        if m == 5:
            a[0][:2] = [10, 18]
        if k == 8192:
            a[0] = [255]*k
        want = [sum(x*y for x, y in zip(ax, by)) for ax in a for by in b]
        expected = pack(f"<{len(want)}f", *want)
        packet = words(31, m, k, n, 2, 0)+csr(a)+csr(zip(*b))
        assert call(proc, 2, packet)[16:] == expected, (31, m, k, n)
        call(proc, 2, packet[:-1], 4)
        call(proc, 2, packet+b"!", 4)
        mutate(packet, 24, words(1))
        mutate(packet, 24+4*m, words(0xffffffff))
        if m == 5:
            start = 24+4*(m+1)
            mutate(packet, start, half([k]))
            mutate(packet, start, half([1, 1]))
            mutate(packet, 28, words(0xffffffff))
        for width in (16, 32, 64, 128):
            left, right = stripe(a, width), stripe(b, width)
            variants = [(0, right)]
            if m == n:
                variants.append(((m+width-1)//width, []))
            for shared, suffix in variants:
                packet = words(32, m, k, n, 1, 0, width, len(left), shared)+half(left+suffix)
                assert call(proc, 2, packet)[16:] == expected, (32, m, k, n, width, shared)
                if m == 5:
                    for bad in (0, 8, 24, 129, 256):
                        mutate(packet, 24, words(bad))
                    mutate(packet, 28, words(len(left)-1))
                    mutate(packet, 32, words(1))
                    mutate(packet, 36, half([width+1]))
                    mutate(packet, 38, half([0]))
                    mutate(packet, 38, half([255+256]))
                    call(proc, 2, packet[:-2], 4)
                    call(proc, 2, packet+bytes(2), 4)
    print("verified CSR8 and 16..128 sparse tiles, shared operands, invalid lengths, indices and k=8192", flush=True)
