"""Windowed Ribbon expansion with a generated 637-byte decision table.

No timing or device access. Run with -B. --fixtures reads the local 42
sprout PMM1 frames and the archived ribbon/plans.csv. Only the verifier
retains the completed output, source rows and host-sized scan counters.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from functools import lru_cache
from itertools import product
from random import Random

from ribbon_oracle import (Decoder, FIXTURES, LINES, PLAIN, REPEAT, RESULTS,
                           decide, pack, unpack_frame)


def single(t):
    if 1 <= t <= 8 and LINES[1, t, True].scan < PLAIN[t].scan:
        return LINES[1, t, True]
    return PLAIN[t]


def line(n, w):
    return single(w) if n == 1 else LINES[n, w, True]


def best(widths, caps, local=False, same=(), stats=None):
    """A tiny reference planner, including optional isolated equal pairs."""
    costs, plan = [0], []
    for i, t in enumerate(widths, 1):
        step = single(t)
        value = costs[i-1] + step.scan
        w = total = t
        upper = caps[i-1]
        for j in range(i-2, max(i-5, -1), -1):
            if stats is not None:
                stats["visits"] += 1
            n = i-j
            w = max(w, widths[j])
            upper = min(upper, caps[j])
            if w > upper:
                break
            total += widths[j]
            if local and n*w-total >= n:
                continue
            trial = costs[j] + LINES[n, w, True].scan
            if trial < value:
                value, step = trial, LINES[n, w, True]
        if i-1 in same:
            rep = REPEAT[2, t]
            if costs[i-2] + rep.scan < value:
                value, step = costs[i-2] + rep.scan, rep
        plan.append(step)
        costs.append(value)
    out = []
    i = len(widths)
    while i:
        step = plan[i-1]
        out.append(step)
        i -= step.n
    return out[::-1]


def guard(k, x, y, strong=False):
    if not strong:
        return k >= 3 or max(x, y) >= 4
    return (k >= 4 or max(x, y) >= (7, 4, 3)[k-1] or
            (k == 1 and x != y and max(x, y) >= 4))


def commit(steps, widths, same=(), strong=False):
    """Return a prefix. Every pending equal pair stays in the same window."""
    k = 0
    for i, step in enumerate(steps, 1):
        k += step.n
        if k == len(widths):
            return steps
        if k in same or len(widths)-k > 3:
            continue
        if guard(k, widths[k-1], widths[k], strong):
            return steps[:i]
    raise AssertionError("empty plan")


def lo(x):
    return max(0, x-1-(x & 1))


def hi(x):
    return min(14, x+1+(x & 1))


def allowed(k, t):
    """Extra early stops for regret minimization. Missing context is free."""
    return (k == len(t) or guard(k, t[k-1], t[k]) or
            (t[k-1] != t[k] and (len(t) < 3 or not t[0] > t[1] < t[2])))


def tails(x, depth):
    yield ()
    if depth:
        for y in range(lo(x), hi(x)+1):
            for rest in tails(y, depth-1):
                yield (y,) + rest


@lru_cache(maxsize=8192)
def value(s):
    """Optimum of a compatible nonrepeating string of at most 4+3 codes."""
    if not s:
        return 0
    w = 0
    upper = 8
    out = 1 << 30
    for n, x in enumerate(reversed(s[-4:]), 1):
        w = max(w, 1+x//2)
        upper = min(upper, 1+(x+1)//2)
        if w > upper:
            break
        out = min(out, value(s[:-n]) + line(n, w).scan)
    return out


def regret_choice(s):
    """Minimax loss of the next stop, with no runtime future accesses."""
    t = [1+x//2 for x in s]
    options = []
    for k in range(1, 5):
        if not allowed(k, t):
            continue
        base = value(s[:k])
        worst = max(base+value(s[k:]+r)-value(s+r) for r in tails(s[-1], 3))
        options.append((worst, base+value(s[k:])-value(s), -k))
    worst, _, neg = min(options)
    return -neg, worst


def tables():
    """Rank each compatible sequence by its reverse, without a hash search."""
    prefix = list(range(16))
    weights = [0]*15
    for n in range(2, 5):
        nxt = [0]
        for x in range(15):
            nxt.append(nxt[-1] + prefix[hi(x)+1] - prefix[lo(x)])
            weights[x] |= (nxt[x]-prefix[lo(x)]) << (11*(n-2))
        prefix = nxt
        assert prefix[-1] == (55, 219, 879)[n-2]

    def record(arr, at, plan):
        k = bits = 0
        for step in plan:
            k += step.n
            bits |= 1 << (k-1)
        arr[at//2] |= bits << (4*(at & 1))

    masks, regret = bytearray(577), bytearray(577)
    losses = Counter()
    seen = set()

    def extend(codes, rank):
        n = len(codes)
        if n > 1:
            at = locate(rank, n)
            assert at not in seen
            seen.add(at)
            widths = [1 + x//2 for x in codes]
            caps = [t + (x & 1) for t, x in zip(widths, codes)]
            plan = best(widths, caps)
            robust = plan
            if n == 4:
                plan = commit(plan, widths)
                k, loss = regret_choice(codes)
                losses[loss] += 1
                robust = best(widths[:k], caps[:k])
                assert sum(step.scan for step in robust) == value(codes[:k])
            record(masks, at, plan)
            record(regret, at, robust)
        if n < 4:
            u = codes[-1]
            for x in range(lo(u), hi(u)+1):
                extend(codes + (x,), advance(rank, weights[x], u))

    for x in range(15):
        extend((x,), 0)
    assert seen == set(range(1153))
    assert sum(losses.values()) == 879 and max(losses) == 7
    value.cache_clear()
    return tuple(weights), bytes(masks), bytes(regret), losses


def advance(rank, weight, previous):
    return ((rank << 11) + weight + previous) & 0xffffffff


def locate(rank, n):
    if n == 4:
        return rank >> 22
    if n == 3:
        return 879 + ((rank >> 11) & 2047)
    assert n == 2
    return 1098 + (rank & 2047)


WEIGHTS, MASKS, REGRET, LOSSES = tables()


def lookup(rank, widths, masks):
    n = len(widths)
    if n == 1:
        return [single(widths[0])]
    at = locate(rank, n)
    bits = (masks[at//2] >> (4*(at & 1))) & 15
    result = []
    start = 0
    while bits:
        k = (bits & -bits).bit_length()
        result.append(line(k-start, max(widths[start:k])))
        start = k
        bits &= bits-1
    return result


def stream(rows, weights, policy="regret", stats=None, unsigned=False):
    """At most four distinct short label lists. No access past equality tests.

    Policy 'direct' independently recomputes what the table should decide.
    The other policies use real leaf capacities. 'strong' also keeps pairs
    of equal width-one rows together in the window (one descriptor each).
    """
    if stats is None:
        stats = Counter()
    if unsigned:
        for row in rows:
            yield PLAIN[len(row)]
        return
    assert policy in ("regret", "table", "direct", "fixed", "local", "wallet", "free", "strong")
    one = policy in ("regret", "table", "direct", "fixed")
    strong = policy == "strong"
    m = len(rows)
    i = j = rank = previous = credit = 0

    def cap(p):
        return len(rows[p]) + int(rows[p][-1] >= 128) if one else weights[p]

    def flush(a, b, final):
        nonlocal credit
        if a == b:
            return [], 0
        n = b-a
        assert n <= 4 + int(strong) and (not final or n <= 3)
        stats["windows"] += 1
        stats["size"+str(n)] += 1
        widths = [len(rows[z]) for z in range(a, b)]
        if policy in ("table", "regret"):
            stats["lookups"] += int(n >= 2)
            done = lookup(rank, widths, REGRET if policy == 'regret' else MASKS)
        else:
            same = {z-a for z in range(a+1, b) if rows[z-1] == rows[z]} if strong else ()
            local = policy == "local"
            if policy in ("wallet", "strong"):
                local = credit < 3*n//4
                stats["tight"] += int(local)
            plan = best(widths, [cap(z) for z in range(a, b)], local, same, stats)
            if not final and policy != "fixed":
                plan = commit(plan, widths, same, strong)
            done = plan
        k = sum(step.n for step in done)
        used = sum(step.w+2 if step.kind == "repeat" else step.n*step.w+1
                   for step in done)
        credit += k + sum(widths[:k]) - used
        assert 0 <= n-k <= 3 and 0 < k <= n
        assert credit >= 0 or policy == "free"
        if not final:
            stats["cut"+str(k)] += 1
        return done, k

    while i < m:
        row = rows[i]
        t = len(row)
        threshold = 3 if strong and t == 1 else 2
        run = 1
        if t <= 8:
            while run < threshold and i+run < m and rows[i+run] == row:
                run += 1
        if not 1 <= t <= 8 or run == threshold:
            yield from flush(j, i, True)[0]
            if t > 8:
                yield single(t)
                i += 1
            else:
                # Already committed to this run. Emit each 255 immediately.
                # One trailing singleton stays separate even beside other rows.
                while True:
                    while run < 255 and i+run < m and rows[i+run] == row:
                        run += 1
                    if run >= 2:
                        credit += run*(t+1) - t-2
                        yield REPEAT[run, t]
                    else:
                        yield single(t)
                    i += run
                    if run < 255 or i == m or rows[i] != row:
                        break
                    run = 1
            j = i
            continue
        if i > j and (len(rows[i-1]) > cap(i) or t > cap(i-1)):
            yield from flush(j, i, True)[0]
            j = i
        if policy in ("table", "regret"):
            x = 2*(t-1) + int(t < 8 and row[-1] >= 128)
            rank = advance(rank, WEIGHTS[x], previous)
            previous = x
            stats["updates"] += 1
        i += run
        if i-j >= 4:
            part, k = flush(j, i, False)
            yield from part
            j += k
    yield from flush(j, i, True)[0]
    stats["balance"] = credit


@lru_cache(None)
def substitute(t, strong):
    """The cheapest legal ordinary replacement inside an optimum group."""
    if not t:
        return 0
    candidates = []
    for n in range(1, len(t)+1):
        w = max(t[:n])
        valid = n*w-sum(t[:n]) < n if strong else w-min(t[:n]) <= 1
        if valid or strong is None:
            candidates.append(line(n, w).scan + substitute(t[n:], strong))
    return min(candidates)


@lru_cache(None)
def charge(t, strong):
    """Six times the largest charge for surviving ordinary rows."""
    if not t:
        return 0
    n = len(t)
    if not strong:
        # A one-opening replacement cannot span this gap, even though the
        # unrestricted original group may span it. Reset the artificial cuts.
        for j in range(1, n):
            if abs(t[j]-t[j-1]) >= 2:
                return charge(t[:j], False) + charge(t[j:], False)
    largest = 0
    for cuts in range(1 << (n-1)):
        b = [0] + [i for i in range(1, n) if cuts >> (i-1) & 1] + [n]
        paid = 0
        for j, p in enumerate(b[1:-1]):
            k = p-b[j]
            x, y = t[p-1], t[p]
            if not strong:
                if j and not allowed(k, t[b[j]:]):
                    break
                continue
            if not j:
                # Previous boundary may be outside the optimum group.
                while not guard(k, x, y, strong):
                    k += 1
            if not guard(k, x, y, strong):
                break
            paid += k
        else:
            total = sum(substitute(t[a:b0], strong) for a, b0 in zip(b, b[1:]))
            largest = max(largest, 6*total + (3*(n-paid) if strong else 0))
    return largest


def proof():
    """Integer certificate. Check all shapes, deletions and internal cuts."""
    count = valid = 0
    tight = [0, 0]
    for n in range(1, 5):
        for t in product(range(1, 9), repeat=n):
            count += 1
            w = max(t)
            g = line(n, w).scan
            # More than n-1 bytes beyond nominal can never win strictly.
            if n*w-sum(t) > 2*(n-1):
                assert min(substitute(t[:j], None) + line(n-j, max(t[j:])).scan
                           for j in range(1, n)) <= g
            for mask in range(1 << n):
                deleted = [bool(mask >> j & 1) for j in range(n)]
                # An internal removed row has an equal removed neighbor.
                if any(deleted[i] and not (deleted[i-1] and t[i-1] == t[i] or
                                           deleted[i+1] and t[i+1] == t[i])
                       for i in range(1, n-1)):
                    continue
                valid += 1
                for strong in (False, True):
                    factor = 60 if strong else 61
                    start = a = 0
                    for j in range(n):
                        if deleted[j]:
                            a += charge(t[start:j], strong)
                            limit = 3 if strong and t[j] == 1 else 2
                            a += (6//limit)*REPEAT[limit, t[j]].scan
                            start = j+1
                    a += charge(t[start:], strong)
                    assert 49*a <= factor*6*g, (t, mask, strong, a, g)
                    tight[strong] += int(49*a == factor*6*g)
    assert count == 4680 and all(tight)
    # Removing just one or two rows might leave a cheap 255-row repeat.
    # The original repeat's surplus then funds an entire extra header.
    for w in range(1, 9):
        d = REPEAT[2, w].scan-6
        assert single(w).scan <= d+3 and 49*d <= (60-49)*3*254
    assert 49*(2*REPEAT[2, 1].scan+2) <= 120*REPEAT[2, 1].scan
    print("regret histogram", dict(sorted(LOSSES.items())))
    print("certificate: shapes", count, "deletions", valid,
          "equalities (61,60)/49", *tight)


def small():
    """Exercise ties, capacity, repeated hand-offs and ordinary 128."""
    rng = Random(12049)
    count = 0

    def check(rows, tops):
        nonlocal count
        count += 1
        unsigned = any(len(row) == 128 for row in rows)
        optimum = sum(s.scan for s in decide(rows, tops, "expand"))
        for policy in ("regret", "table", "direct", "fixed", "local", "wallet", "free", "strong"):
            stats = Counter()
            steps = list(stream(rows, tops, policy, stats, unsigned))
            value = sum(s.scan for s in steps)
            if policy == "table":
                table = steps
            if policy == "regret":
                answer = value
            if policy == "direct":
                assert steps == table
            assert optimum <= value
            assert 49*value <= (60 if policy == "strong" else 61)*optimum
            used = i = 0
            for s in steps:
                if s.kind == "repeat":
                    assert 2 <= s.n <= 255 and s.w == len(rows[i])
                    assert all(rows[z] == rows[i] for z in range(i, i+s.n))
                    used += 2+s.w
                else:
                    assert all(len(rows[z]) <= s.w <= tops[z] for z in range(i, i+s.n))
                    if policy in ("regret", "table", "direct", "fixed"):
                        assert all(s.w-len(rows[z]) <= 1 for z in range(i, i+s.n))
                    used += 1+s.n*s.w
                i += s.n
                assert used <= i + sum(map(len, rows[:i])) + (3*i//4 if policy == "free" else 0)
            assert i == len(rows) and stats["balance"] == i + sum(map(len, rows)) - used
        return answer, optimum

    assert check([b"A", b"B", b"B", b"C"], [1]*4) == (61, 49)
    check([], [])
    check([b"Z", bytes(range(128)), b"Z"], [1, 128, 1])
    for w in range(9):
        for n in (1, 2, 3, 4, 254, 255, 256, 257, 258, 509, 510, 511):
            rows = [b"A"*w] + [b"B"*w]*n + [b"C"*w]
            check(rows, [w]*len(rows))
    for _ in range(600):
        rows, tops = [], []
        for j in range(rng.randrange(1, 32)):
            t = rng.randrange(11)
            u = t + (rng.randrange(9) if t else 0)
            row = bytes([j])*t if u == t else bytes([j])*(t-1)+bytes([128+j])
            r = rng.choice((1, 1, 1, 1, 1, 2, 3, 4))
            rows.extend([row]*r)
            tops.extend([u]*r)
        check(rows, tops)
    print("small:", count, "streams, table = direct, sharp example 61/49")


def panels():
    with (RESULTS/"sprout"/"cases.csv").open() as f:
        cases = list(DictReader(f))
    ref = defaultdict(dict)
    with (RESULTS/"ribbon"/"plans.csv").open() as f:
        for p in DictReader(f):
            ref[p["case"]][p["method"]] = Counter({
                x: int(p[x]) for x in ("scan", "left_B", "groups", "opened", "terms")})
    assert len(cases) == 42
    for r in cases:
        case = r["case"]
        p = unpack_frame((FIXTURES/(case+".pmm1")).read_bytes(), r)
        band = r["band"]
        band = "pieces" if band.startswith("piece") else band if band in ("public", "columns") else "other"
        yield band, p, ref[case]


def fixtures(verbose=False):
    known = ("plain", "greedy", "cross", "expand")
    new = ("fixed", "table", "regret", "local", "wallet", "free", "strong")
    total = defaultdict(Counter)
    info = defaultdict(Counter)
    fields = ("scan", "left_B", "terms", "opened", "groups", "visits", "lookups", "updates",
              "win", "tie", "loss", "over")
    for band, p, ref in panels():
        rows = p.rows
        decoder = Decoder(p)
        nominal = len(p.prefix) + len(rows) + sum(map(len, rows))
        assert nominal == ref["plain"]["left_B"]
        for key in (band, "all"):
            info[key].update(cases=1, rows=len(rows), nominal=nominal, unsigned=int(decoder.unsigned),
                             extra=3*len(rows)//4)
        for label in known + new:
            if label in known:
                record = ref[label].copy()
            else:
                stats = Counter()
                steps = list(stream(rows, p.weights, label, stats, decoder.unsigned))
                if label == "table":
                    assert steps == list(stream(rows, p.weights, "direct", unsigned=decoder.unsigned))
                actual, left = pack(p, label, steps)
                decoder.check(left, actual)
                record = Counter({key: actual[key] for key in fields[:5]})
                record.update(stats)
                assert record["balance"] == nominal - len(left)
                assert len(left) <= nominal + (3*len(rows)//4 if label == "free" else 0)
                assert record["scan"] >= ref["expand"]["scan"]
                assert 49*record["scan"] <= (60 if label == "strong" else 61)*ref["expand"]["scan"]
            delta = record["scan"] - ref["cross"]["scan"]
            record.update(win=int(delta < 0), tie=int(delta == 0), loss=int(delta > 0),
                          over=int(record["left_B"] > nominal))
            for key in (band, "all"):
                total[key, label].update(record)
            if verbose and label in new:
                print(p.case, label, record["scan"], record["left_B"], nominal, "vs cross", delta,
                      "vs expand", record["scan"] - ref["expand"]["scan"])
    for key in ("public", "columns", "pieces", "other", "all"):
        print(key, dict(info[key]))
        print("method", *fields)
        for label in known + new:
            print(label, *(total[key, label][f] for f in fields))
        print("regret counters", {k: v for k, v in total[key, "regret"].items()
                                  if k.startswith(("size", "cut"))})


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="also check all 42 local PMM1 inputs")
    parser.add_argument("--verbose", action="store_true", help="print each fixture's scan and bytes")
    args = parser.parse_args()
    proof()
    small()
    if args.fixtures:
        fixtures(args.verbose)
