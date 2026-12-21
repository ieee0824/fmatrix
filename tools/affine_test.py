"""Independent encoder for the biased byte dot product on the virtual ARM."""
from random import Random
from struct import pack


def verify_affine(call, proc):
    rng = Random(433)
    for k in (1, 3, 4, 5, 63, 64, 65, 128, 133, 784, 8192):
        m, n = (3, 5) if k < 8192 else (2, 2)
        bias = ([-383, 383, 128][:m] + [-383, 383, 0, 128, 44][:n])
        exps = [i-2 for i in range(m+n)]
        rows = [[rng.randint(-128, 127) for _ in range(k)] for _ in bias]
        if k == 8192:
            rows = [[-128 if b < 0 else 127] * k for b in bias]
            rows[0][1] += 1
        meta = b"".join(pack("<hhi", e, b, sum(r)+(k*b if i < m else 0))
                        for i, (e, b, r) in enumerate(zip(exps, bias, rows)))
        data = bytearray()
        for mat in (rows[:m], rows[m:]):
            for i in range(0, len(mat), 2):
                for l in range(0, k, 4):
                    for r in range(i, i+2):
                        for t in range(l, l+4):
                            data.append(mat[r][t] & 255 if r < len(mat) and t < k else 0)
        expected = []
        for i in range(m):
            for j in range(m, m+n):
                z = sum((x+bias[i])*(y+bias[j]) for x, y in zip(rows[i], rows[j]))
                expected.append(z*2.0**(exps[i]+exps[j]))
        for mode in [29, 30]:
            request = pack("<6I", mode, m, k, n, 2, 0) + meta + data
            reply = call(proc, 2, request)
            assert reply[16:] == pack(f"<{m*n}f", *expected), (mode, k)
            if k == 65:
                call(proc, 2, request[:-1], 4)
                call(proc, 2, request+b"!", 4)
                for pos, data_bad in [(24, pack("<h", -149)), (24, pack("<h", 110)),
                                      (26, pack("<h", 384)), (28, pack("<i", 0x7fffffff)),
                                      (24+len(meta)+2*64+1, b"\x01")]:
                    call(proc, 2, request[:pos]+data_bad+request[pos+len(data_bad):], 4)
    print("verified affine8 offsets, raw integer corrections, k=1..8192 and invalid metadata", flush=True)
