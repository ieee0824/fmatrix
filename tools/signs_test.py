"""Independent wire encoder and integer oracle for signed ternary products."""
from random import Random
from struct import pack, unpack


def verify_signs(call, proc):
    rng = Random(37)

    def encode(data):
        return pack(f"<{len(data)}I", *data)

    for k, mixed in [(1, 0), (1, 1), (16, 16), (31, 1), (32, 0), (33, 0), (36, 1),
                     (36, 2), (36, 28), (36, 29), (63, 1), (64, 2), (65, 31),
                     (128, 33), (246, 94), (256, 0), (992, 992), (1024, 1024), (8192, 1)]:
        m, n = (5, 7) if k < 300 else (1, 2)
        w = (k + 31) // 32
        pad = w * 32 - k
        zero_cols = set(rng.sample(range(k), mixed))
        rows = [[rng.choice((-1, 1)) for _ in range(k)] for _ in range(m + n)]
        for z in zero_cols:
            for row in rng.sample(rows, rng.randint(1, len(rows))):
                row[z] = 0
        dots = [sum(x*y for x, y in zip(a, b)) for a in rows[:m] for b in rows[m:]]
        expected = pack(f"<{m*n}f", *dots)
        for mode in (26, 27):
            data = [mode, m, k, n, 1, 0]
            extra = w
            order = range(k)
            if mode == 27:
                data.append(mixed)
                data.extend(sum(1 << (i % 32) for i in zero_cols if i // 32 == j) for j in range(w))
                order = sorted(range(k), key=lambda i: i not in zero_cols)
                extra = 0 if mixed <= pad else (mixed+31)//32
            for row in rows:
                sign = sum(1 << j for j, i in enumerate(order) if row[i] < 0)
                zero = sum(1 << j for j, i in enumerate(order) if row[i] == 0)
                bitstring = sign | (zero << (w * 32 if extra else k))
                data.extend((bitstring >> (32 * j)) & 0xffffffff for j in range(w+extra))
            packet = encode(data)
            reply = call(proc, 2, packet)
            assert reply[16:] == expected, (mode, k, mixed, dots, unpack(f"<{m*n}f", reply[16:]))
            if k in (36, 65):
                call(proc, 2, packet[:-1], 4)
                call(proc, 2, packet+b'1', 4)
                if mode == 27:
                    call(proc, 2, encode(data[:6]+[mixed+1]+data[7:]), 4)
                    if mixed < pad:
                        call(proc, 2, encode(data[:-1]+[data[-1] | 0x80000000]), 4)
    print("verified sign and zero masks, 31-word accumulation, k=1..8192", flush=True)
