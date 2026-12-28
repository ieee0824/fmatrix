"""Fixed-width ternary tables, cyclic displacements and packed output recycling.

Only the 26 development cases from trit_pilot are used by --fixtures.
Numbers are a model of ARMv6 instruction positions, never measured times.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from functools import lru_cache
from hashlib import sha256
from struct import pack, unpack_from

from trit_pilot import cases, make, require


def cycle(g):
    """Walk the even physical groups forward and the odd ones backward."""
    return tuple(range(0, g, 2)) + tuple(reversed(range(1, g, 2)))


def digits(q, w):
    return tuple(q // (3**i) % 3 - 1 for i in range(w))


def number(row):
    value = 0
    for t in reversed(row):
        value = 3*value + 1+t
    return value


@lru_cache(None)
def gray(w):
    """Return a path, its inverse rank and a list of signed unit moves."""
    if w == 0:
        path = ((),)
    elif w == 1:
        path = ((1,), (0,), (-1,))
    else:
        two = ((0, 0), (1, 0), (1, -1), (0, -1), (-1, -1),
               (-1, 0), (-1, 1), (0, 1), (1, 1))
        prev = gray(w-2)[0]
        path = tuple(t + suffix for i, suffix in enumerate(two)
                     for t in (prev[::-1] if i % 2 else prev))
    rank = [None] * 3**w
    moves = []
    for i, p in enumerate(path):
        q = number(p)
        require(rank[q] is None and digits(q, w) == p, "gray permutation")
        rank[q] = i
        if i:
            diff = [(j, a-b) for j, (a, b) in enumerate(zip(p, path[i-1])) if a != b]
            require(len(diff) == 1 and abs(diff[0][1]) == 1, "gray move")
            moves.append(diff[0])
    require(None not in rank, "incomplete path")
    return path, bytes(rank), tuple(moves)


def full_cost(w):
    # BL, LDM of w input rows, save/restore B and LR. Of 13 registers,
    # 2*w hold inputs and one holds the store pointer.
    n, batch = 3**w, 6-w
    return 4 + 2*w + 2*(n-1) + 2*(w % 2 == 0) + (n+batch-1)//batch


@lru_cache(None)
def handler(q, w):
    """Direct handler: raw input SXTAB16, negatives first, then positives."""
    v = digits(q, w)
    neg, pos = v.count(-1), v.count(1)
    return 6 + 2*(neg+pos) + 2*int(neg > 0 or pos == 0)


@dataclass(frozen=True)
class Columns:
    codes: tuple        # natural balanced codes per physical group
    widths: tuple
    seen: tuple         # sorted observed codes


def columns(c, w):
    require(c.k == 128 and 1 <= c.m <= 4096 and w in (4, 5), "panel")
    widths = tuple(min(w, 128-j) for j in range(0, 128, w))
    codes = tuple(bytes(number(row[j:j+w]) for row in c.rows) for j in range(0, 128, w))
    return Columns(codes, widths, tuple(bytes(sorted(set(v))) for v in codes))


def split(sizes, w, cap):
    """Yield first group, group count and the number using the first base.

    A zero cap means the all-resident control. Width 4 uses cyclic addressing.
    Width 5 small stages use one or two <=256-slot banks.
    """
    i = 0
    while i < len(sizes):
        j = i
        n = 0
        limit = (cap if w == 4 else 256) if cap else sum(sizes)
        while j < len(sizes) and n + sizes[j] <= limit:
            n += sizes[j]
            j += 1
        require(j > i, "bank overflow")
        cut = j-i
        if w == 5 and cap == 512:
            n = 0
            while j < len(sizes) and n + sizes[j] <= 256:
                n += sizes[j]
                j += 1
        yield i, j-i, cut
        i = j


def bases(sizes):
    b = [0]
    for n in sizes:
        b.append(b[-1]+n)
    return b


@dataclass(frozen=True)
class Plan:
    width: int
    cap: int
    observed: bool
    m: int
    data: bytes


def encode(c, col, w, cap, observed):
    """Full width four uses 32 B per row, in pass order. Other formats use
    a recipe, then all aligned groups of four rows, then all scalar tails.
    """
    recipe, main, tail = bytearray(), bytearray(), bytearray()
    rowwise = w == 4 and not observed
    rows = bytearray(32*c.m) if rowwise else None
    sizes = [len(v) for v in col.seen] if observed else [3**h for h in col.widths]
    for i, g, cut in split(sizes, w, cap):
        start = bases(sizes[i:i+g])
        cursor = start[1] if w == 4 and g > 1 else 0
        second = start[cut] if cut < g else 0
        if observed:
            recipe.extend(pack("<BBH", g, cut, 8*(cursor or second)))
            if w == 5 and not cap:
                recipe.extend(sizes[i:i+g])
        columns_by_group = []
        for j in range(i, i+g):
            if observed:
                codes = col.seen[j]
                recipe.append(len(codes))
                recipe.extend(codes)
                index = bytearray(256)
                for k, q in enumerate(codes):
                    index[q] = k
            else:
                index = gray(col.widths[j])[1]
            columns_by_group.append(bytes(index[q] for q in col.codes[j]))
        # Every descriptor starts at an aligned word. The recipes within
        # each stage are byte streams and do not need internal alignment.
        recipe.extend(bytes(-len(recipe) % 4))
        order = cycle(g) if w == 4 else tuple(range(g))
        for r in range(c.m):
            data = main if r < c.m//4*4 else tail
            for h, j in enumerate(order):
                code = columns_by_group[j][r]
                if w == 4 and g > 1:
                    pos = start[j]+code
                    delta = abs(pos-cursor)
                    if rowwise:
                        rows[32*r+i+h] = delta
                    else:
                        data.append(delta)
                    cursor = pos
                elif w == 5 and cap:
                    data.append(start[j]+code-(second if j >= cut else 0))
                elif rowwise:
                    rows[32*r+i+h] = code
                else:
                    data.append(code)
    recipe.extend(bytes(-len(recipe) % 4))
    return Plan(w, cap, observed, c.m, bytes(rows if rowwise else recipe + main + tail))


def full4(c, cap):
    """32-byte rows for the ARM control. cap is 256, 512 or 0 for resident."""
    require(cap in (256, 512, 0), "width-four slot budget")
    return encode(c, columns(c, 4), 4, cap, False).data


def table(b, catalog):
    """Build directly from B. Returns values, natural labels, model cost."""
    w = len(b)
    if catalog is None:
        path, _, moves = gray(w)
        v = b[0] if w % 2 else (0, 0, 0, 0)
        values = [v]
        for j, sign in moves:
            v = tuple(x + sign*y for x, y in zip(v, b[j]))
            values.append(v)
        return values, [number(row) for row in path], full_cost(w)
    values, cost = [], 6
    for q in catalog:
        trits = digits(q, w)
        v = tuple(sum(t*row[l] for t, row in zip(trits, b)) for l in range(4))
        values.append(v)
        cost += handler(q, w)
    return values, list(catalog), cost


def layout(plan):
    """Parse the encoded recipe independently of the encoder's stage list."""
    w, cap, data = plan.width, plan.cap, plan.data
    n = (128+w-1)//w
    i = addr = 0
    stages = []
    while i < n:
        if plan.observed:
            g, cut, disp = unpack_from("<BBH", data, addr)
            addr += 4
            require(1 <= cut <= g <= n-i and disp % 8 == 0, "observed stage bounds")
            init = disp//8
            if w == 5 and not cap:
                lengths = data[addr:addr+g]
                addr += g
            cats = []
            for _ in range(g):
                length = data[addr]
                seq = data[addr+1:addr+1+length]
                require(length and len(seq) == length and list(seq) == sorted(set(seq)), "catalog")
                cats.append(seq)
                addr += 1+length
            sizes = list(map(len, cats))
            if w == 5 and not cap:
                require(sizes == list(lengths), "resident strides")
            rounded = (addr+3)//4*4
            require(not any(data[addr:rounded]), "recipe padding")
            addr = rounded
        else:
            g = min(n-i, cap // 3**w if cap else n)
            cut = 1 if w == 5 and cap else g
            sizes = [3**min(128-w*j, w) for j in range(i, i+g)]
            cats = [None]*g
            init = sizes[0] if g > 1 and (w == 4 or cap) else 0
        base = bases(sizes)
        require(not cap or base[-1] <= cap, "right table budget")
        if w == 4:
            require(cut == g and init == (base[1] if g > 1 else 0), "cycle origin")
        elif cap:
            require(base[cut] <= 256 and base[-1]-base[cut] <= 256, "byte-offset banks")
            require(init == (base[cut] if cut < g else 0), "bank origin")
        stages.append((i, g, cut, init, base, cats))
        i += g
    padded = (addr+3)//4*4
    require(not any(data[addr:padded]) and padded+n*plan.m == len(data), "wire size")
    return stages, padded


def scan_cost(plan, i, g, cut, first, last):
    """Four-row bulk and byte-at-a-time remainder. See TRIT_BLOCK_BASIS."""
    q, r = divmod(plan.m, 4)
    m = plan.m
    # Whole words: one load for four IDs. Tail: one LDRB and one LSL.
    loads = q*g + r*g
    if plan.width == 4 and not plan.observed:
        loads = m*((i % 4 + g + 3)//4)
    terms = 4*g*m + loads - 2*first*m
    if plan.width == 5 and not plan.cap:
        # Restore base and move one table width after each group.
        terms += m * (1+(g-1)*(1+int(plan.observed)))
    # A single base leaves space to keep two rows in registers.
    calls = (2*q + r) if cut == g and not last else m
    output = (0 if first else calls) + (5*m if last else calls)
    # Four-row loop, tail loop and per-stage setup.
    control = 2*(q+r) + 16 + 7*int(plan.observed)
    if plan.width == 5 and not plan.cap and plan.observed:
        control += 4  # retain and skip the extra array of width strides
    return terms+output+control


def signed16(x):
    return ((x & 65535) ^ 32768) - 32768


def execute(c, col, plan):
    """Read only the wire and B for the arithmetic. Also audit each decoded
    coefficient pattern against the original natural ternary codes.
    """
    stages, main = layout(plan)
    w, cap, m, data = plan.width, plan.cap, plan.m, plan.data
    n = (128+w-1)//w
    tail = main + (m//4*4)*n
    body_start = main
    out = [None]*(m*4)
    work = right = reads = writes = 0
    scan = 6
    built = 0
    for no, (i, g, cut, init, start, cats) in enumerate(stages):
        first, last = no == 0, no+1 == len(stages)
        values, labels = [], []
        for j, cat in enumerate(cats, i):
            v, q, cost = table(c.b[w*j:w*j+w], cat)
            require(len(v) == start[j-i+1]-start[j-i], "physical size")
            values.extend(v)
            labels.extend(q)
            right += cost
        built += len(values)
        work = max(work, 8*len(values))
        scan += scan_cost(plan, i, g, cut, first, last)
        reads += (not first)*8*m
        writes += (16 if last else 8)*m
        cursor = init
        order = cycle(g) if w == 4 else tuple(range(g))
        for r in range(m):
            if r < m//4*4:
                p = main
                main += g
            else:
                p = tail
                tail += g
            if w == 4 and not plan.observed:
                p = 32*r+i
            ptr = 2*m + 2*r
            if first:
                a = b = d = e = 0
            else:
                u, v = out[ptr], out[ptr+1]
                a, b, d, e = signed16(u), signed16(v), signed16(u >> 16), signed16(v >> 16)
            for h, j in enumerate(order):
                code = data[p+h]
                if w == 4 and g > 1:
                    require(0 < code <= 242, "cyclic displacement")
                    cursor += code if 1 <= h <= g//2 else -code
                    pos = cursor
                elif w == 5 and cap:
                    pos = code+(init if j >= cut else 0)
                else:
                    pos = start[j]+code
                if not (start[j] <= pos < start[j+1] and labels[pos] == col.codes[i+j][r]):
                    raise ValueError(("decoded pattern", r, i, j, pos))
                x, y, z, t = values[pos]
                a += x
                b += y
                d += z
                e += t
            require(max(abs(a), abs(b), abs(d), abs(e)) <= 16384, "partial range")
            if last:
                out[4*r:4*r+4] = a, b, d, e
                require((a, b, d, e) == c.expected[r], "product")
            else:
                out[ptr] = (a & 65535) | ((d & 65535) << 16)
                out[ptr+1] = (b & 65535) | ((e & 65535) << 16)
    require(main == body_start+(m//4*4)*n and tail == len(data), "reader end")
    return dict(left=len(data), table=work, terms=n*m, scan=scan, right=right,
                total=right+scan, passes=len(stages), read=reads, write=writes,
                built=built, recipe=body_start, peak=n)


def compare(c, hashes=None):
    result = {}
    for w in (4, 5):
        col = columns(c, w)
        for obs in (False, True):
            for cap in (256, 512, 0):
                key = ("seen" if obs else "full")+str(w)+"-"+({256:"2",512:"4",0:"big"}[cap])
                p = encode(c, col, w, cap, obs)
                result[key] = execute(c, col, p)
                if hashes is not None and w == 4 and not obs:
                    hashes[cap].update(p.data)
    return result


def checks():
    for w in (3, 4, 5):
        path, rank, moves = gray(w)
        require(len(path) == len(rank) == len(moves)+1 == 3**w, "path")
        b = ((-128, 127, -128, 127), (127, -128, 0, 1), (0, -128, 2, 3),
             (-128, 0, 127, -1), (127, -1, -128, -128))[:w]
        values, labels, _ = table(b, None)
        direct, _, _ = table(b, range(3**w))
        for q in range(3**w):
            require(values[rank[q]] == direct[q] and labels[rank[q]] == q,
                    "Gray expansion, including signed-byte endpoints")
    for g in range(2, 33):
        order = cycle(g)
        require(sorted(order) == list(range(g)) and order[-1] == 1, "permutation")
        for j, y in enumerate(order):
            x = order[j-1]
            require(1 <= abs(y-x) <= 2 and (y > x) == (1 <= j <= g//2),
                    "fixed direction and row restart")
            for u in (0, 80):
                for v in (0, 80):
                    require(1 <= abs(81*(y-x)+v-u) <= 242, "byte range")
    for m in (1, 2, 3, 4, 5, 7):
        c = make("test", "tiny", [(i % 3-1,)*128 for i in range(m)], 10)
        rows = compare(c)
        require([rows["full4-"+tag]["passes"] for tag in ("2", "4", "big")] == [11, 6, 1],
                "full4 passes")
        require([rows["full5-"+tag]["passes"] for tag in ("2", "4", "big")] == [26, 13, 1],
                "full5 passes")
        require(rows["full4-2"]["left"] == 32*m and rows["full5-4"]["left"] == 26*m,
                "no padding in the full streams")
    # One observed cell followed by 31 complete groups leaves a singleton
    # last pass, for which no directional assumption is possible.
    c = make("test", "singleton", [(0,)*4 + digits(q, 4)*31 for q in range(81)], 12)
    cols = columns(c, 4)
    p = encode(c, cols, 4, 256, True)
    require(layout(p)[0][-1][1] == 1, "singleton pass")
    execute(c, cols, p)
    # Row 0 reaches the largest step. Row 1 begins with another ID and
    # must continue from the previous cursor. A row-local reset is wrong.
    path = gray(4)[0]
    rows = [path[0]+path[80]+path[80]+path[0]*29, path[80]+path[0]*31]
    c = make("test", "seam", rows, 15)
    wire = full4(c, 256)
    require(wire[:3] == bytes((81, 242, 81)) and wire[32] == 81, "cyclic endpoints")
    require(wire[32] != 81-80, "reset would select the wrong item")
    compare(c)
    # Every width-five code and all 27 codes in the three-column tail.
    c = make("test", "full", [digits(q, 5)*25+digits(q % 27, 3) for q in range(243)], 3)
    s = compare(c)
    require(s["seen5-2"]["built"] == 6102 and s["seen4-2"]["left"] > 32*c.m,
            "complete width-five codebook")


def fixtures(detail=False):
    from trit_book_review import selections, tables as originals
    old = {(r["case"], r["cap_B"]): r for r in selections(*originals())
           if r["scope"] == "all" and r["limit"] == "named"}
    total, tables, counts = defaultdict(Counter), Counter(), Counter()
    digests = {cap: sha256() for cap in (256, 512, 0)}
    choices = defaultdict(Counter)
    for c in cases():
        result = compare(c, digests)
        for key, r in result.items():
            total[key].update(r)
            tables[key] = max(tables[key], r["table"])
            total[key]["fits"] += int(r["left"] <= 32*c.m)
            if detail:
                print(c.name, key, r["left"], r["table"], r["passes"], r["total"])
        counts["cases"] += 1
        counts["rows"] += c.m
        for cap in (2, 4):
            ref = old["book-"+c.name[5:], cap*1024]
            methods = (name for name in result if name.endswith("-"+str(cap)))
            key = min(methods, key=lambda name: (result[name]["total"], result[name]["left"],
                                                result[name]["table"], name))
            x, y = ref["total"], result[key]["total"]
            choices[cap].update(before=x, after=min(x, y), full4=min(x, result["full4-"+str(cap)]["total"]))
            if y < x:
                print("improvement", cap, c.name, ref["method"], x, key, y)
        for w in (4, 5):
            for tag in ("2", "4", "big"):
                family = str(w)+"-"+tag
                full, seen = (result[prefix+family]["total"] for prefix in ("full", "seen"))
                counts["win"+family] += int(seen < full)
                counts["tie"+family] += int(seen == full)
    require(counts["cases"] == 26 and counts["rows"] == 34738, "development roster")
    print("method left_B maxTable_B lookups scan right total passes read_B write_B built recipe_B fits32m")
    for name, r in total.items():
        print(name, r["left"], tables[name], *(r[k] for k in
              ("terms", "scan", "right", "total", "passes", "read", "write", "built", "recipe", "fits")))
    print(dict(counts))
    for cap, summary in choices.items():
        print("selection", cap, dict(summary))
    names = ("98e014eba370501fbad545abdd066bd6d3f3536fe181f6566b983d7e7b7ceb8f",
             "8ba0d3a8ba5326d5391b0dbb498ae12cd24709719c8a77bccf3983b5813ac909",
             "6e29b57276cc3c8bb78d52673bb367a925b3e26a8c72d79bf0977fa9317f671e")
    for (cap, h), target in zip(digests.items(), names):
        require(h.hexdigest() == target, "packed controls")
        print("SHA256", cap, target)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true")
    parser.add_argument("--detail", action="store_true")
    args = parser.parse_args()
    checks()
    if args.fixtures or args.detail:
        fixtures(args.detail)
    else:
        print("ternary block edge cases passed")
