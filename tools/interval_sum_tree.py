"""Exact positive interval dictionaries. Integer counts only, no benchmark."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from functools import lru_cache
from hashlib import sha256
from itertools import combinations_with_replacement
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ARBOR = ROOT / "results/row-order/arbor"
FIXTURES = ROOT / "build/row-groups-inputs"


def check(test, where):
    if not test:
        raise ValueError(where)


def planes(rows, k):
    return [sum(((x >> i) & 1) << t for t, x in enumerate(rows)) for i in range(k)]


def append_node(pairs, k, a, b):
    pairs.append((min(a, b), max(a, b)))
    return k + len(pairs) - 1


def balance(pairs, k, nodes):
    if len(nodes) == 1:
        return nodes[0]
    cut = len(nodes) // 2
    left = balance(pairs, k, nodes[:cut])
    right = balance(pairs, k, nodes[cut:])
    return append_node(pairs, k, left, right)


def forest(cols, unit=1, fee=0, bottom=False, complete=True, robust=False):
    """Return pairs, split trials, successful supports, predicted gain.

    A positive interval implies positive support for all its children.
    The table score[j][l] only stores the useful suffixes ending at j.
    """
    k = len(cols)
    check(not robust or (unit == 1 and not fee and not bottom), "tie reward")
    pairs, ids = [], list(range(k))
    base = 0
    if bottom:
        check(k % 2 == 0 and not fee, "bottom matching")
        ids = [append_node(pairs, k, i, i+1) for i in range(0, k, 2)]
        cols = [cols[i] & cols[i+1] for i in range(0, k, 2)]
        base = unit * sum(x.bit_count() for x in cols)
    n = len(cols)
    dp, root = [[0, 0]], [[0, 0]]
    pref, prev = [0], [0]
    trials = active = 0
    for j in range(1, n+1):
        dp.append([0, 0])
        root.append([0, 0])
        pref.append(pref[-1])
        prev.append(j-1)
        live = cols[j-1]
        for i in range(j-2, -1, -1):
            live &= cols[i]
            reward = unit * live.bit_count() - fee
            if robust:
                reward = k*reward + (j-i == 2)
            if reward <= 0:
                break
            active += 1
            trials += j-i-1
            best, where = -1, None
            for t in range(i+1, j):
                val = dp[t][t-i] + dp[j][j-t]
                if val > best:
                    best, where = val, t
            here = reward + best
            dp[j].append(here)
            root[j].append(where)
            if pref[i] + here > pref[j]:
                pref[j], prev[j] = pref[i] + here, i

    def expand(i, j):
        if i+1 == j:
            return ids[i]
        t = root[j][j-i]
        return append_node(pairs, k, expand(i, t), expand(t, j))

    roots = []
    j = n
    while j:
        roots.append(expand(prev[j], j))
        j = prev[j]
    if complete:
        check(not fee, "nonzero fees change on completion")
        balance(pairs, k, roots[::-1])
        check(len(pairs) == k-1, "tree size")
    # 20 guest instructions for the first dictionary entry, besides its fee.
    if fee and pref[n] <= 20:
        return [], trials, active, 0
    if robust:
        check(cherries(pairs, k) == pref[n] % k, "unaccounted sibling pairs")
        return pairs, trials, active, pref[n] // k
    return pairs, trials, active, base + pref[n]


def evaluate(cols, pairs):
    """Use each dictionary entry, then independently verify the coefficient masks."""
    table = list(cols)
    for a, b in pairs:
        check(0 <= a < b < len(table), "pair coding")
        common = table[a] & table[b]
        table[a] ^= common
        table[b] ^= common
        table.append(common)
    stats = counts(table)
    for a, b in reversed(pairs):
        active = table.pop()
        check(not (active & (table[a] | table[b])), "repeated leaf contribution")
        table[a] |= active
        table[b] |= active
    check(table == cols, "wrong coefficient vector")
    return stats


def counts(table):
    total = odd = 0
    for use in table:
        total += use.bit_count()
        odd ^= use
    return total, odd.bit_count()


def predict(m, d, t, odd):
    # Same center guest as ARBOR_SAMPLE, including the initial-value load.
    return 1713 + 20*(d > 0) + 14*d + 13*m + 6*t - odd


def groups52(cols):
    check(len(cols) == 128, "24 triples and 28 pairs")
    expected = counts([cols[i] | cols[i+1] | cols[i+2] for i in range(0, 72, 3)] +
                      [cols[i] | cols[i+1] for i in range(72, 128, 2)])
    book = []
    for i in range(0, 72, 3):
        first = append_node(book, 128, i, i+1)
        append_node(book, 128, first, i+2)
        book.extend(((i, i+2), (i+1, i+2)))
    book.extend((i, i+1) for i in range(72, 128, 2))
    check(len(book) == 124 and evaluate(cols, book) == expected, "52-group coverage")
    return expected


def adjacent(k):
    return [(i, i+1) for i in range(k-1)]


def aligned(k):
    pairs = []
    balance(pairs, k, list(range(k)))
    return pairs


def cherries(pairs, k):
    return sum(b < k for a, b in pairs)


@lru_cache(None)
def trees(i, j):
    if i+1 == j:
        return (i,)
    return tuple((a, b) for t in range(i+1, j)
                 for a in trees(i, t) for b in trees(t, j))


def poset(node):
    """Internal interval masks, children before parent. Only for small tests."""
    if isinstance(node, int):
        return 1 << node, ()
    a, left = poset(node[0])
    b, right = poset(node[1])
    return a | b, left + right + (a | b,)


def brute(rows, k):
    mass = sum(x.bit_count() for x in rows)
    optimum = guaranteed = mass
    proxy = 6*mass
    lex = (mass, k)
    for node in trees(0, k):
        _, masks = poset(node)
        weight = [sum(x & m == m for x in rows) for m in masks]
        t = mass - sum(weight)
        optimum = min(optimum, t)
        lex = min(lex, (t, k-sum(m.bit_count() == 2 for m in masks)))
        if sum(m.bit_count() == 2 for m in masks) == k//2:
            guaranteed = min(guaranteed, t)
        proxy = min(proxy, 6*mass + 20 - sum(max(0, 6*w-14) for w in weight))
    return optimum, guaranteed, proxy, lex


def root_gains(rows, j):
    def score(a, b):
        return max(sum(sum(x & m == m for x in rows) for m in poset(t)[1])
                   for t in trees(a, b))
    return [score(0, t) + score(t, j) for t in range(1, j)]


def check_small():
    examples = number = 0
    for k in range(1, 9):
        for node in trees(0, k):
            _, masks = poset(node)
            bound = k - sum(m.bit_count() == 2 for m in masks)
            check(max(x.bit_count() - sum(x & z == z for z in masks)
                      for x in range(1 << k)) == bound, "cherry bound")
            number += 1
    for k in range(1, 6):
        for rows in combinations_with_replacement(range(1 << k), 2):
            cols = planes(rows, k)
            target, bound, _, lex = brute(rows, k)
            pairs, _, _, gain = forest(cols)
            t, _ = evaluate(cols, pairs)
            check(t == target == sum(x.bit_count() for x in rows)-gain, "tree")
            robust = forest(cols, robust=True)[0]
            check((evaluate(cols, robust)[0], k-cherries(robust, k)) == lex, "robust ties")
            adj, _ = evaluate(cols, adjacent(k))
            check(2*t <= 3*adj, "adjacent upper bound")
            if k % 2 == 0:
                fixed, _, _, _ = forest(cols, bottom=True)
                v, _ = evaluate(cols, fixed)
                check(v == bound and v <= 3*t, "fixed bottom")
            # Vary multiplicities and include singletons of low frequency.
            more = [rows[0]] * 4 + [rows[1]] * 7 + [1, 2 % (1 << k)]
            book, _, _, _ = forest(planes(more, k), 6, 14, complete=False)
            z, _ = evaluate(planes(more, k), book)
            check(6*z + 14*len(book) + 20*bool(book) == brute(more, k)[2], "proxy")
            examples += 1
    nonmonotone = [3, 6, 12, 24]*2 + [30, 31]
    print("split gains without root", root_gains(nonmonotone, 4), root_gains(nonmonotone, 5))
    check(root_gains(nonmonotone, 4) == [6, 7, 5] and
          root_gains(nonmonotone, 5) == [10, 9, 9, 8], "nonmonotone split")
    cols = planes([3, 6], 3)
    check(evaluate(cols, forest(cols)[0])[0] == 3 and
          evaluate(cols, adjacent(3))[0] == 2, "3/2 sharp")
    for h in range(2, 8):
        k = 1 << h
        dyadic = aligned(k)
        inner = (1 << (k-1))-2
        cols = planes([inner], k)
        check(evaluate(cols, dyadic)[0] == 2*h-2 and
              evaluate(cols, forest(cols)[0])[0] == 1, "dyadic sharp")
        if k >= 8:
            check(evaluate(cols, forest(cols, bottom=True)[0])[0] == 3, "3 sharp")
    drift = [(1 << i)-1 for i in range(2, 129)] + [0]*127
    inputs = planes(drift, 128)
    trained = forest(inputs, robust=True)[0]
    check(majority(inputs, 254) == inputs and evaluate(inputs, trained)[0] == 127, "training")
    check(evaluate(planes([(1 << 128)-2], 128), trained)[0] == 127, "drift")
    # Generate every stationary support profile induced by one cyclic run,
    # including all zeros and all ones. Check both linear prices.
    for k in (2, 4, 8, 16, 32):
        for length in range(k+1):
            x = (1 << length)-1
            rows = [((x << i) | (x >> (k-i))) & ((1 << k)-1) for i in range(k)]
            cols = planes(rows, k)
            tree = aligned(k)
            check(evaluate(cols, tree)[0] == evaluate(cols, forest(cols)[0])[0], "stationary")
            gains = list(cols)
            for i, j in tree:
                gains.append(gains[i] & gains[j])
            dyadic = sum(max(0, 6*x.bit_count()-14) for x in gains[k:])
            priced = forest(cols, 6, 14, complete=False)[3]
            check(max(0, dyadic-20) == max(0, priced-20), "stationary price")
    print("verified trees", number, "multisets", examples)


def records(name):
    with (ARBOR / name).open() as src:
        return list(DictReader(src))


def fixture(r):
    m, k = int(r["m"]), int(r["k"])
    buf = (FIXTURES / (r["case"] + ".pmm1")).read_bytes()
    end = 64 + k*m
    check(k == 128 and sha256(buf[64:end+512]).hexdigest() == r["inputs"], "data")
    # Row 0 is bit 0 of each column. Translate bytes 0/1 directly to binary digits.
    digits = bytes.maketrans(bytes((0, 1)), b"01")
    left = buf[64:end]
    return [int(left[j::k][::-1].translate(digits), 2) for j in range(k)]


def majority(cols, m):
    mask = (1 << m) - 1
    return [x ^ mask if 2*x.bit_count() > m else x for x in cols]


def methods(cols):
    k = len(cols)
    yield "adj", adjacent(k), 0, 0
    yield "dyadic", aligned(k), 0, 0
    robust, trials, active, _ = forest(cols, robust=True)
    yield "robust", robust, trials, active
    for name, bottom, unit, fee in (("tree", False, 1, 0), ("safe", True, 1, 0),
                                     ("proxy", False, 6, 14)):
        pairs, trials, active, gain = forest(cols, unit, fee, bottom, not fee)
        t, _ = evaluate(cols, pairs)
        check(unit*(sum(x.bit_count() for x in cols)-t)-fee*len(pairs) == gain, "gain")
        yield name, pairs, trials, active
    yield "groups52", None, 0, 0


def study(r, cols, baseline, tag):
    m = int(r["m"])
    out = {}
    for name, book, trials, active in methods(cols):
        terms, odd = groups52(cols) if book is None else evaluate(cols, book)
        d = 124 if book is None else len(book)
        full = predict(m, d, terms, odd)
        out[name] = Counter(terms=terms, full=full, wins=int(full < baseline),
                            trials=trials, active=active, pairs=d)
        if name in ("tree", "safe", "robust", "proxy"):
            out[name]["worst"] = len(cols)-cherries(book, len(cols))
    t = {name: v["terms"] for name, v in out.items()}
    check(t["tree"] <= t["safe"] <= t["dyadic"] and 2*t["tree"] <= 3*t["adj"]
          and t["safe"] <= 3*t["tree"] and t["dyadic"] <= 12*t["tree"], "bounds")
    check(out["safe"]["worst"] == 64, "safe worst")
    check(t["robust"] == t["tree"] and out["robust"]["worst"] <= out["tree"]["worst"],
          "same optimal cost, stronger guarantee")
    check(18*out["proxy"]["full"] <= 19*out["tree"]["full"], "price")
    return {(tag, name): val for name, val in out.items()}


def prefix_check(raw, m):
    """Use the first 128 rows to choose both center and tree; skip rows 128..191."""
    mask = (1 << 128) - 1
    train = [v & mask for v in raw]
    center = majority(train, 128)
    tail = [(v >> 192) ^ (((1 << (m-192))-1) if v0 != c else 0)
            for v, v0, c in zip(raw, train, center)]
    out = {}
    for name, book, _, _ in methods(center):
        terms, odd = groups52(tail) if book is None else evaluate(tail, book)
        d = 124 if book is None else len(book)
        out[name] = predict(m-192, d, terms, odd)
    return Counter(out)


def fixtures(transfer):
    cases = records("cases.csv")
    center = {p["case"]: int(p["terms"]) for p in records("plans.csv") if p["method"] == "center"}
    instructions = {p["case"]: int(p["insns"]) for p in records("arm/counts.csv")
                    if p["method"] == "center" and p["phase"] == "full"}
    check(len(cases) == len(center) == len(instructions) == 42, "inventory")
    total = defaultdict(lambda: defaultdict(Counter))
    prefix = defaultdict(Counter)
    for r in cases:
        key, band, m = r["case"], r["band"], int(r["m"])
        cols = fixture(r)
        check(sum(x.bit_count() for x in cols) == int(r["nnz"]), "column order")
        data = {("saved", "center"): Counter(terms=center[key], full=instructions[key])}
        for tag, oriented in (("zero", cols), ("majority", majority(cols, m))):
            data.update(study(r, oriented, instructions[key], tag))
        groups = [band, "all"]
        if band.startswith("piece"):
            groups.append("pieces")
        elif band in ("few", "cloud", "iid"):
            groups.append("held")
        for group in groups:
            for label, v in data.items():
                total[group][label].update(v)
        if transfer:
            pred = prefix_check(cols, m)
            for group in groups:
                prefix[group].update(pred)
    for band, table in total.items():
        print(band, "base", "method", "terms", "predicted", "wins", "nodes", "supports", "splits",
              "worst-sum")
        for (tag, name), v in table.items():
            print(band, tag, name, *(v[s] for s in
                  ("terms", "full", "wins", "pairs", "active", "trials", "worst")))
        if transfer:
            print("prefix", band, dict(prefix[band]))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="also read the local arbor PMM1 files")
    cli.add_argument("--transfer", action="store_true", help="also test trees learned from 128 rows")
    args = cli.parse_args()
    check_small()
    if args.fixtures or args.transfer:
        fixtures(args.transfer)
