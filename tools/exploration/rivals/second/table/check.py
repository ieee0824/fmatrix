"""Signed centered subsets and a movable three-block correction, n=18.

Default check only needs the standard library. No timing or build step.
"""
from collections import Counter
from itertools import combinations
from random import Random
from sys import argv

N = 18
W = [8] + [7]*8
W *= 2
START = [sum(W[:i]) for i in range(N)]
BLOCK = [i for i, w in enumerate(W) for _ in range(w)]
MASK = [((1 << w)-1) << s for w, s in zip(W, START)]
HALF = [sum(1 << (w-1) for w in W[:i]) for i in range(N)]
H = [24 - W[(i+1) % N] - W[(i+2) % N] for i in range(N)]
LEFT = [4 if H[i] == 9 or W[(i+3) % N] == 8 else 5 for i in range(N)]
RIGHT = [H[i]-1-LEFT[i] for i in range(N)]
MID = [[(i+t) % N for t in range(3)] for i in range(N)]
MIDMASK = [sum(MASK[j] for j in js) for js in MID]
ORDER = [sorted(js, key=lambda j: W[j]) for js in MID]
ONE = sum(1 << (12*c) for c in range(4))
MOD = 1 << 49


def bits(m):
    while m:
        v = m & -m
        yield v.bit_length()-1
        m ^= v


def G(k):
    return 0 if k <= 1 else (k-2)*(1 << (k-1))+1


def lower_bounds():
    lower = []
    for n in range(16, 22):
        a = max(0, 7*n-128)
        s, r = divmod(3*128, n)
        extra = (n-r)*G(24-s) + r*G(23-s)
        lower.append(4096-113*n+17*a+extra)
    assert min(lower) == 2128
    for h, expected in [(8,22), (9,30), (10,46), (11,62), (12,63)]:
        # Six bits at each end suffice for the matching bound.
        # Map bit length to occupied extent outwards from the middle.
        match = {}
        def visit(x, seen):
            for y in range(1,64):
                if y in seen or x.bit_length()+y.bit_length() > h:
                    continue
                if x.bit_count()+y.bit_count() < h-8:
                    continue
                seen.add(y)
                if y not in match or visit(match[y], seen):
                    match[y] = x
                    return True
            return False
        for x in range(1,64):
            visit(x, set())
        assert len(match) == expected
    return lower


def layout(equal=False):
    # Every outside mask is an absolute 128-bit support, indexed by the
    # first block of the chosen middle triple.  Empty comes first.
    groups, index, tag, physical = [], [], [], 1280
    for j, js in enumerate(MID):
        left, right = (j-1) % N, (j+3) % N
        k = 24 - sum(W[b] for b in js)
        a, b = LEFT[left], RIGHT[j]
        items = [0]
        end = START[left] + W[left]
        items += [m << (end-a) for m in range(1,1 << a)]
        items += [m << START[right] for m in range(1,1 << b)]
        for size in range(1,k):
            for x in range(1,1 << size,2):
                for y in range(1, 1 << (k-size)):
                    items.append((x << (end-size)) | (y << START[right]))
        assert len(items) == (1 << a) + (1 << b) - 1 + G(k)
        assert len(items) == len(set(items)) and physical % 4 == 0
        groups.append(items)
        index.append({m: t for t,m in enumerate(items)})
        for lo in range(0, len(items), 32):
            tag.append((j, physical + lo))
        physical += len(items)
    expected = {32:4, 48:2, 52:12} if equal else {32:6, 52:10, 68:2}
    assert Counter(map(len, groups)) == expected
    assert len(tag) == 32 and physical == 2128
    return groups, index, tag


GROUPS, INDEX, TAG = layout()
FIRST = [next(i for i,(j,_) in enumerate(TAG) if j == b) for b in range(N)]


