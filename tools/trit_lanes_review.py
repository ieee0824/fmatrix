"""Integer and traffic checks for the K=128 readers. No build, timer or emulator.

--check uses only small synthetic panels and fixed arithmetic.
--fixtures adds the 26 development panels of trit_pilot, never the holdout.
"""
from argparse import ArgumentParser
from collections import Counter
from itertools import combinations, permutations, product
from struct import pack, unpack_from

from trit_lane import price as lane, encode_tiles, row_price
from trit_vector import price as old_four
from trit_vector_one import price as short
from trit_vector_three import price as three, wide_price as wide, suffix_traffic

TRITS = tuple(product((-1, 0, 1), repeat=4))


def signed(v):
    return v if v < 128 else v - 256


def code(x):
    a, b, c, d = x
    return (a+1) | ((b+1) << 2) | ((c+1) << 4) | ((d & 3) << 6)


def dot(u, v):
    return sum(x*y for x, y in zip(u, v, strict=True))


def exact(value, shift):
    assert value % (1 << shift) == 0
    return value >> shift


def three_masks(q):
    return signed(q), q & 12, q & 48, signed(q & 192)


def unmix(z, s):
    # V0 already contains -sum(B). Other columns have the original scales.
    u, v, w, t = z
    return u-t-(v+w), exact(v, 2)-s, exact(w, 4)-s, exact(t, 6)


def shifted(q, b, suffix=False):
    if suffix:
        g = [b[0]] + [b[j]-4*b[j-1] for j in range(1, 4)]
        assert all(-128 <= x <= 127 for x in g)
        masks = 255, 252, 240, 192
    else:
        g, masks = b, (3, 12, 48, 192)
    v = [signed(q & m)*x for x, m in zip(g, masks, strict=True)]
    for j in (3, 2, 1):
        v[j-1] += exact(v[j], 2)
    return v[0]-sum(b[:3])


def independent(first, rest):
    """Full rank of the 4x4 binary incidence matrix over the rationals."""
    rows = (first, *rest)
    return sum((-1)**sum(p[i] > p[j] for i in range(4) for j in range(i+1, 4))
               for p in permutations(range(4))
               if all(rows[i] & (1 << p[i]) for i in range(4))) != 0


def algebra():
    raw = {x:code(x) for x in TRITS}
    assert len(set(raw.values())) == 81
    # Complete signed-byte domain for the common-column method.
    for x, q in raw.items():
        for b in range(-128, 128):
            z = [128*b*v for v in three_masks(q)]
            z[0] -= 128*b
            assert unmix(z, 128*b) == tuple(128*b*t for t in x)
            assert max(map(abs, z)) <= 107*16384
        for b in product((-128, -1, 0, 1, 127), repeat=4):
            assert shifted(q, b) == dot(x, b)
        for b in product((-25, 0, 25), repeat=4):
            assert shifted(q, b, True) == dot(x, b)
    assert 26-4*(-26) == 130
    assert signed(0xc0)*(-128) == 8192 and signed(128) == -128
    assert shifted(code((0, 0, 0, 0)), (0, 0, 0, -128)) == 0
    masks = []
    for m in range(256):
        values = {x:signed(q & m) for x, q in raw.items()}
        a = values[(0,)*4]
        cols = [values[tuple(int(i == j) for i in range(4))]-a for j in range(4)]
        if all(values[x] == a+dot(x, cols) for x in TRITS):
            assert all(v == 0 or v == 4**j for j, v in enumerate(cols))
            masks.append(sum(1 << j for j, v in enumerate(cols) if v))
    assert masks == list(range(16))
    bases = sum(independent(15, z) for z in combinations(range(1, 15), 3))
    assert independent(15, (2, 4, 8)) and bases == 232
    # A true bit-7 sign bit is a nonlinear indicator. A mask either
    # preserves exactly this indicator or suppresses it entirely.
    for q, m in product(raw.values(), range(256)):
        assert (q & m)-signed(q & m) == 256*bool(q & m & 128)
    print("algebra", len(raw)*256, len(raw)*5**4, len(raw)*3**4,
          "affine masks", len(masks), "independent triples", bases)


