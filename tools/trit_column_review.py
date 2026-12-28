"""Narrow products, exact byte bounds and explicit traffic. No timing.

Use --check for synthetic inputs, --fixtures for the 26 development
panels. All encodings here are research controls, not new Go formats.
"""
from argparse import ArgumentParser
from itertools import product
from collections import Counter
from trit_general_review import require, ceil_div, features, segments


def exact_bytes(digits):
    """Minimum for a fixed-length code over all ternary words."""
    return ceil_div((3**digits - 1).bit_length(), 8)


def sizes(m, r):
    require(m > 0 and 1 <= r <= 3, "tail shape")
    bits = (3**r-1).bit_length()
    return dict(row=m, two=ceil_div(2*m*r, 8), field=ceil_div(bits*m, 8),
                five=ceil_div(m*r, 5), dense=exact_bytes(m*r))


def compact(rows, mode):
    """Store a single contiguous stream. Width and row count are given."""
    m, r = len(rows), len(rows[0])
    out = 0
    for i, row in enumerate(rows):
        require(len(row) == r and set(row) <= {-1, 0, 1}, "trit")
        for j, x in enumerate(row):
            h = i*r+j
            if mode == "two":
                out |= (x % 4) << (2*h)
            elif mode in ("row", "field"):
                bits = 8 if mode == "row" else (3**r-1).bit_length()
                out += (x % 3)*3**j << (bits*i)
            elif mode == "five":
                out += (x % 3)*3**(h%5) << (8*(h//5))
            else:
                require(mode == "dense", "unknown style")
                out += (x % 3)*3**h
    return out.to_bytes(sizes(m, r)[mode], "little")


def decode(data, mode, m, r):
    require(len(data) == sizes(m, r)[mode], "record length")
    if mode in ("field", "row"):
        bits = (3**r-1).bit_length() if mode == "field" else 8
        radix, length = 3, r
    elif mode == "two":
        bits, radix, length = 2, 4, 1
    elif mode == "five":
        bits, radix, length = 8, 3, 5
    else:
        require(mode == "dense", "layout")
        bits, radix, length = 8*len(data), 3, m*r
    buf = int.from_bytes(data, "little")
    digits = []
    while len(digits) < m*r:
        buf, word = divmod(buf, 1 << bits)
        for _ in range(min(m*r-len(digits), length)):
            word, digit = divmod(word, radix)
            require(digit in (0, 1, radix-1), "reserved trit")
            digits.append(-1 if digit == radix-1 else digit)
        require(word == 0, "unused high trits")
    require(buf == 0, "tail padding")
    return [tuple(digits[i:i+r]) for i in range(0, m*r, r)]


def cardinality():
    """The length field and arbitrary input-dependent metadata are distinct."""
    for n in range(1, 23):
        cap, count = 256**n, (256**(n+1)-1)//255
        require(3**(5*n) <= cap <= count, "base-3 byte")
        require((3**(5*n+1) <= cap) == (n == 22), "fixed length threshold")
        require((3**(5*n+1) <= count) == (n == 22), "all lengths threshold")
    require(3**112 > (256**23-1)//255, "22-byte limit")
    for r in range(1, 4):
        words = list(product((-1, 0, 1), repeat=r))
        rhs = (1, 3, 9)[:r]
        vals = {sum(x*v for x, v in zip(row, rhs)) for row in words}
        require(vals == set(range(-(3**r//2), 3**r//2+1)), "injective right")
        for d in range(1, 6):
            rows = words*d
            for mode in sizes(len(rows), r):
                raw = compact(rows, mode)
                require(decode(raw, mode, len(rows), r) == rows, "small end")
        # Leave no alignment or sign freedom in the synthetic boundary test.
        for m in (1, 2, 7, 8, 13, 110, 111, 509, 4096):
            rows = [words[(i*11+i//7) % len(words)] for i in range(m)]
            for mode in sizes(m, r):
                raw = compact(rows, mode)
                require(decode(raw, mode, m, r) == rows, "packed end")
            if m in (509, 4096):
                print("tail", m, r, sizes(m, r))
    # A -128 input times -1 cannot itself be represented in signed 8 bits.
    require((-1)*(-128) > 127 and 3*128 < 32768, "exact accumulation")



def extend(prefix, size):
    """Complete the unused edges of the ternary overlap graph."""
    edges = {}
    for w in product("012", repeat=size):
        word = "".join(w)
        if word not in prefix:
            edges.setdefault(word[:-1], []).append(word[1:])
    stack = [prefix[1-size:]]
    reverse_path = []
    while stack:
        here = stack[-1]
        if edges.get(here):
            stack.append(edges[here].pop())
        else:
            reverse_path.append(stack.pop())
    seq = prefix+"".join(x[-1] for x in reverse_path[-2::-1])
    require(len(seq) == 3**size+size-1 and
            len({seq[i:i+size] for i in range(3**size)}) == 3**size, "overlap graph")
    return seq


def windows():
    # No wraparound or unaligned integer lookup. Each index selects final rows.
    seq = extend("0010211220", 3)
    require(seq == "00102112202221210120111002000", "order three")
    packed = extend(extend(seq, 4), 5)
    require(len(packed) == 247, "order five")
    test = 0
    for q in range(243):
        x = (57*q) >> 9
        y = q-9*x
        require((x, y) == divmod(q, 9), "division by nine")
        pattern = seq[y:y+2]+seq[x:x+3]
        index = packed.index(pattern)
        require(0 <= index < 243, "single index")
        for n in (1, 2, 3, 4):
            b = (-128, 127, 0, -1)[:n]
            def table(code):
                return [tuple(v*(0, 1, -1)[int(c)] for v in b) for c in code]
            w = table(seq)
            one = table(packed)
            for r in range(1, 6):
                result = w[y:y+min(2, r)]+w[x:x+max(0,r-2)]
                require(result == one[index:index+r] == table(pattern[:r]), "tail rows")
                test += 1
    require(len({seq[q%9:q%9+2]+seq[q//9:q//9+3] for q in range(243)}) == 243,
            "distinct row blocks")
    print("windows", test, len(seq), len(packed))


def full(m, width):
    """Current A64 unrolled native path, DotProd and I8MM available."""
    require(width in (1, 2, 4) and 1 <= m <= 4096, "kernel")
    q, v = divmod(m, 8)
    r = [q, v//4, (v >> 1) & 1, v & 1]
    fixed, weights, single = {
        1: (15, (196, 98, 57, 53), 37),
        2: (33, (194, 97, 56, 52), 52),
        4: (10, (321, 184, 125, 120), 76),
    }[width]
    ops = single if m == 1 else fixed+sum(a*b for a, b in zip(r, weights))
    right = 128*width*(sum(r) if width == 4 else 1)
    return ops, right


def rowsplit(m, width, limit, policy):
    count = ceil_div(m, limit)
    base, rem = divmod(m, count)
    blocks = ([limit]*(count-1)+[m-limit*(count-1)] if policy == "fill"
              else [base+1]*rem+[base]*(count-rem))
    return sum(full(h, width)[0] for h in blocks)


def split_checks():
    """Among minimal-count strips, homogeneous vector favors 8-row units."""
    from trit_vector import price
    from trit_vector_one import price as short
    worst = 9999999
    for m in range(1, 4097):
        i, b = full(m, 4)
        require((i, b) == (price(m)["total"], price(m)["b_read"]), "R20 vector")
        x, bx = full(m, 1)
        y, by = full(m, 2)
        for r in (1, 2):
            p = short(m, r)
            require(full(m, r) == (p["total"], p["b_read"]), "short-vector reader")
        require(x < i and y < i and 2*x > y and x+y > i, "native prices")
        require(bx+by == 384, "right")
        worst = min(worst, x+y-i)
    require(worst == 11, "three-column minimum")
    # For limits multiple of 8, compare all prefix starts to the closed rule.
    for limit, w in product((8, 16, 32, 64), (1, 2, 4)):
        dp = [(0, 0)]
        free = [0]
        for m in range(1, limit*5+1):
            choices = [(1+dp[m-h][0], full(h, w)[0]+dp[m-h][1])
                       for h in range(1, min(m, limit)+1)]
            dp.append(min(choices))
            free.append(min(full(h, w)[0]+free[m-h] for h in range(1, min(m, limit)+1)))
            baseline = rowsplit(m, w, limit, "fill")
            save = {1:16, 2:0, 4:44}[w] if m % 2 and m % limit > 1 else 0
            require(dp[m] == (ceil_div(m, limit), baseline), "fewest")
            require(free[m] == baseline-save, "extra singleton")
    for w in (1, 2, 4):
        print("uniform 4097", w, rowsplit(4097, w, 4096, "fill"),
              rowsplit(4097, w, 4096, "balance"))
    for cap in (2048, 4096):
        sign = features((1, -1)*64)
        sparse = features((1,)+(0,)*127)
        seq = [sign]*2049+[sparse]*2048
        high = segments(seq, cap, limit=4096, policy="fixed")
        low = segments(seq, cap, limit=2049, policy="fixed")
        require(low[0] == segments(seq, cap)[0], "aligned transition")
        print("mixed 4097", cap, high, low)


def readers(n, live, policy):
    """Each entry is (first column, true width, width passed to the reader)."""
    for start in range(0, n, 4):
        t = min(n-start, 4)
        if policy == "split" and t == 3 and live:
            yield start, 2, 2
            yield start+2, 1, 1
        elif policy != "four" and (t == 1 or t == 2 and (live or policy == "paired")):
            yield start, t, t
        elif policy in ("split", "ones") and t == 2:
            yield start, 1, 1
            yield start+1, 1, 1
        else:
            yield start, t, 4


def footprints(heights, widths, used, n, policy="common"):
    """Full tiles support 1/2/4 columns, partial tiles support 1/4.

    Gather transfers and result stores are counted even for padded lanes.
    No internal partial-sum passes or caches. Assembly totals require k%128=0.
    """
    require(policy in ("common", "four", "stripe", "ones", "paired", "split"), "policy")
    all_full = all(w == 128 or not any(column)
                   for w, column in zip(widths, zip(*used), strict=True))
    seen = [False]*len(heights)
    v = Counter()
    for w, column in zip(widths, zip(*used), strict=True):
        if not any(column):
            continue
        wide = all_full if policy == "common" else w == 128
        v["unpriced"] += int(w < 128)
        for _, valid, take in readers(n, wide, policy):
            direct = take == n
            if not direct:
                v["gather"] += w*(valid+take)
                v["b_work"] = max(v["b_work"], w*take)
            for i, h in enumerate(heights):
                if not column[i]:
                    continue
                v["calls"] += 1
                if w == 128:
                    ops, b = full(h, take)
                    v["instructions"] += ops
                    v["a_kernel"] += 32*h
                    v["b_kernel"] += b
                if seen[i] or not direct:
                    v["temp_io"] += 4*h*(valid+take)
                    v["c_work"] = max(v["c_work"], 4*h*take)
                v["destination"] += 4*h*valid*(1+seen[i])
        seen = [x or y for x, y in zip(seen, column, strict=True)]
    v["destination"] += sum(4*h*n for h, x in zip(heights, seen) if not x)
    v["c_io"] = v["temp_io"]+v["destination"]
    v["outer"] = v["gather"]+v["c_io"]
    if not v["unpriced"]:
        v["all"] = v["outer"]+v["a_kernel"]+v["b_kernel"]
    return v


def replay(heights, widths, used, n, policy):
    """Reference GEMM with explicit staging and a poisoned destination."""
    m, k = sum(heights), sum(widths)
    a = [[0]*k for _ in range(m)]
    at = 0
    for h, row in zip(heights, used):
        offset = 0
        for w, live in zip(widths, row):
            if live:
                for i in range(at, at+h):
                    a[i][offset:offset+w] = [(z+i)%3-1 if z else -1 for z in range(w)]
            offset += w
        at += h
    right = [[(-128, 127, 1, 0, -1)[(3*q+j)%5] for j in range(n)] for q in range(k)]
    result = [[None]*n for _ in range(m)]
    calls = gather = output = cap_b = cap_c = 0
    base = 0
    for j, w in enumerate(widths):
        any_row = any(r[j] for r in used)
        wide = w == 128
        if policy == "common":
            wide = all(y == 128 or not any(r[h] for r in used) for h, y in enumerate(widths))
        for first, valid, take in readers(n, wide, policy):
            if not any_row:
                continue
            if take == n:
                b = right[base:base+w]
            else:
                b = [x[first:first+valid]+[0]*(take-valid) for x in right[base:base+w]]
                gather += w*(valid+take)
                cap_b = max(cap_b, w*take)
            top = 0
            for flag, h in zip(used, heights):
                if flag[j]:
                    calls += 1
                    for i in range(top, top+h):
                        x = [sum(v*t for v, t in zip(a[i][base:base+w], rhs)) for rhs in zip(*b)]
                        require(not any(x[valid:]), "padding")
                        if take != n or result[i][first] is not None:
                            output += 4*(len(x)+valid)
                            cap_c = max(cap_c, 4*take*h)
                        for col in range(valid):
                            old = result[i][first+col]
                            output += 4 if old is None else 8
                            result[i][first+col] = (old or 0)+x[col]
                top += h
        base += w
    for i, r in enumerate(result):
        if r[0] is None:
            result[i] = [0]*n
            output += 4*n
    require(result == [[sum(v*t for v, t in zip(row, col)) for col in zip(*right)] for row in a],
            "column reconstruction")
    v = footprints(heights, widths, used, n, policy)
    require((calls, gather, output, cap_b, cap_c) ==
            tuple(v[x] for x in ("calls", "gather", "c_io", "b_work", "c_work")), "accounting")


def shape_checks():
    tests = 0
    for bits in product((False, True), repeat=6):
        used = [bits[i:i+2] for i in range(0, 6, 2)]
        for n, p in product((1, 2, 3, 4, 5, 6, 7, 8, 9), ("four", "common", "stripe", "ones", "paired", "split")):
            replay((2, 2, 1), (128, 1), used, n, p)
            tests += 1
    print("staged products", tests)
    for k in (128, 129, 257):
        widths = (128,)*(k//128)+(1,)*(k%128)
        for n in (1, 2, 3, 4, 5, 6, 7, 8, 9):
            line = []
            for policy in ("four", "common", "stripe", "ones", "paired", "split"):
                v = footprints((509,), widths, [(True,)*len(widths)], n, policy)
                line.append(tuple(v[key] for key in ("gather", "c_io", "b_work", "c_work")))
            print("traffic", k, n, *line)
    for nums, want in ((1, (4, 20360, 1, 2036)), (2, (0, 20360, 0, 4072))):
        key = "ones" if nums == 1 else "paired"
        v = footprints((509,), (128, 1), [(True, True)], 2, key)
        require(tuple(v[k] for k in ("gather", "c_io", "b_work", "c_work")) == want,
                "depth 129")
    for m in range(1, 4097):
        a, r = divmod(m, 8)
        delta = 28*m+256-512*(a+r.bit_count())
        four = footprints((m,), (128,), [(True,)], 3)
        alt = footprints((m,), (128,), [(True,)], 3, "split")
        require(alt["all"]-four["all"] == delta <= -32, "three transfers")
    for hs, expected in (((16,), -320), ((8, 8), 64), ((7,), -1084), ((8,), -32)):
        x, y = (footprints(hs, (128,), [(True,)]*len(hs), 3, p) for p in ("common", "split"))
        require(y["all"]-x["all"] == expected, "three reversal")
        print("three", hs, y["instructions"]-x["instructions"], expected)


def dense_control():
    """One compressed full panel and an 8x8-padded int8 baseline."""
    from trit_dense import counts, pinned_counts
    for m, n in product((1, 2, 3, 7, 8, 9, 16, 509, 512, 4093, 4096), range(1, 18)):
        d = counts(m, 128, n)
        p = footprints((m,), (128,), [(True,)], n)
        h, t = ceil_div(m, 8)*8, n%8
        used_b = n+(t > 1 and t%2 == 1)
        require(d["left_B"] == h*128 and d["a_read_B"] == h*128*ceil_div(n, 8)
                and d["b_kernel_read_B"] == h*16*used_b, "dense operands")
        require(d["tail_write_B"] == (32*n if m%8 else 0)
                and d["tail_read_B"] == 4*n*(m%8), "dense output")
        traffic = sum(d[key] for key in ("a_read_B", "b_kernel_read_B",
                      "b_stage_read_B", "b_stage_write_B", "dst_write_B",
                      "tail_write_B", "tail_read_B"))
        if n == 1:
            pin = pinned_counts(m)
            require(pin["left_B"] == d["left_B"] and pin["b_read_B"] == 128
                    and pin["dst_write_B"] == 4*m, "dense pinned")
            if m == 4096:
                require(pin["a_read_B"]+pin["b_read_B"]+pin["dst_write_B"] == 540800,
                        "pinned control")
        if n == 8:
            r = m % 8
            require(p["all"]-traffic == 96*r+1024*r.bit_count()-2304*(r > 0), "equal stripes")
        if m in (7, 8, 509, 4096) and n <= 9:
            print("dense", m, n, traffic, p["all"], p["all"]-traffic)


def tail_mix():
    """A64 assembly positions for a fixed layout and two different n."""
    from trit_variable_tail_one import price
    from trit_variable_tail import price as quad
    for k in (96, 127):
        total = []
        for direct in (False, True):
            single = price(512, k, 4096, direct=direct)
            multi = quad(512, k, 4096, "direct" if direct else None)
            require(single["left"] == multi["left"] and single["table"] <= 4096,
                    "shared left")
            total.append((single["total"], multi["total"], single["total"]+multi["total"]))
        require(total[1][0] < total[0][0] and (total[1][2] < total[0][2]) == (k == 127),
                "rank depends on n")
        print("tail mix 512", k, *total)


def candidates(c, cap):
    """Full-width prices from development data only. No hidden panels."""
    from trit_general_review import pair_choices, prefixes, kinds
    fulls = pair_choices(c)
    skip = {"mix2", "mix4", "half", "split", "dense", "csr"}
    if cap == 2048:
        skip.update(("plain4", "pdual4", "lut4", "lut4dual", "byte4", "bytedual4"))
    data = [features(row) for row in c.rows]
    choices = [(ops, left, name) for name, (ops, left, table) in fulls.items()
               if table <= cap and name not in skip]
    for fmt in kinds(cap):
        # escape was added above. All other row prices match the fixed menu.
        i, b, banned = prefixes(data, fmt)
        if not banned[-1] and fmt.name != "escape":
            choices.append((fmt.fixed+i[-1]+fmt.tail(c.m), b[-1], fmt.name))
    return sorted(choices)


def pooled(detail):
    """Price only the full-width reader. The right-column count is external."""
    from trit_pilot import cases
    seen = 0
    shifts = Counter()
    sizes_to_check = ("row", "two", "field", "five", "dense", "zero")
    pair = {}
    from trit_one import price as one_cost
    for c in cases():
        seen += 1
        one = one_cost(c.m, all(0 not in row for row in c.rows))
        for cap in (2048, 4096):
            opts = candidates(c, cap)
            if cap == 4096 and c.name in ("trit-corpus-uci-connect", "trit-middle-509"):
                pair[c.name] = opts
            base = min(v for v in opts if v[1] <= 32*c.m)
            if cap == 2048:
                shifts["one"] += one["total"]
                shifts["one_left"] += one["left"]
                shifts["general"] += base[0]
                shifts["general_left"] += base[1]
                shifts["one_wins"] += one["total"] < base[0]
                if detail:
                    print("compare one", c.name, one["total"], base)
            for r in range(1, 4):
                lens = sizes(c.m, r)
                lens["zero"] = 0
                for shape in sizes_to_check:
                    alt = min(v for v in opts if v[1] <= 33*c.m-lens[shape])
                    if alt[0] < base[0]:
                        shifts[cap, shape, r, "hits"] += 1
                        shifts[cap, shape, r, "gain"] += base[0]-alt[0]
                        if detail:
                            print("gain", c.name, cap, shape, r, base, alt)
    require(seen == 26 and shifts["one"] == 5407472 and shifts["one_left"] == 1074800,
            "development panels")
    print("one general", *(shifts[k] for k in
           ("one", "one_left", "general", "general_left", "one_wins")))
    require((shifts["general"], shifts["general_left"], shifts["one_wins"]) ==
            (2796015, 609712, 4), "single-column control")
    require(shifts[2048, "five", 1, "gain"] == 11156 and shifts[2048, "five", 1, "hits"] == 1
            and shifts[2048, "two", 1, "gain"] == 0, "129-column witness")
    for cap, r in product((2048, 4096), (1, 2, 3)):
        print("gain", cap, r, *(f"{s}={shifts[cap,s,r,'hits']}/{shifts[cap,s,r,'gain']}"
                                for s in sizes_to_check))
    v, w = pair["trit-corpus-uci-connect"], pair["trit-middle-509"]
    opts = [(a[0]+b[0], a[1]+b[1], a[2], b[2]) for a, b in product(v, w)]
    old = min(x for x in opts if x[1] <= 509*64)
    changed = min(x[1] for x in opts if x[0] < old[0])-509*64
    require(old[:2] == (82481, 32509) and changed == 133, "pooled threshold")
    for r in (1, 2, 3):
        lens = sizes(509, r)
        lens["zero"] = 0
        for style, left in lens.items():
            best = min(x for x in opts if x[1] <= 509*65-left)
            require(best[0] == (81422 if left <= 376 else 82481), "threshold")
            print("pooled", 256+r, style, left, best)


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--detail", action="store_true")
    a = cli.parse_args()
    if a.check:
        cardinality()
        windows()
        split_checks()
        shape_checks()
        dense_control()
        tail_mix()
    if a.fixtures:
        pooled(a.detail)
    if not a.check and not a.fixtures:
        cli.print_help()


if __name__ == "__main__":
    main()