def build(b):
    v = [sum(x << (12*c) for c,x in enumerate(row)) for row in b]
    totals, values, desc64, desc32 = [], [], [], []
    adds = 0
    # A half table stores D(u)=T-2*sum(u), where the top bit of u is zero.
    for i, w in enumerate(W):
        total = sum(v[START[i]:START[i]+w])
        totals.append(total)
        adds += w-1
        assert len(values) == HALF[i]
        values.append(total)
        for u in range(1, 1 << (w-1)):
            k = (u & -u).bit_length()-1
            values.append(values[HALF[i]+(u & (u-1))] - 2*v[START[i]+k])
            adds += 1
    assert len(values) == 1280 and adds == 1372
    pairs = [totals[2*i] + totals[2*i+1] for i in range(9)]
    adds += 9
    for j, items in enumerate(GROUPS):
        total = (pairs[j//2] + totals[(j+2) % N] if j % 2 == 0
                 else totals[j] + pairs[((j+1) % N)//2])
        adds += 1
        assert total == sum(totals[i] for i in MID[j])
        # The packed bias and rounding are counted separately from vector sums.
        u = total + 4096*ONE
        high = (u + (1 << 45)) >> 46
        assert 0 <= high < 8
        start = len(values)
        for pos, e in enumerate(items):
            if not pos:
                p = u - (high << 46)
            else:
                r = (e & -e).bit_length()-1
                prev = INDEX[j][e & (e-1)]
                # Outside masks can be filled in ascending population order.
                if prev < pos:
                    p = values[start + prev] + 2*v[r]
                else:
                    # An alternate one-bit predecessor is guaranteed earlier.
                    r = next(r for r in bits(e) if INDEX[j][e ^ (1 << r)] < pos)
                    p = values[start + INDEX[j][e ^ (1 << r)]] + 2*v[r]
                adds += 1
            assert p == u - (high << 46) + 2*sum(v[r] for r in bits(e))
            values.append(p)
            if pos % 32 == 0:
                assert TAG[len(desc64)] == (j, start + pos)
                base = [HALF[m] for m in ORDER[j]]
                desc64.append(sum(x << (11*t) for t,x in enumerate(base))
                              | ((start+pos) << 33) | (high << 45))
                desc32.append(sum((x >> 6) << (5*t) for t,x in enumerate(base))
                              | (((start+pos-1280) >> 2) << 15) | (high << 23))
    assert len(values) == 2128 and adds == 2229
    assert max(desc32) < 1 << 26 and max(desc64) < 1 << 48
    assert all(-(1 << 47) <= u < 1 << 47 for u in values)
    # A two-byte prefix supports an unaligned signed 8-byte read, then ASR 16.
    data = b'\xfe\xab' + b''.join(u.to_bytes(6, 'little', signed=True) for u in values)
    loaded = [int.from_bytes(data[i:i+8], 'little', signed=True) >> 16
              for i in range(0, len(data)-2, 6)]
    assert loaded == values and len(data) == 12770
    return loaded, desc64, desc32


def encode(x, last, support):
    i = BLOCK[x]
    span = (BLOCK[last] - i) % N + 1
    assert 3 <= span <= 5
    j = i
    if span == 5 or (span == 4 and START[i]+W[i]-x <= LEFT[i]):
        j = (i+1) % N
    e = support & ~MIDMASK[j]
    z = INDEX[j][e]
    tag = FIRST[j]+(z >> 5)
    word = (tag << 27) | ((z & 31) << 19)
    for t, m in enumerate(ORDER[j]):
        u = (support & MASK[m]) >> START[m]
        if u >> (W[m]-1):
            u ^= (1 << W[m])-1
        else:
            word |= 1 << (24+t)
        word |= u << (6*t)
    assert 0 <= word < 1 << 32
    return word, span, j, z


def decode(word, state):
    data, full, compact = state
    tag = word >> 27
    z, r = full[tag], compact[tag]
    bases = [(z >> (11*t)) & 2047 for t in range(3)]
    ext = (z >> 33) & 4095
    high = z >> 45
    assert bases == [((r >> (5*t)) & 31) << 6 for t in range(3)]
    assert ext == 1280 + (((r >> 15) & 255) << 2) and high == r >> 23
    acc = data[ext + ((word >> 19) & 31)] + (high << 46)
    for t, base in enumerate(bases):
        v = data[base + ((word >> (6*t)) & (127 if t == 2 else 63))]
        acc += -v if (word >> (24+t)) & 1 else v
    assert acc % 2 == 0
    total = (acc % MOD) >> 1
    return [((total >> (12*c)) & 4095) - 2048 for c in range(4)]


def check(exhaustive=False, actual_tags=32):
    print("lower bounds n=16..21", lower_bounds())
    rng = Random(1241)
    mats = [ [[rng.randrange(-128,128) for _ in range(4)] for _ in range(128)],
             [[-128,127,127 if r%2 else -128,-128] for r in range(128)],
             [[127,-128,(109*r+53)%256-128,127] for r in range(128)] ]
    states = [build(b) for b in mats]
    used, per_span = set(), Counter()
    def run(cols):
        support = sum(1 << x for x in cols)
        assert support.bit_count() == len(cols) == 16
        code, span, j, z = encode(cols[0], cols[-1], support)
        used.add((j,z))
        per_span[span] += 1
        for b, state in zip(mats, states):
            expected = [sum(b[x][c] for x in cols) for c in range(4)]
            assert decode(code, state) == expected
        return j,z
    # Force each correction at least once, including each descriptor's last slot.
    for j, items in enumerate(GROUPS):
        origin = START[(j-1) % N]
        key = lambda x: (x-origin) % 128
        central = sorted(bits(MIDMASK[j]), key=key)
        for z,e in enumerate(items):
            # A one-sided correction can be longer than 24-S. Trim the
            # opposite end of the middle triple, retaining an occupied
            # extent one beyond its competing cutoff.
            active = central
            i = (j-1) % N
            if e and not (e & MASK[i]):
                active = central[W[j] - (LEFT[j]+1):]
            elif e and not (e & MASK[(j+3) % N]):
                trim = W[(j+2) % N] - (RIGHT[i]+1)
                active = central[:len(central)-trim]
            assert len(active) >= 16-e.bit_count()
            cols = list(bits(e)) + [active[-1]] + active[:15-e.bit_count()]
            cols.sort(key=key)
            assert key(cols[-1])-key(cols[0]) <= 23
            assert run(cols) == (j,z)
    assert len(used) == 848
    for x in range(128):
        offsets = (combinations(range(1,24),15) if exhaustive else
                   [range(1,16), range(9,24)] +
                   [sorted(rng.sample(range(1,24),15)) for _ in range(12)])
        for seq in offsets:
            run([x]+[(x+d)%128 for d in seq])
    print("corrections", len(used), "tags", actual_tags, "span", dict(sorted(per_span.items())))
    print("rows", sum(per_span.values()), "right matrices", len(states),
          "entries", 2128, "bytes with 32/64-bit tags", 12770+4*actual_tags, 12770+8*actual_tags)


if __name__ == '__main__':
    check('--exhaustive' in argv)