def tile(rows):
    """Rows r, r+4, r+8, r+12 are one byte, r=0..3. Full tiles only."""
    assert len(rows) == 16
    return bytes(code([rows[i][j] for i in range(r, 16, 4)])
                 for t in range(0, 128, 4) for r in range(4) for j in range(t, t+4))


def apply(raw, b):
    """Accumulate the two independent dot chains, then subtract once."""
    assert len(raw) == 512 and len(b) == 128
    s = sum(b)
    out = [0]*16
    for r in range(4):
        z = [[-s, 0, 0, 0], [0, 0, 0, 0]]
        for j, v in enumerate(b):
            q = raw[(j//4)*16+r*4+(j%4)]
            h = z[(j//4) & 1]
            h[0] += signed(q)*v
            h[1] += (q & 12)*v
            h[2] += (q & 48)*v
            h[3] += signed(q & 192)*v
        out[r::4] = unmix([a+b for a, b in zip(*z)], s)
    assert all(abs(a) <= 16384 for a in out)
    return out


def tail(rows, b):
    """The suffix reverts to four different K indices in one row."""
    return [sum(shifted(code(x), y) for x, y in
                zip(zip(*[row[t:t+32] for t in range(0, 128, 32)]),
                    zip(*[b[t:t+32] for t in range(0, 128, 32)]))) for row in rows]


def check_rows(rows, rhs, expected):
    whole = len(rows)//16*16
    wire = encode_tiles(rows)
    assert len(wire) == len(rows)*32
    for i in range(0, whole, 16):
        raw = tile(rows[i:i+16])
        assert raw == wire[32*i:32*i+512]
        assert len(raw) == 512
        values = [apply(raw, b) for b in rhs]
        assert list(zip(*values)) == list(expected[i:i+16])
    i = whole
    while i < len(rows):
        height = max(h for h in (1, 2, 4) if i+h <= len(rows))
        for j in range(32*height):
            word, r = divmod(j//4, height)
            x = rows[i+r][4*word+j%4::32]
            assert wire[32*i+j] == code(x)
        i += height
    values = [tail(rows[whole:], b) for b in rhs]
    assert list(zip(*values)) == list(expected[whole:])


def minimum(choices):
    return ((choices-1).bit_length()+7)//8


def bounds():
    # The shifted support has bit j iff j - sum(abs(b_i)) is attainable.
    right = [1, 3, 9, 27, 81]+[-128]*123
    support = 1
    for x in map(abs, right):
        support |= (support << x) | (support << (2*x))
    assert support == (1 << 31731)-1
    # A legal alternative coding if the query is allowed to choose addresses.
    # Retain a signed row sum as well as a 26-byte code for all other B.
    for v in (-1, 0, 1):
        row = [v]*128
        digits = bytes(sum((x+1)*3**h for h, x in enumerate(row[j:j+5]))
                       for j in range(0, 128, 5))
        data = pack("<h", sum(row))+digits
        assert len(data) == 28
        assert -128*unpack_from("<h", data)[0] == dot(row, [-128]*128)
        assert [(data[2+j//5]//3**(j%5))%3-1 for j in range(128)] == row
    for m in (1, 16, 509, 4096):
        print("left bounds", m, 32*m, minimum(3**(128*m)), minimum(31731**m), 2*m)


def price_rows(m):
    q, r = divmod(m, 16)
    return (24+255*q if q else 0)+(lane(r)["total"] if r else 0)


def path3(m, n, rows):
    # Full, first and only inner panel. Last three columns, all tiles active.
    assert n >= 3 and n % 4 == 3
    sizes = [min(rows, m-i) for i in range(0, m, rows)]
    out = {}
    for key, readers in (("native", (three,)), ("four", (old_four,)),
                         ("wide", (wide,)), ("two+one", (lambda t:short(t, 2), short))):
        cost = traffic = 0
        for reader in readers:
            width = reader(1)["write"]//4
            live = min(3, width)
            if width != n:
                traffic += 128*(live+width) + 4*m*(live+width)
            for t in sizes:
                info = reader(t)
                cost += info["total"]
                traffic += info["a_read"]+info["b_read"]+4*t*live
        out[key] = (cost, traffic)
    status = suffix_traffic(m, n, rows)
    assert out["native"][1] == status["three"] and out["four"][1] == status["padded"]
    return out


def coverage(m):
    """2x2 tiles covering m rows x 3 columns for one 8-byte dot chunk."""
    done = set()
    boxes = []
    start = 0
    if m >= 3 and m % 2:
        for i in range(3):
            pair = (i, (i+1)%3)
            boxes.append((pair, pair))
        start = 3
    for i in range(start, m, 2):
        rows = i, min(i+1, m-1)
        boxes += [(rows, (0, 1)), (rows, (1, 2))]
    for rows, cols in boxes:
        done.update(product(rows, cols))
    assert done == set(product(range(m), range(3))) and len(boxes) == max(2, m)


def crossover(m):
    """Least positive reuse count giving strictly fewer total instructions."""
    q, r = divmod(m, 16)
    a, b = lane(m), row_price(m)
    assert b["total"] == price_rows(m)
    assert b["a_read"] == 32*m and b["write"] == 4*m
    assert b["b_read"] == 128*(bool(q)+bool(r))
    if not q:
        assert b["prep"] == a["prep"] and b["total"] == a["total"]
        return None
    cost = b["prep"]-a["prep"]
    gain = a["total"]-b["total"]
    assert (cost, gain) == (108*q+(18 if r else -4), 53*q+(-24 if r else 3))
    need = cost//gain+1
    assert need == (5 if q == 1 and r else 2 if not r and q < 5 else 3)
    return need


def counts():
    table = {"lane":[], "three":[],"wide":[]}
    for m in range(1, 4097):
        crossover(m)
        if lane(m)["total"] > short(m)["total"]:
            table["lane"].append(m)
        if three(m)["total"] > old_four(m)["total"]:
            table["three"].append(m)
        if three(m)["total"] < wide(m)["total"]:
            table["wide"].append(m)
        assert (wide(m)["total"] < old_four(m)["total"]) == (m >= 12)
        assert three(m, "threeMM")["total"]-three(m, "threeDot")["total"] == (
            16-20*(m//2)+24*(m%2))
    assert table["lane"] == [1, 2, 3, 6] and table["three"] == [8, 16]
    assert len(table["wide"]) == 21 and max(table["wide"]) == 43
    print("A64 exceptional heights", table)
    for m in (1, 3, 6, 8, 16, 17, 31, 32, 80, 96, 509, 4093, 4096):
        print("one", m, short(m)["total"], lane(m)["total"], price_rows(m), crossover(m))
    for m in range(1, 61):
        coverage(m)
        for n, rows in product((3, 7, 11), (1, 8, 16, 4096)):
            values = path3(m, n, rows)
            if m%12 == 0 and rows >= m:
                v, w = values["native"], values["wide"]
                q = m//12
                assert v[0]-w[0] == 24+34*q
                assert w[1]-v[1] == (848*q+512 if n == 3 else 560*q-256)
            if m == 16 and n != 11 and rows in (8, 16):
                print("three", m, n, rows, values)


def tails():
    from trit_variable_tail_one import current_price as price
    for m, n, k in product((16, 17, 31, 32, 509), (1, 2, 4), (1, 2, 3)):
        values = price(m, k, 4096, n, True)
        seen = Counter()
        for i in range(0, m, 16):
            at = min(i, m-16)
            seen.update(range(at, at+16))
        assert sorted(seen) == list(range(m))
        assert values["left_read"] == sum(seen.values())
        assert values["write"] == 4*n*sum(seen.values())
        assert max(seen.values()) == 1+(m%16 != 0)
    for direct in (False, True):
        p, q, r = [price(509, 96, 4096, n, direct)["total"] for n in (1, 2, 4)]
        print("K96 three-column tail", direct, "four", r, "two+one", p+q)
        assert (p+q < r) == direct


def few(t, h):
    """Eligible A32 modes for T nonzero trits and H nonempty groups."""
    assert h <= t <= 3*h
    if t <= 30:
        yield 10+3*t, 2+t, 0
    if h <= 28:
        yield 48+3*h, 4+h, 1
    yield 183, 32, 1


def few_price(stats):
    # The two DP states track whether the shared table has been used.
    paths = {0:(8, 0)}
    for t, h in stats:
        curr = {}
        for op, size, kind in few(t, h):
            for used, (p, left) in paths.items():
                key = used | kind
                cost = (p+op+870*(key-used), left+size)
                if key not in curr or cost < curr[key]:
                    curr[key] = cost
        paths = curr
    return min(paths.values())


def sparse(rows):
    stats = []
    for row in rows:
        h = sum(any(row[j:j+w]) for at in range(0, 128, 8)
                for j, w in ((at, 3), (at+3, 3), (at+6, 2)))
        stats.append((sum(map(abs, row)), h))
    op, size = few_price(stats)
    plain = [next(few(t, h)) for t, h in stats]
    base = 8 + sum(r[0] for r in plain) + 870*max(r[2] for r in plain)
    assert op <= base and size <= sum(r[1] for r in plain) <= 32*len(rows)
    return op, base, size


def small():
    algebra()
    bounds()
    counts()
    tails()
    assert few_price([(30, 10)]*39) == (3908, 1248)
    assert few_price([(30, 10)]*40) == (3998, 560)
    for m in range(1, 49):
        rows = [tuple((i*i+3*i*j+j+2) % 11 % 3 - 1 for j in range(128)) for i in range(m)]
        rhs = [(-128,)*128, (127,)*128, tuple(((i*19)%256)-128 for i in range(128))]
        check_rows(rows, rhs, [tuple(dot(row, b) for b in rhs) for row in rows])
    # Independent single-element perturbations meet the per-byte reading bound.
    rows = [tuple([1]*128) for _ in range(16)]
    base = tile(rows)
    for i, j in product(range(16), range(128)):
        other = list(rows)
        other[i] = (1,)*j+(-1,)+(1,)*(127-j)
        index = 16*(j//4)+4*(i%4)+j%4
        data = tile(other)
        assert data[index] != base[index]
        assert data[:index]+data[index+1:] == base[:index]+base[index+1:]


def fixtures():
    from trit_few import encode as encode_few
    from trit_pilot import cases
    from trit_one import price as one_price
    totals = Counter()
    for c in cases():
        assert c.k == 128
        check_rows(c.rows, tuple(zip(*c.b)), c.expected)
        best, base, size = sparse(c.rows)
        _, info = encode_few(c.rows, True)
        assert (best, size) == (info["total"], info["left"])
        single = one_price(c.m, all(0 not in r for r in c.rows))["total"]
        totals.update(cases=1, rows=c.m, values=4*c.m, few_opt=best, few=base, few_bytes=size,
                      few_wins=int(best < single), few_or_one=min(single, best),
                      rows_bytes=row_price(c.m)["b_read"],
                      vector=short(c.m)["total"], lane=lane(c.m)["total"], rows16=price_rows(c.m))
    assert (totals["cases"], totals["rows"], totals["values"]) == (26, 34738, 138952)
    assert totals["few_wins"] == 16
    print("development", dict(totals))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--fixtures", action="store_true")
    args = parser.parse_args()
    if args.check or not args.fixtures:
        small()
    if args.fixtures:
        fixtures()
