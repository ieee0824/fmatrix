"""Exact local sign changes on shortest signed prefix products. No timing."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from pathlib import Path
from random import Random

from turns_rival_bound import interval

ROOT = Path(__file__).resolve().parents[1] / "results/row-order/overlap"
WORD = (1 << 32) - 1
ODD = 0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def mark(x):
    """Same tie choice as turnMark: pair transitions from low to high."""
    d = x ^ (x >> 1)
    s = ((d + (d & ~(d << 1) & ~ODD)) ^ ODD) & d
    return s, d & ~(s | (s >> 1))


def extremes(x, k, f, s):
    """Two directed messages per site. No recurrence over the columns."""
    mask = (1 << k) - 1
    interior = mask & ~1
    d = x ^ (x >> 1)
    left_zero = (d & ~s) << 1

    def reverse(v):
        return int(format(v, f"0{k}b")[::-1], 2)

    back = reverse(d)
    second = ((back + (back & ~(back << 1) & ~ODD)) ^ ODD) & back
    right_zero = reverse(back & ~second)
    neutral = (left_zero << 1) & (right_zero >> 1)

    def force(v):
        l = (v & ~left_zero) << 1
        r = (v & ~right_zero) >> 1
        return ((l & r) | (v & (l | r | neutral))) & interior

    # The complement v=~x supplies the fixed terminal at bit k as a
    # vote for zero. Its high bits are masked after the right shift.
    lo = force(x) | (x & 1)
    hi = (interior & ~force(~x)) | (x & 1)

    def negatives(u):
        return (f - x.bit_count() + (u >> 1).bit_count()) // 2

    return lo, hi, negatives(lo), negatives(hi)


def moves(s, e):
    return (s | (e << 1)) & ((s | e) >> 1)


def change(s, e, starts):
    """Flip all the selected pairs. Only batch starts in the same direction."""
    return s ^ (starts | (starts << 1)), e ^ ((starts >> 1) | (starts << 1))


def take(w, count):
    picked = 0
    while w and count:
        picked |= w & -w
        w &= w - 1
        count -= 1
    return picked, count


def repair(x, s, e, f, n):
    """Return the new decomposition, the negative count and work statistics.

    The two nearest residue targets are sufficient. If the first attempt
    fails the second uses the original masks, not the intermediate ones.
    """
    t, r = n & 3, f & 3
    if t <= r:
        return s, e, n, 0, 0
    rounds = attempted = 0
    for delta in sorted((r - t, 4 - t), key=abs):
        if not 0 <= n + delta < f:
            continue
        a, b, need = s, e, abs(delta)
        while need:
            rounds += 1
            eligible = moves(a, b)
            u = x ^ a
            eligible &= ~u if delta > 0 else u
            if not eligible:
                break
            starts, need = take(eligible, need)
            a, b = change(a, b, starts)
            attempted += starts.bit_count()
        if not need:
            return a, b, n + delta, rounds, attempted
    return s, e, n, rounds, attempted


def delayed(x, s, e, f, n, once=False):
    """Retain the original form on failure. H records only the changed columns."""
    t, r = n & 3, f & 3
    if t <= r:
        return s, e, n
    left, right, u = s | (e << 1), (s | e) >> 1, x ^ s
    for delta in sorted((r-t, 4-t), key=abs):
        if not 0 <= n+delta < f:
            continue
        h, need = 0, abs(delta)
        for _ in range(1 if once else need):
            mask = (left ^ (h << 1)) & (right ^ (h >> 2))
            mask &= ~(u ^ h) if delta > 0 else u ^ h
            if not mask:
                break
            starts, need = take(mask, need)
            h |= starts | (starts << 1)
            if not need:
                return s ^ h, e ^ h ^ (h >> 1), n + delta
    return s, e, n


def word32(s, e, starts):
    """Independent four-limb implementation. Limb zero holds columns 0..31."""
    def read(v, j):
        return (v >> (32 * j)) & WORD if 0 <= j < 4 else 0

    m = a = b = 0
    for j in range(4):
        sj, ej, v = read(s, j), read(e, j), read(starts, j)
        left = sj | (ej << 1) | (read(e, j-1) >> 31)
        right = ((sj | ej) >> 1) | ((read(s, j+1) | read(e, j+1)) << 31)
        high = (v << 1) | (read(starts, j-1) >> 31)
        low = (v >> 1) | (read(starts, j+1) << 31)
        m |= (left & right & WORD) << (32*j)
        a |= ((sj ^ (v | high)) & WORD) << (32*j)
        b |= ((ej ^ (low | high)) & WORD) << (32*j)
    return m, a, b


def stats(x, s, e):
    u = x ^ s
    require(not (s & 1) and e == u ^ (u >> 1), "invalid canonical form")
    require(not (s & e or (s | e) & (e << 1)), "not locally optimal")
    return (s | e).bit_count(), ((s | e) & ~x).bit_count()


def verify_move(x, k, s, e, f, n):
    """Compare the whole-wave construction and each extreme against exact DP."""
    opt, lo, hi = interval(x, k)
    require(opt == f and lo <= n <= hi, "base decomposition")
    lower, upper, low, high = extremes(x, k, f, mark(x)[0])
    require((lo, hi) == (low, high), "parallel interval")
    expected = min(range(lo, hi+1), key=lambda m: (m % 4 > f % 4, abs(m-n), m))
    a, b, chosen, rounds, attempts = repair(x, s, e, f, n)
    require(expected == chosen and stats(x, a, b) == (f, chosen), "residue choice")
    require(delayed(x,s,e,f,n) == (a,b,chosen), "deferred updates")
    require(rounds <= 4 and attempts <= 3, "repair bound")
    for direction, target, expected_u in ((-1, lo, lower), (1, hi, upper)):
        a, b, now = s, e, n
        while True:
            m, u = moves(a, b), x ^ a
            w = m & (u if direction < 0 else ~u)
            if not w:
                break
            require(not (w & ((w << 1) | (w << 2))), "overlapping wave")
            aa, bb = change(a, b, w)
            require(word32(a, b, w) == (m, aa, bb), "word crossing")
            now += direction * w.bit_count()
            require(stats(x, aa, bb) == (f, now) and lo <= now <= hi, "batch")
            a, b = aa, bb
        require(now == target and x ^ a == expected_u, "wrong endpoint")


def shortest_words(x, k):
    """Enumerate every coefficient vector with u0 fixed, without a DP."""
    best, states = 2*k+1, set()
    for u in range(x & 1, 1 << k, 2):
        f = (x ^ u).bit_count() + (u ^ (u >> 1)).bit_count()
        if f < best:
            best, states = f, set()
        if f == best:
            states.add(u)
    return best, states


def geodesics(x, k):
    f, states = shortest_words(x, k)
    for u in states:
        s, e = x ^ u, u ^ (u >> 1)
        price, n = stats(x, s, e)
        require(f == price, "enumeration")
        m = moves(s, e)
        exact = sum(1 << i for i in range(1, k-1)
                    if not (e >> i & 1) and (u ^ (3 << i)) in states)
        require(m == exact, "move completeness")
        for v in states:
            d = (u ^ v).bit_count()
            a = u
            for _ in range(d // 2):
                diff = a ^ v
                candidates = moves(x ^ a, a ^ (a >> 1)) & diff & (diff >> 1)
                require(candidates, "disconnected")
                a ^= 3 * (candidates & -candidates)
                require(a in states, "left shortest set")
            require(a == v and not (d & 1), "distance")
        verify_move(x, k, s, e, f, n)
    return len(states) ** 2


def check():
    total = 0
    for k in range(1, 10):
        for x in range(1 << k):
            total += geodesics(x, k)
    print("ordered pairs of canonical shortest paths", total)
    random = Random(202612282502)
    rows = 0
    for k in range(1, 129):
        full = (1 << k) - 1
        xs = {0, full, full & ODD, full & ~ODD}
        if k <= 14:
            xs.update(range(1 << k))
        else:
            xs.update(random.getrandbits(k) for _ in range(6))
        for x in xs:
            s, e = mark(x)
            verify_move(x, k, s, e, *stats(x, s, e))
        rows += len(xs)
    for i in (30, 31, 32, 33, 62, 63, 64, 65, 94, 95, 96, 97, 126):
        x = 3 << i
        s, e = mark(x)
        require(moves(s,e) == 1 << i and word32(s,e,1 << i) == (1 << i, x, 0), "crossing")
        require(word32(x,0,1 << i) == (1 << i, s, e), "reverse crossing")
    print("rows and crossing starts", rows, 13)
    index_product = 146
    for j in range(63, 121):
        x = ((1 << j) - 1) | (42 << j)
        words, tail = divmod(x.bit_count(), 4)
        index_product += 14 + 18*words + 6*tail
        s, e = mark(x)
        require(stats(x, s, e) == (4, 3), "long prefix")
        require(delayed(x,s,e,4,3,True) == (s,e,3), "three waves necessary")
        for start in (j+4, j+2, j):
            down = moves(s, e) & (x ^ s)
            require(down == 1 << start, "single chain")
            s, e = change(s, e, down)
        require(stats(x,s,e) == (4,0), "three-wave result")
    require(index_product == 25756, "58-row comparison")
    for raw, want in (
        ("1010101", (4, 3, 0, 3, 3)),
        ("10110101", (4, 3, 3, 3, 2)),
        ("10101011", (4, 3, 3, 1, 0)),
        ("0111001010101011", (8, 2, 4, 4, 3)),
        ("01010101001011101", (8, 2, 2, 4, 2)),
    ):
        x = int(raw[::-1], 2)
        s, e = mark(x)
        f, n = stats(x, s, e)
        got = (f, n, *repair(x,s,e,f,n)[2:])
        require(got == want, raw)
        verify_move(x, len(raw), s, e, f, n)
        print(raw, got, "interval", interval(x, len(raw))[1:])


def records(path):
    with path.open() as src:
        return list(DictReader(src))


def band(r):
    return r["band"] if r["band"] in ("public", "columns") else "synthetic"


def price(rows):
    """Headroom in actual earlier instruction counts. No new time estimates."""
    insns = {(r["case"], r["phase"], r["method"]): int(r["insns"])
             for r in records(ROOT / "arm/counts.csv")}
    groups = defaultdict(Counter)
    for r in rows:
        key = r["case"]
        setup = insns[key,"setup","tuned"] - insns[key,"setup","aligned"]
        gain = insns[key,"full","aligned"] - insns[key,"full","tuned"]
        require(gain == 9*int(r["better"]), "changed ARM product")
        for group in (band(r), "all"):
            q = groups[group]
            q.update(cases=1, rows=int(r["m"]), setup=setup, gain=gain, zero=(gain==0))
            for name in ("aligned","tuned","stagger","index"):
                q["S_"+name] += insns[key,"setup",name]
                q["P_"+name] += insns[key,"full",name]
            for name in ("aligned","stagger","index"):
                # Hold the original aligned conversion fixed, with zero
                # extra instructions for repair. Other code paths can
                # have different setup costs, including lower ones.
                delta = insns[key,"setup",name] - insns[key,"setup","aligned"]
                diff = insns[key,"full",name] - insns[key,"full","tuned"]
                for uses in (1,16,128):
                    q[name+str(uses)] += delta + uses*diff > 0
                q[name+"full"] += diff > 0
    for group, q in groups.items():
        print("QEMU", group, "added setup", q["setup"], "saved per use", q["gain"],
              "no saving cases", q["zero"], "break even",
              q["setup"]//q["gain"]+1 if q["gain"] > 0 else "never")
        for name in ("aligned","tuned","stagger","index"):
            print("  setup/full", name, q["S_"+name], q["P_"+name])
        for name in ("aligned","stagger","index"):
            print("  aligned setup + tuned product wins vs", name,
                  [q[name+tag] for tag in ("1","16","128","full")])
    return groups


def summarize(r):
    from row_paths_arm import contents
    words, _ = contents(r)
    totals = Counter()
    kinds = set()
    for x, count in Counter(words).items():
        s, e = mark(x)
        f, n = stats(x, s, e)
        a, b, y, rounds, steps = repair(x, s, e, f, n)
        require(stats(x, a, b) == (f, y), "coefficient identity")
        kinds.add((f-y,y))
        totals.update(rows=count, signed=count*f, negative=count*n, tuned_negative=count*y)
        if n % 4 <= f % 4:
            require((s,e,n,0,0) == (a,b,y,rounds,steps), "unneeded repair")
            continue
        # Independent two-state interval recurrence from the first round.
        opt, lo, hi = interval(x, 128)
        target = min(range(lo, hi+1), key=lambda z: (z%4 > f%4, abs(z-n), z))
        require(opt == f and y == target, "different signed lengths")
        require(delayed(x,s,e,f,n) == (a,b,y), "delayed disagreement")
        lower, upper, small, large = extremes(x, 128, f, s)
        require((small,large) == (lo,hi) and not (lower & ~upper), "parallel range")
        delta = abs(y-n)
        require(rounds <= 4 and steps <= 3, "work limit")
        m, u = moves(s,e), x ^ s
        t, rem = n%4, f%4
        first = (m & u).bit_count() >= t-rem or (m & ~u).bit_count() >= 4-t
        aa, bb, nn = delayed(x,s,e,f,n,True)
        require(first == (nn != n) and stats(x,aa,bb) == (f,nn), "single wave")
        # n=0 is achieved by a single leading prefix and all remaining ones.
        plus_only = (x & (x+1)).bit_count() + (x & 1) == f
        require(plus_only == (lo == 0), "positive-only test")
        totals.update(dp=count, better=count*(delta > 0), rounds=count*rounds,
                      attempted=count*steps, actual=count*delta,
                      one_wave=count*first, n_zero=count*plus_only,
                      direct=count*(x.bit_count() == f or delta == 1),
                      either=count*(plus_only or delta == 1))
        totals["step"+str(delta)] += count
    require(all(totals[k] == int(r[k]) for k in
                ("signed","negative","tuned_negative","dp","better")), r["case"])
    require(totals["rows"] == int(r["m"]) and len(kinds) == int(r["kinds"]), "menu pairs")
    return totals


def fixtures(rows, prices):
    groups = defaultdict(Counter)
    for r in rows:
        counts = summarize(r)
        groups[band(r)] += counts
        groups["all"] += counts
    for group, v in groups.items():
        # A register-only subtotal: four for the residue gate, 29 for
        # a fresh four-word candidate mask in one direction. No loads,
        # selection, updates, control flow or address arithmetic included.
        base = 4*v["rows"] + 29*v["rounds"]
        gain = prices[group]["gain"]
        require(gain == 9*v["better"], "gain mismatch")
        print(group, dict(v))
        print("  register subtotal", base, "remaining after 1/16/128 uses",
              [n*gain-base for n in (1,16,128)])
    v = groups["all"]
    require([v["step"+str(i)] for i in range(4)] == [21796,26853,7441,760], "step totals")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="also check the 45 local .pmm1 files")
    args = cli.parse_args()
    check()
    rows = records(ROOT / "cases.csv")
    require(len(rows) == 45, "roster")
    prices = price(rows)
    if args.fixtures:
        fixtures(rows, prices)


if __name__ == "__main__":
    main()
