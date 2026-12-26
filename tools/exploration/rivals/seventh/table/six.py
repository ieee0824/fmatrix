"""Optional 6-byte check for the 28- and 32-column, register-assisted designs."""
from random import Random
from check import design, lookup, prepare


U = sum(1 << (12*i) for i in range(4))
M = (1 << 48) - 1


def pack(v):
    return sum(x << (12*i) for i, x in enumerate(v))


def half(t):
    return (t + (t & 1)*M) // 2


def access(raw, parity):
    # An actual 6-byte slot, with a fixed signed or unsigned rule per table.
    assert (raw & 1) == parity
    x = half(raw)
    b = x.to_bytes(6, 'little', signed=not parity)
    assert int.from_bytes(b, 'little', signed=not parity) == x
    return x


def main():
    rng = Random(20261227)
    checks = 0
    for n in (28, 32):
        w = n//2
        plan = design(n, w, True)
        scalar = [prepare(plan, side) for side in range(2)]
        # prepare() bounds a single component.  L has four positive weights
        # summing to U, so its bounds are the component limits times U.
        packed = [(bases, reps, (lo*U, hi*U)) for bases, reps, (lo, hi) in scalar]
        assert sum(plan['sizes']) == {28: 12224, 32: 49152}[n]
        observed = set()
        for trial in range(10):
            if trial < 2:
                rows = [[(-128, 127)[trial]]*4 for _ in range(n)]
            else:
                rows = [[rng.randrange(-128, 128) for _ in range(4)] for _ in range(n)]
                for side in (0, 1):
                    wanted = (trial >> side) & 1
                    block = rows[side*w:(side+1)*w]
                    if sum(x[0] for x in block) % 2 != wanted:
                        block[0][0] ^= 1
            b = list(map(pack, rows))
            pars = sum(b), b[w-2], b[-2]
            channels = list(zip(*rows))
            scalar_args = [(sum(col), col[w-2], col[-2]) for col in channels]
            bias = (half(sum(a*x for a, x in zip(plan['c'], pars))) + 2052*U) % M
            odd = [sum(b[i*w:(i+1)*w]) & 1 for i in (0, 1)]
            observed.add(tuple(odd))
            for k in range(16-w, w+1):
                for _ in range(4):
                    masks = [sum(1 << j for j in rng.sample(range(w), count))
                             for count in (k, 16-k)]
                    z, y = bias, 0
                    for i, m in enumerate(masks):
                        group = b[i*w:(i+1)*w]
                        x = lookup(plan, packed[i], group, pars, i, m)
                        # Keep each original component check and verify linear packing.
                        separate = [lookup(plan, scalar[i], col[i*w:(i+1)*w], args, i, m)
                                    for col, args in zip(channels, scalar_args)]
                        assert x == pack(separate)
                        sign = -1 if m >> (w-1) else 1
                        assert abs(x) <= 4080*U
                        z += sign * access(sign*x, odd[i])
                        y += sum(v for j, v in enumerate(group) if m >> j & 1)
                    target = y + 2052*U
                    assert 4*U <= target <= 4084*U
                    assert -2 <= z >> 48 <= 2
                    assert (z + (z >> 48)) & M == target
                    selected = masks[0] | (masks[1] << w)
                    for j in range(4):
                        assert ((target >> (12*j)) & 4095) - 2052 == sum(
                            v[j] for t, v in enumerate(rows) if selected >> t & 1)
                    checks += 1
        assert len(observed) == 4
    print('OK', checks, 'packed 6-byte outputs')


if __name__ == '__main__':
    main()
