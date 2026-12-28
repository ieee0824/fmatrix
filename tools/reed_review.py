"""Reservation and in-place checks for ordered 128-column ID streams.

Standard Python only. No timing. Fixture mode reads the local training frames.
"""
import argparse
import csv
from collections import Counter, defaultdict
from itertools import product
from pathlib import Path


RESULTS = Path(__file__).resolve().parents[1]/"results/row-order"


def zero_cost(z, cap=255):
    """Bytes emitted by greedy or cross on z empty residuals."""
    return 2*(z//cap)+min(2, z % cap)


def guaranteed(m, t, *, block=0):
    """Savings implied by the total count alone, assuming signed headers."""
    if block:
        assert 1 <= block <= 255
        return max(0, m-3*t-2*((m+block-1)//block))
    u = max(0, m-3*t-2)
    return u-2*(u//255)-int(u % 255 == 254)


def from_empty(widths, block=0):
    saved = z = 0
    for i, t in enumerate(widths):
        if t or block and i % block == 0:
            saved += z-zero_cost(z)
            z = 0
        if not t:
            z += 1
    return saved+z-zero_cost(z)



def width_cost(widths, block=0):
    """Sharp worst length of greedy for fixed row widths and unknown ID equality."""
    if 128 in widths:
        return sum(widths)+len(widths)
    i, total = 0, 0
    while i < len(widths):
        end = min(len(widths), i+block-i % block) if block else len(widths)
        t = widths[i]
        j = i+1
        while j < end and widths[j] == t:
            j += 1
        r = j-i
        if t == 0:
            total += zero_cost(r)
        elif t == 1:
            total += r+(r+1)//2
        elif t <= 8:
            total += r*t+(r+3)//4
        else:
            total += r*(t+1)
        i = j
    return total


def naive_in_place():
    """Canonical counterexample to reusing a compressed two-sided source."""
    rows = (b"a", b"b", b"c", b"d", b"efgh")
    # Four width-one tail fields first, then one complete word at the low end.
    src = bytearray(b"efgh"+bytes([4])+b"d\1c\1b\1a\1")
    assert src[-2::-2][:4] == b"abcd"
    src[:4] = b"".join(rows[:4])
    assert src[:4] != rows[4]


def encode_counts(widths, equal, block=0, keep_zeros=False):
    """Lengths, byte movement, and group types without reading any actual ID."""
    m, i = len(widths), 0
    lo = hi = groups = copies = count = 0
    fees = 0
    if 128 in widths:
        return dict(size=m+sum(widths), move=0, hi=m+sum(w % 4 for w in widths),
                    groups=m, repeats=0, kept=sum(widths), scan=sum(13+5*w-w//4 for w in widths))
    while i < m:
        end = min(m, i+block-i % block) if block else m
        n, w = 1, widths[i]
        if keep_zeros and w == 0:
            end = m
        groups += 1
        if w <= 8:
            while i+n < end and n < 255 and equal[i+n]:
                assert widths[i+n] == w
                n += 1
        if n >= 2:
            copies += 1
            count += w
            lo += w//4*4
            hi += 2+w % 4
            fees += 14+5*w-3*(w//4)+3*n
        else:
            if 1 <= w <= 8:
                while i+n < end and n < 4 and widths[i+n] == w:
                    n += 1
            count += n*w
            tail = 0 if (n*w) % 4 == 0 else n*(w % 4)
            lo += n*w-tail
            hi += 1+tail
            if w > 8 or (n == 1 and w < 4):
                fees += 13+5*w-w//4
            else:
                fees += 8+6*n+17*((n*w-tail)//4)+5*tail
        i += n
    assert lo+hi == groups+copies+count
    return dict(size=lo+hi, move=hi if lo+hi<m+sum(widths) else 0, hi=hi,
                groups=groups, repeats=copies, kept=count, scan=fees)


def iterbits(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length()-1
        mask ^= bit


def predict_recipe(targets, pairs):
    """Mimic low-frequency recycling and the omitted last intersection.

    Start with the residual columns, i.e. complements have already been applied.
    A real implementation would tap QuickSized as each column passes by.
    """
    m = len(targets)
    chunks = [bytearray((m+7)//8) for _ in range(128)]
    for i, word in enumerate(targets):
        for j in iterbits(word):
            chunks[j][i//8] |= 1 << (i % 8)
    cols = [int.from_bytes(buf, "little") for buf in chunks]
    active, different, rare = 0, 1, 0
    counts = bytearray(m)
    nonzero_leaves = 0
    for j, x in enumerate(cols):
        if not x:
            continue
        nonzero_leaves += 1
        active |= x
        different |= x ^ (x << 1)
        if x.bit_count() < 11:
            for i in iterbits(x):
                counts[i] += 1
                rare += 1
            cols[j] = 0
    for h, (a, b) in enumerate(pairs, 1):
        x, y = cols[a], cols[b]
        assert (x & y).bit_count() >= 11
        if h < len(pairs):
            z = x & y
            cols[a] = x ^ z
            cols[b] = y ^ z
            cols.append(z)
        else:
            # One term on the union, even if both children were present.
            cols[a], cols[b] = x | y, 0
    final_columns = 0
    for x in cols:
        if x:
            final_columns += 1
            for i in iterbits(x):
                counts[i] += 1
    eq = bytearray([1])*m
    for i in iterbits(different & ((1 << m)-1)):
        eq[i] = 0
    assert active.bit_count() == sum(t > 0 for t in counts)
    assert rare <= 1280
    stats = dict(rare=rare, initial_words=nonzero_leaves*((m+63)//64),
                 final_words=final_columns*((m+63)//64))
    return counts, eq, stats



def verify_ratios():
    """Use unpriced trailing ordinary packets on the competing path.

    No row labels are used; every positive run-length word is realizable
    using two different IDs in alternation at a given width.
    """
    for w in range(1, 9):
        kind = 5*w-3*(w//4)
        rep = 14+kind
        r255 = rep+3*255
        ordinary = [0]
        for n in range(1, 5):
            g = 8+6*n+5*w*n-3*((n*w)//4 if n*w % 4 == 0 else n*(w//4))
            ordinary.append(min(g, n*(13+5*w-w//4)))

        def same(n):
            q, r = divmod(n, 255)
            return q*r255+(ordinary[r] if r < 2 else rep+3*r)

        # Independently check the closed form on initial and periodic ranges.
        h = [0]
        for i in range(1, 520):
            candidates = [h[i-j]+ordinary[j] for j in range(1, min(4, i)+1)]
            candidates += [h[i-j]+rep+3*j for j in range(2, min(255, i)+1)]
            h.append(min(candidates))
            assert h[i] == same(i)

        def competing(b, n, c):
            if b+n == c:
                return 0
            if c > n:
                return None
            if not b:
                return same(n-c)
            return min(ordinary[b+x]+same(n-c-x) for x in range(min(4-b, n-c)+1))

        def method(which, a, n):
            cost = 0
            if which == 0 and a:
                if a+n <= 3:
                    return 0, a+n
                n -= 4-a
                cost += ordinary[4]
            elif n == 1 or (which == 2 and n == 2 and w in (1, 2) and a == 1):
                return (0, a+n) if a+n < 4 else (ordinary[4], 0)
            else:
                cost = ordinary[a]
            return cost+same(n)-ordinary[1]*(n % 255 == 1), int(n % 255 == 1)

        options = [(b, n, c, competing(b, n, c)) for b in range(4)
                   for n in range(1, 261) for c in range(4)]
        for b, n, c, price in options:
            if n >= 6:
                assert competing(b, n+255, c) == price+r255
        for which, (num, den) in enumerate((
                (ordinary[4], rep+12),
                ((61,49),(38,33),(91,83),(429,425),(929,918),(477,470),(979,962),(909,901))[w-1],
                ((55,49),(71,66),(91,83),(429,425),(929,918),(477,470),(979,962),(909,901))[w-1])):
            for n in range(6, 261):
                for a in range(4):
                    cost, k = method(which, a, n)
                    assert method(which, a, n+255) == (cost+r255, k)
            graph = {}
            for a in range(4):
                for b, n, c, theirs in options:
                    if theirs is None:
                        continue
                    ours, k = method(which, a, n)
                    ij = 4*a+b, 4*k+c
                    graph[ij] = max(graph.get(ij, -10**9), den*ours-num*theirs)
            dist = [-10**9]*16
            dist[0] = 0
            for _ in range(16):
                old = dist[:]
                for (i, j), delta in graph.items():
                    if old[i] > -10**9:
                        dist[j] = max(dist[j], old[i]+delta)
            assert old == dist, (w, which, old, dist)
            for (i, j), delta in graph.items():
                if dist[i] > -10**9:
                    assert dist[i]+delta <= dist[j]
            worst = max(z+den*ordinary[i//4]-num*ordinary[i % 4] for i, z in enumerate(dist))
            assert worst == 0, (w, which, worst)
    print("ratios: 3 rules, 8 widths, 16 states, n=1..260")


def check():
    verify_ratios()
    # Exhaust all distributions of two zero runs, including lengths above the cap.
    for a in range(511):
        for b in range(511):
            z = a+b
            low = guaranteed(z+1, 1)
            assert z-zero_cost(a)-zero_cost(b) >= low
            if a == 2:
                assert z-zero_cost(a)-zero_cost(b) == low
    naive_in_place()
    # Ending a block can be good or bad, even with exactly the same widths.
    for seq, good, broken in (((b"abcdefgh",)+(b"ijklmnop",)*4, 216, 108),
                              ((b"abcdefgh",)*2, 54, 96)):
        rows = (b"",)*31+seq
        eq = [False]+[x == y for x, y in zip(rows, rows[1:])]
        assert encode_counts(bytes(map(len, rows)), eq)["scan"] == 14+3*31+good
        assert encode_counts(bytes(map(len, rows)), eq, 32)["scan"] == 14+3*31+broken
    zeros = [0]*10000
    assert encode_counts(zeros, [True]*10000, 32, keep_zeros=True)["size"] == 80
    assert guaranteed(10000, 0) == 9920
    assert guaranteed(10000, 0, block=32) == 9374
    trials = 0
    for m in range(1, 8):
        for rows in product((b"", b"A", b"B", b"AB", b"BC"), repeat=m):
            lens = bytes(map(len, rows))
            eq = [False]+[a == b for a, b in zip(rows, rows[1:])]
            for block in (0, 3):
                estimate = encode_counts(lens, eq, block)
                low = guaranteed(m, sum(lens), block=block)
                assert low <= from_empty(lens, block) <= m+sum(lens)-width_cost(lens, block)
                assert width_cost(lens, block) >= estimate["size"]
            trials += 1
    # Final OR changes length by one exactly where both children survive.
    # It would be wrong to infer row equality from that OR.
    targets = [3]*11+[1, 2, 4, 0]
    lens, eq, info = predict_recipe(targets, [(0, 1)])
    assert lens == b"\1"*14+b"\0" and not any(eq[-4:]) and info["rare"] == 1
    # Total before any expansion counts 128, a valid unsigned escape.
    unsigned = [0]*1000 + [128]
    assert encode_counts(unsigned, [False]*1001)["size"] == 1129
    print("small cases", trials, "two-run allocations", 511**2)



def optimal_size(lengths, equal):
    """Canonical cross size from equality and widths, without original IDs."""
    from ribbon_oracle import decide
    fake, token = [], 1
    for t, eq in zip(lengths, equal):
        if not eq:
            token ^= 1
        fake.append(bytes([token])*t)
    steps = decide(fake, lengths, "cross")
    low_in = high_in = low_out = high_out = positive = 0
    for i, step in enumerate(steps):
        n, t = step.n, step.w
        low_in += n*(t & ~3)
        high_in += n*(1+t % 4)
        if step.kind == "repeat":
            low_out += t & ~3
            high_out += 2+t % 4
        elif step.kind == "cross":
            low_out += t*n
            high_out += 1
        else:
            low_out += n*(t & ~3)
            high_out += 1+n*(t % 4)
        assert high_out <= high_in
        if i+1 < len(steps):
            positive = max(positive, low_out-low_in)
    assert positive <= high_in-high_out
    assert low_in+high_in == len(lengths)+sum(lengths)
    return low_out+high_out, sum(s.scan for s in steps), positive


def align(n):
    return (n+7)//8*8


def read(path):
    with path.open() as f:
        return list(csv.DictReader(f))


def fixtures(verbose=False):
    from ribbon_oracle import FIXTURES, unpack_frame

    plans = {(r["case"], r["method"]): r for r in read(RESULTS/"ribbon/plans.csv")}
    groups = defaultdict(Counter)
    for row in read(RESULTS/"sprout/cases.csv"):
        key = row["case"]
        band = row["band"]
        if band.startswith("piece"):
            band = "piece"
        elif band not in ("public", "columns"):
            band = "other"
        p = unpack_frame((FIXTURES/(key+".pmm1")).read_bytes(), row)
        widths, eq, stats = predict_recipe(p.targets, p.pairs)
        m, t, header = len(widths), sum(widths), len(p.prefix)
        assert widths == bytes(map(len, p.rows)) and t == int(row["hint"])
        assert eq == bytes([0]+[a == b for a, b in zip(p.rows, p.rows[1:])])
        assert header+m+t == int(plans[key, "plain"]["left_B"])
        out = Counter(stats)
        out.update(m=m, t=t, base=header+m+t)
        size, fee, damage = optimal_size(widths, eq)
        assert size+header == int(plans[key, "cross"]["left_B"])
        assert fee == int(plans[key, "cross"]["scan"])
        allocated = align(header+m+t)+24+32+(align(header+size) if size<m+t else 0)
        out.update(cross=header+size, optimal=fee, aliased=int(damage>0),
                   deficit=damage, clasp=allocated)
        hybrid = encode_counts(widths, eq, 32, keep_zeros=True)
        out.update(z32scan=hybrid["scan"], z32size=header+hybrid["size"])
        for block in (0, 32):
            res = encode_counts(widths, eq, block)
            safe = bool(p.pairs) or t < 128
            exact = header+res["size"]
            gap = header+m+t-exact
            low = guaranteed(m, t, block=block) if safe else 0
            empty = from_empty(widths, block) if 128 not in widths else 0
            width = m+t-width_cost(widths, block)
            assert 0 <= low <= empty <= width <= gap
            if not block:
                ref = plans[key, "greedy"]
                assert (exact, res["scan"], res["groups"], res["repeats"], res["kept"]) == tuple(
                    int(ref[f]) for f in ("left_B", "scan", "groups", "repeats", "terms"))
            reserve32 = guaranteed(m, t, block=32) if safe else 0
            vals = dict(exact=exact, saved=gap, low=low, zeros=empty, moved=res["move"],
                        arm32=32+align(header+m+t-reserve32),
                        movement32=res["move"] if gap > reserve32 else 0,
                        scan=res["scan"], stops=int(gap > 0), still=int(gap > low),
                        rem_move=res["move"] if gap > low else 0,
                        z_move=res["move"] if gap > empty else 0,
                        width=width, w_move=res["move"] if gap > width else 0,
                        eligible=int(safe), saved_terms=t-res["kept"])
            out.update({("b_" if block else "")+a: b for a, b in vals.items()})
        if verbose:
            print(key, *(out[k] for k in ("base", "saved", "low", "zeros", "moved", "b_saved",
                                           "b_low", "b_zeros", "b_moved", "scan", "b_scan")))
        groups[band].update(out)
        groups["all"].update(out)
    assert len(read(RESULTS/"sprout/cases.csv")) == 42
    assert groups["all"]["exact"] == 2524313
    assert groups["all"]["clasp"] == 4005632
    assert groups["all"]["arm32"] == groups["all"]["b_arm32"] == 2592528
    assert groups["all"]["b_scan"] == 13952793
    assert groups["all"]["scan"] == 13924525
    print("field all public columns piece other")
    for field in groups["all"]:
        print(field, *(groups[g][field] for g in ("all", "public", "columns", "piece", "other")))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--verbose", action="store_true")
    args = cli.parse_args()
    if args.check or not args.fixtures:
        check()
    if args.fixtures:
        fixtures(args.verbose)
