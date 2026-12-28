"""Signed prefix products: minority votes, all optimal sign splits and one-byte menus."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from functools import lru_cache
from hashlib import sha256
from itertools import combinations
from struct import pack


def require(test, message):
    if not test:
        raise ValueError(message)


def votes(x, k):
    """Interior transition components vote for the polarity of their singletons."""
    d = (x ^ (x >> 1)) & ((1 << (k - 1)) - 1)
    last = x >> (k - 1)
    tail = k == 1 or not (d >> (k - 2))
    f, e = 0, [0, 0]
    while d:
        start = (d & -d).bit_length() - 1
        u = d >> start
        length = (u ^ (u + 1)).bit_length() - 1
        f += (length + 1) // 2
        if not length & 1:
            e[(x >> start) & 1] += 1
        d &= ~(((1 << length) - 1) << start)
    orient = last if e[0] == e[1] else int(e[1] > e[0])
    g = f + min(e)
    e[last] += tail
    return f, f + e[1], f + e[0], g, orient


def encode_g(x, k):
    """Alternate signed prefixes and append positive singletons in either parity."""
    _, _, _, g, y = votes(x, k)
    last = x >> (k - 1)
    swap = y ^ last
    z = x ^ (((1 << k) - 1) * y)
    d = (z ^ (z >> 1)) & ((1 << (k - 1)) - 1)
    # Each isolated interior one captures two adjacent transitions.
    center = d & (d << 1) & z
    d ^= center | (center >> 1)
    pos = [i for i in range(k - 1) if (d & z) >> i & 1]
    neg = [i for i in range(k - 1) if (d & ~z) >> i & 1]
    singles = [i for i in range(k) if center >> i & 1]
    terms = bytearray(g)
    require(g == len(pos) + len(neg) + len(singles) <= 64, "term count")
    require(0 <= (len(neg) - len(pos) if swap else len(pos) - len(neg)) <= 1, "alternation")
    for i, j in enumerate(pos):
        terms[2 * i + swap] = k + j - 1 if j else 0
    for i, j in enumerate(neg):
        terms[2 * i + 1 - swap] = j
    for i, j in enumerate(singles, len(pos) + len(neg)):
        terms[i] = j + (k - 1) * ((i & 1) ^ swap)
    signed_count = g if swap else -g
    require(-64 <= signed_count < 64 and (signed_count > 0) == bool(swap), "header")
    return bytes([(signed_count & 127) * 2 + y]) + terms


def decode_g(row, b):
    """Scalar lane, no dependence on the input x. k = len(b)."""
    k = len(b)
    p = [0]
    for v in b:
        p.append(p[-1] + v)
    table = [-v for v in p[1:k]] + b + p[2:]
    h, body = row[0], row[1:]
    y, count = h & 1, (h >> 1) - (h & 128)
    swap = count > 0
    require(len(body) == abs(count) and len(table) == 3 * k - 2, "decode length")
    total = sum(table[idx + (k - 1) * (not ((i & 1) ^ swap))]
                for i, idx in enumerate(body))
    return (y ^ swap) * p[-1] + (-total if y else total)


def advance(s, bit):
    """Min cost and complete closed interval of optimal negative counts in each state.

    State u is the present prefix sum coefficient. State v was on the right.
    A transition 0 <- 1 costs one negative prefix. The mismatch u=1, bit=0
    contributes a negative singleton. Splits are evaluated right to left.
    """
    f, lo, hi, g, low, high = s
    diff = f - g
    if diff > 1:
        f, lo, hi = g + 1, low + 1, high + 1
    elif diff == 1:
        require(lo <= high + 2 and low <= hi, "left intervals disconnected")
        lo, hi = min(lo, low + 1), max(hi, high + 1)
    elif diff == -1:
        require(lo <= high + 1 and low <= hi + 1, "right intervals disconnected")
        low, high = min(low, lo), max(high, hi)
    elif diff < -1:
        g, low, high = f + 1, lo, hi
    hole = 1 - bit
    return f + bit, lo, hi, g + hole, low + hole, high + hole


def final(s):
    f, lo, hi, g, low, high = s
    if f == g:
        require(max(lo, low) <= min(hi, high), "final intervals disjoint")
        return f, min(lo, low), max(hi, high)
    return s[:3] if f < g else s[3:]


# Only u_k=0 is feasible. All true optima have cost below 129.
END = (0, 0, 0, 999, 0, 0)


@lru_cache(maxsize=16384)
def advance8(s, byte):
    for j in range(7, -1, -1):
        s = advance(s, byte >> j & 1)
    return s


def interval(x, k):
    s = END
    for i in range(k - 1, k - 1 - k % 8, -1):
        s = advance(s, x >> i & 1)
    for i in range(k // 8 - 1, -1, -1):
        s = advance8(s, x >> (8 * i) & 255)
    return final(s)


def recover(x, k, negatives):
    """Backtrack one optimal code for any requested count in the interval."""
    states = [END] * (k + 1)
    for i in reversed(range(k)):
        states[i] = advance(states[i + 1], x >> i & 1)
    f, lo, hi = final(states[0])
    require(lo <= negatives <= hi, "outside interval")
    u = next(i for i in (0, 1) if states[0][3*i] == f and
             states[0][3*i+1] <= negatives <= states[0][3*i+2])
    terms = [[], []]
    for i in range(k):
        a = x >> i & 1
        single = a - u
        if single:
            terms[single < 0].append(i)
        for v in (0, 1):
            prefix = u - v
            cost = f - abs(single) - abs(prefix)
            n = negatives - (single < 0) - (prefix < 0)
            price, lo, hi = states[i + 1][3*v:3*v+3]
            if cost == price and lo <= n <= hi:
                if prefix:
                    terms[prefix < 0].append(k + i - 1 if i else 0)
                f, negatives, u = cost, n, v
                break
        else:
            raise ValueError("no optimum predecessor")
    require((u, f, negatives) == (0, 0, 0), "terminal state")
    return tuple(map(bytes, terms))


def stab(intervals):
    """Smallest menu preserving at least one optimum per row."""
    selected = defaultdict(list)
    for f, lo, hi in sorted(set(intervals), key=lambda w: (w[0], w[2], w[1])):
        points = selected[f]
        if not points or points[-1] < lo:
            points.append(hi)
    return [(f - n, n) for f, points in selected.items() for n in points]


def best(menu, item):
    f, lo, hi = item
    return min((p + n - f, p, n) for p, n in menu
               if p + n >= f and n >= lo and p >= f - hi)


def options(both):
    f = min(row[0] for row in both)
    mask = sum(((2 << hi) - (1 << lo)) << (b * (f + 1))
               for b, (cost, lo, hi) in enumerate(both) if cost == f)
    return f, mask


def bits(w):
    while w:
        yield (w & -w).bit_length() - 1
        w &= w - 1


def shortest_cover(demands):
    """Exact hitting set for one size. Branch on a shortest remaining row."""
    active = []
    for x in sorted(set(demands), key=lambda x: (x.bit_count(), x)):
        if not any((y & x) == y for y in active):
            active.append(x)

    @lru_cache(maxsize=None)
    def solve(rows):
        if not rows:
            return ()
        candidates = []
        for i in bits(rows[0]):
            tail = tuple(x for x in rows if not x & (1 << i))
            candidates.append((i,) + solve(tail))
        return min(candidates, key=lambda a: (len(a), a))

    result = solve(tuple(active))
    covered = sum(1 << i for i in result)
    require(all(x & covered for x in demands), "incomplete menu")

    # Independent lower certificate. No equality is assumed for general
    # two-line intervals. The 45-case instance happens to have a tight one.
    @lru_cache(maxsize=None)
    def packing(rows):
        if not rows:
            return ()
        first, rest = rows[0], rows[1:]
        take = (first,) + packing(tuple(x for x in rest if not (x & first)))
        return max(take, packing(rest), key=len)

    witness = packing(tuple(active))
    require(all(x in demands for x in witness) and
            all(not a & b for a, b in combinations(witness, 2)), "bad lower certificate")
    return result, witness


def either_menu(pairs):
    groups = defaultdict(set)
    forced = [set(), set()]
    for both in pairs:
        f, mask = options(both)
        groups[f].add(mask)
        if both[0][0] != both[1][0]:
            b = int(both[0][0] > both[1][0])
            forced[b].add(both[b])
    result, independent = [], 0
    for f, demands in sorted(groups.items()):
        chosen, witness = shortest_cover(demands)
        independent += len(witness)
        for i in chosen:
            b, n = divmod(i, f + 1)
            result.append((b, f - n, n))
    return result, independent, sum(len(stab(v)) for v in forced)


def destinations(pairs, menu):
    """Find a compact header for every pair of candidate intervals."""
    choices, single, counts = {}, Counter(), Counter()
    for both, mult in pairs.items():
        f, mask = options(both)
        hits = [(b, p, n) for b, p, n in menu
                if p + n == f and (mask >> (b * (f+1) + n)) & 1]
        require(hits, "support")
        choices[both] = hits
        counts[hits[0]] += mult
        if len(hits) == 1:
            single[hits[0]] += mult
    return choices, single, counts


def literal_menu(pairs, menu):
    """Move a final total into the positive list on three scarce rows."""
    choices, single, _ = destinations(pairs, menu)
    drop = {}
    for b, p, n in sorted(menu, key=lambda t: (t[1]+t[2], t[1], t[2])):
        if (b and single[b, p, n] == 1 and (0, n+1, p) in menu
                and p+n not in {a+c for _, a, c in drop}):
            drop[b, p, n] = (0, n+1, p)
        if len(menu) - len(drop) <= 256:
            break
    book = [w for w in menu if w not in drop]
    plan = {}
    for both, hits in choices.items():
        keep = [w for w in hits if w in book]
        if keep:
            b, _, n = keep[0]
            plan[both] = (book.index(keep[0]), b, n, False)
        else:
            b, _, n = hits[0]
            plan[both] = (book.index(drop[hits[0]]), b, n, True)
    extra = sum(pairs[k] for k, v in plan.items() if v[3])
    require(len(book) == 256 and extra == len(menu) - len(book), "excess cost")
    print("literal", drop, "extra", extra)
    return book, plan


def order_menu(pairs, menu):
    """One bit of polarity in the relative order of a pair of like signs."""
    choices, _, counts = destinations(pairs, menu)
    candidates = sorted((counts[0,p,n]+counts[1,p,n], p, n) for b,p,n in menu
                        if not b and max(p,n) >= 2 and (1,p,n) in menu)
    merge = {(p,n) for _,p,n in candidates[:len(menu)-256]}
    book = [(b,p,n) for b,p,n in menu if (p,n) not in merge]
    book += [(2,p,n) for p,n in sorted(merge)]
    plan = {}
    for both, hits in choices.items():
        b, p, n = hits[0]
        idx = book.index((2 if (p,n) in merge else b,p,n))
        plan[both] = (idx, b, n, False)
    special = sum(pairs[k] for k, v in plan.items() if book[v[0]][0] == 2)
    require(len(book) == 256, "order menu")
    print("ordered", sorted(merge), "special", special)
    return book, plan


def cover(den, limit=64):
    """Greedy one-byte length menu with at most floor(F/den) no-ops."""
    goal = [(p, f-p) for f in range(limit + 1) for p in range(f + 1)]
    masks = defaultdict(int)
    options = []
    for i, (p, n) in enumerate(goal):
        row = []
        for growth in range((p + n) // den + 1):
            for j in range(growth + 1):
                key = p + j, n + growth - j
                masks[key] |= 1 << i
                row.append(key)
        options.append(row)
    left = (1 << len(goal)) - 1
    menu = []
    while left:
        i = (left & -left).bit_length() - 1
        key = max(options[i], key=lambda w: (masks[w] & left).bit_count())
        left &= ~masks[key]
        menu.append(key)
    require(all(best(menu, (p+n, n, n))[0] * den <= p+n for p, n in goal), "cover")
    return menu


def restrict(item, width):
    """Minimize split-loop remainder cost *after* minimizing term count."""
    f, lo, hi = item
    if width == 2:
        preferred = [i for i in range(lo, hi+1) if (f & 1) or i & 1]
    elif width == 4:
        preferred = [i for i in range(lo, hi+1) if i % 4 <= f % 4]
    else:
        return 0, item
    if not preferred:
        return 1, item
    return 0, (f, preferred[0], preferred[-1])


def priced_menu(items, width):
    groups = [set(), set()]
    for item in items:
        c, trimmed = restrict(item, width)
        groups[c].add(trimmed)
    return stab(groups[0]) + stab(groups[1])


def exact_choice(menu, item, width=0):
    target, (f, lo, hi) = restrict(item, width)
    for code, (p, n) in enumerate(menu):
        if p+n == f and lo <= n <= hi and restrict((f, n, n), width)[0] == target:
            return code
    raise ValueError("missing shortest split")


def tally(words):
    fixed, free, pairs = Counter(), Counter(), Counter()
    greedy = set()
    gains, paid, counts = 0, 0, Counter()
    for x, mult in Counter(words).items():
        quote = interval(x, 128)
        d = x ^ (x >> 1)
        odd = 0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
        paired = ((d + (d & ~(d << 1) & ~odd)) ^ odd) & d
        n = (d & ~(paired >> 1) & ~x).bit_count()
        f, lo, hi = quote
        require(lo <= n <= hi, "fixed left-to-right pairing")
        greedy.add((f-n,n))
        counts["choices"] += (lo < hi) * mult
        for width in (2,4):
            counts["improve"+str(width)] += mult * (
                restrict((f,n,n), width)[0] - restrict(quote, width)[0])
        last = x >> 127
        comp = interval(x ^ ((1 << 128) - 1), 128)
        pairs[quote, comp] += mult
        other = comp if last else quote
        f, c, q, g, y = votes(x, 128)
        require(other[0] == f and g <= min(c, q) <= g+1, "complement")
        fixed[quote] += mult
        free[(last,) + other] += mult
        gains += mult * (g < min(c, q))
        # Both counts below include one lookup of P_k on rows needing it.
        paid += mult * (g + last - min(c, q) - int(c > q))
        counts.update(signed=mult*quote[0], free=mult*f, flip=mult*min(c, q), g=mult*g,
                      sign=mult*y, tail=mult*last, correction=mult*(q < c))
    require(counts["flip"] - counts["g"] == gains, "gain units")
    return fixed, free, gains, paid, counts, pairs, greedy


def describe(fixed, free, masks):
    fixed_menu, free_menu = masks
    menus = [priced_menu(fixed, width) for width in (0, 2, 4)]
    free_size = sum(len(stab(v[1:] for v in free if v[0] == side)) for side in (0, 1))
    rows = sum(fixed.values())
    pad = sum(mult * best(fixed_menu, item)[0] for item, mult in fixed.items())
    pad_free = sum(mult * best(free_menu, item[1:])[0] for item, mult in free.items())
    return (rows, *(len(book) for book in menus), free_size, pad, pad_free)


def make_table(b):
    singles = [tuple(b[i:i+4]) for i in range(0, len(b), 4)]
    acc, prefixes = (0, 0, 0, 0), []
    for v in singles:
        acc = tuple(x+y for x, y in zip(acc, v))
        prefixes.append(acc)
    return singles + prefixes[1:]


def multiply(source, menu, table):
    """The decoder sees only bytes, lookup tables and the two sign lengths."""
    out, i = sha256(), 0
    while i < len(source):
        code = 2 * source[i]
        left, right = menu[code:code+2]
        p, n, side = left & 127, right & 127, left >> 7
        i += 1
        if right & 128:
            j = i if p >= 2 else i + p
            require(source[j] != source[j+1], "missing polarity bit")
            side = source[j] > source[j+1]
        a = b = c = d = 0
        for j in source[i:i+p]:
            w, x, y, z = table[j]
            a, b, c, d = a+w, b+x, c+y, d+z
        i += p
        for j in source[i:i+n]:
            w, x, y, z = table[j]
            a, b, c, d = a-w, b-x, c-y, d-z
        i += n
        if side:
            w, x, y, z = table[-1]
            a, b, c, d = w-a, x-b, y-c, z-d
        out.update(pack("<4i", a, b, c, d))
    require(i == len(source), "truncated stream")
    return out.hexdigest()


def wire(menu):
    require(len(menu) <= 256, "one-byte menu")
    require(all(b in (0,1,2) and min(p,n) >= 0 and p+n <= 64 and
                (b != 2 or max(p,n) >= 2) for b,p,n in menu), "length encoding")
    return bytes(w for b,p,n in menu for w in (p + 128*(b == 1), n + 128*(b == 2)))


def products(rows, menu, width, compact):
    from row_turns_arm import contents
    tables = {"fixed": wire([(0,p,n) for p,n in menu])}
    tables.update({key: wire(book) for key,(book,_) in compact.items()})
    digest = {key: sha256(data) for key,data in tables.items()}
    lengths = Counter()
    choices = {}
    verified = 0
    for r in rows:
        words, b = contents(r)
        table = make_table(b)
        encoded = {key:{} for key in tables}
        for x in set(words):
            item = interval(x, 128)
            if item not in choices:
                choices[item] = exact_choice(menu, item, width)
            idx = choices[item]
            p, n = menu[idx]
            plus, minus = recover(x, 128, n)
            require((len(plus), len(minus)) == (p, n), "lengths")
            encoded["fixed"][x] = bytes([idx]) + plus + minus
            inv = x ^ ((1 << 128) - 1)
            both = item, interval(inv, 128)
            cache = {(0,n):(plus,minus)}
            for key, (book, plan) in compact.items():
                idx, side, n, expand = plan[both]
                if (side,n) not in cache:
                    cache[side,n] = recover(inv if side else x, 128, n)
                plus, minus = cache[side,n]
                if expand:
                    plus, minus = bytes([254]) + minus, plus
                tag, p, n = book[idx]
                require((len(plus), len(minus)) == (p, n), "free lengths")
                body = bytearray(plus + minus)
                if tag == 2:
                    j = 0 if p >= 2 else p
                    if (body[j] > body[j+1]) != bool(side):
                        body[j], body[j+1] = body[j+1], body[j]
                encoded[key][x] = bytes([idx]) + body
        for key, data in encoded.items():
            body = b"".join(data[x] for x in words)
            lengths[key] += len(body)
            require(multiply(body, tables[key], table) == r["answer"], "incorrect " + key + " " + r["case"])
            digest[key].update(body)
        verified += 4 * len(words)
    m = verified // 4
    f, free = (sum(int(r[k]) for r in rows) for k in ("signed","free"))
    require(lengths == {"fixed":m+f,"literal":m+free+3,"ordered":m+free}, "body lengths")
    for key, data in tables.items():
        print("verified", verified, "outputs", key, "width", width, "total bytes",
              len(data)+lengths[key], "sha256", digest[key].hexdigest())


def fixtures(masks, width):
    from row_turns_arm import ROOT, read, contents
    cases = list(read(ROOT / "cases.csv"))
    require(len(cases) == 45, "turns roster")
    overall = {}
    combined, canonical = Counter(), set()
    print("case rows exact two four free padded padded_free g_gain paid_delta")
    for count, r in enumerate(cases, 1):
        fixed, free, gains, paid, counts, pairs, greedy = tally(contents(r)[0])
        combined.update(pairs)
        canonical.update(greedy)
        if count in (14, 21, 33, 45):
            menu, lower, forced = either_menu(combined)
            print("both polarities", count, "minimum", len(menu), "packing", lower,
                  "forced", forced, "canonical fixed", len(canonical))
            expected = {14:(190,189,176), 21:(256,254,229), 33:(257,255,232), 45:(259,257,234)}
            require(lower == len(menu) and (lower,forced,len(canonical)) == expected[count],
                    "either menu size")
        require(all(counts[s] == int(r[s]) for s in ("signed", "free", "flip")), "manifest")
        stats = describe(fixed, free, masks)
        print(r["case"], *stats, gains, paid)
        for band in (r["band"], "all"):
            if band not in overall:
                overall[band] = Counter(), Counter(), Counter()
            x, y, z = overall[band]
            x.update(fixed)
            y.update(free)
            z.update(counts)
    for band, (fixed, free, z) in overall.items():
        stats = describe(fixed, free, masks)
        print("joint", band, *stats, dict(z))
        if band == "all":
            require(stats == (306815,157,172,164,266,208053,417972), "joint inventory")
            require((z["choices"],z["improve2"],z["improve4"]) == (96291,34478,35054),
                    "residue savings")
        if band == "public":
            require(stats == (101687,121,130,127,198,30055,89484), "public inventory")
    compact = dict(literal=literal_menu(combined, menu), ordered=order_menu(combined, menu))
    if width is not None:
        products(cases, priced_menu(overall["all"][0], width), width, compact)


def undo_edges(d):
    """Invert d = x xor (x >> 1), with terminal zero."""
    x = 0
    while d:
        x ^= d
        d >>= 1
    return x


def universal(k):
    t = (k + 1) // 2
    return 2 + (t * (t-1)) // 2 + (k % 2 == 0 and k >= 4)


def witnesses(k):
    """Force each negative count below the largest f, and either extreme at it."""
    limit = (k + 1) // 2
    for f in range(1, limit):
        for n in range(f):
            edges = "1"*(2*n) + "010" + "1"*(2*(f-1-n))
            require(len(edges) <= k, "witness width")
            x = undo_edges(int(edges[::-1], 2))
            require(interval(x, k) == (f, n, n), "forced sign count")
    x = undo_edges((1 << k) - 1)
    if k % 2:
        require(interval(x, k) == (limit, 0, limit-1), "odd maximum")
    else:
        require(interval(x, k) == (limit, 0, 0), "positive maximum")
        y = undo_edges((1 << (k-2)) - 1 + (1 << (k-1)))
        require(interval(y, k) == (limit, limit-1, limit-1), "negative maximum")
    if k > 1:
        p = (k-2)//6
        edges = (("110"*p) + "10" + ("110"*p))[:-1]
        z = undo_edges(int(edges[::-1], 2))
        f, _, _, g, _ = votes(z, k)
        require((f, g) == (2*p+1, 3*p+1), "sharp bound")
        b = [257**j for j in range(k)]
        require(decode_g(encode_g(z, k), b) == sum(v for j,v in enumerate(b) if z >> j & 1),
                "extreme signed header")


def independent(k):
    """BFS with arbitrary signed atoms. Record *all* shortest negative counts."""
    b = [(2*k + 1)**j for j in range(k)]
    terms = set(b + [sum(b[:i+1]) for i in range(1,k)])
    todo = {sum(v for i,v in enumerate(b) if x >> i & 1):x for x in range(1 << k)}
    layer, seen = {0:1}, {0}
    for depth in range(k+1):
        for v in layer.keys() & todo.keys():
            f, lo, hi = interval(todo.pop(v), k)
            require(f == depth and layer[v] == (2 << hi) - (1 << lo), "BFS split set")
        if not todo:
            break
        following = defaultdict(int)
        for v, options in layer.items():
            for w in terms:
                if v + w not in seen:
                    following[v+w] |= options
                if v - w not in seen:
                    following[v-w] |= options << 1
        seen.update(following)
        layer = following
    require(not todo, "BFS coverage")


def check_small(k):
    b = [(2*k+1)**i for i in range(k)]
    table = b + [sum(b[:j+1]) for j in range(1, k)]
    masks = set()
    for x in range(1 << k):
        y = x ^ ((1 << k) - 1)
        item = interval(x,k)
        f, lo, hi = item
        masks.add(item)
        w = x.bit_count()
        require(f <= min(w, k+1-w) and (f == 0 or hi < f), "sign bound")
        want = sum(v for i,v in enumerate(b) if x >> i & 1)
        for n in range(lo, hi+1):
            plus, minus = recover(x,k,n)
            require(len(plus)+len(minus) == f and len(minus) == n, "reconstruction")
            require(sum(table[j] for j in plus)-sum(table[j] for j in minus) == want,
                    "formal vector")
        free, c, q, g, orient = votes(x,k)
        def one_side(a):
            return (a & ~(((a << 1) | 1) & (a >> 1))).bit_count()
        require((c,q) == (one_side(x),one_side(y)), "minority vote identity")
        h = min(c,q)
        require(free == min(f,interval(y,k)[0]) and free <= g <= h <= g+1, "free endpoint")
        p = max(0, (k-2)//6)
        require(2*h <= 3*free and g*(2*p+1) <= free*(3*p+1), "guarantee")
        if free:
            d = (x ^ (x >> 1)) & ((1 << (k-1)) - 1)
            runs = [len(r) for r in bin(d)[2:].split("0") if r]
            tight = (c == q and not d >> (k-2) and runs.count(1) == 1 and max(runs) <= 2)
            require((2*h == 3*free) == tight, "equality conditions")
        require(decode_g(encode_g(x,k),b) == want and orient in (0,1), "G decoding")
    require(len(stab(masks)) == universal(k), "universal menu")
    for width in (0, 2, 4):
        menu = priced_menu(masks, width)
        for item in masks:
            exact_choice(menu, item, width)


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="read all 45 local turns fixtures")
    parser.add_argument("--counts-only", action="store_true", help="skip the three full decoders")
    parser.add_argument("--width", type=int, choices=(0, 2, 4), default=0,
                        help="also price split-loop remainders at this width for the fixed menu")
    args = parser.parse_args()
    for k in range(1, 9):
        independent(k)
    for k in range(1, 15):
        check_small(k)
    for k in range(1, 129):
        witnesses(k)
    masks = cover(7), cover(4)
    require(tuple(map(len, masks)) == (232,113), "greedy menu sizes")
    require([universal(k) for k in (46,47,128)] == [256,278,2019], "threshold")
    print("BFS 1..8, all splits and votes 1..14, witnesses 1..128, covers 232/113")
    if args.fixtures:
        fixtures(masks, None if args.counts_only else args.width)


if __name__ == "__main__":
    main()
