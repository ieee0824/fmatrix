"""Count and verify a signed subtree dictionary, pruning and pair replacements.

Only the Python standard library is required. Read-only, no timing.
Run --check for exhaustive small cases, --fixtures for the existing PMM1 files.
"""
from argparse import ArgumentParser
from collections import Counter, namedtuple
import csv
from hashlib import sha256
from heapq import heappop, heappush
from itertools import combinations, product
from pathlib import Path
from struct import iter_unpack


ROOT = Path(__file__).resolve().parents[1]
COST = 10  # Two descriptor bytes and four two-byte lanes per new sum.
Result = namedtuple("Result", "terms negative nodes diff left work compact distinct")
SET = [tuple(i for i in range(8) if x >> i & 1) for x in range(256)]


def check(ok, detail):
    if not ok:
        raise ValueError(detail)


def columns(rows, k):
    """Each mask covers all m rows. A pair means forced one and forced zero."""
    n = len(rows)
    mask = (1 << n) - 1
    planes = [bytearray((n+7)//8) for _ in range(k)]
    for i, x in enumerate(rows):
        check(0 <= x < 1 << k, "input width")
        while x:
            bit = x & -x
            planes[bit.bit_length()-1][i//8] |= 1 << (i%8)
            x -= bit
    ones = [int.from_bytes(a, "little") for a in planes]
    return [(x, mask ^ x) for x in ones]


def combine(a, b):
    x, y = a
    u, v = b
    return (x & ~v) | (u & ~y), (y & ~u) | (v & ~x)


def gain(a, b):
    return (a[0] & b[0]).bit_count()


def chain(nodes):
    t = nodes[0]
    for x in nodes[1:]:
        t = (t, x)
    return t


def spanning(col):
    """Prim on Hamming columns and the zero leaf. Refine to a binary tree."""
    k = len(col)
    pivot = [p for p,z in col] + [0]
    children = [[] for _ in pivot]
    keys = {i: (p.bit_count(), k) for i,p in enumerate(pivot[:-1])}
    length = 0
    while keys:
        d, parent, v = min((d,j,i) for i,(d,j) in keys.items())
        del keys[v]
        length += d
        children[parent].append(v)
        for i in keys:
            keys[i] = min(keys[i], ((pivot[i]^pivot[v]).bit_count(),v))

    def visit(x):
        return chain(([x] if x != k else []) + [visit(i) for i in children[x]])
    return visit(k), length


def greedy(col, threshold=0):
    """Active roots only. Equal savings prefer the pair of oldest IDs."""
    states = list(col)
    roots = {i:i for i in range(len(col))}
    queue = []

    def offer(i, j):
        q = gain(states[i], states[j])
        if q > threshold:
            heappush(queue, (-q, i, j))

    for j in range(len(col)):
        for i in range(j):
            offer(i, j)
    while queue:
        _, i, j = heappop(queue)
        if i not in roots or j not in roots:
            continue
        t = roots.pop(i), roots.pop(j)
        n = len(states)
        states.append(combine(states[i], states[j]))
        for h in roots:
            offer(h, n)
        roots[n] = t
    return list(roots.values())


def evaluate(forest, col):
    """Score and forced states of every subtree, computed bottom up."""
    states = dict(enumerate(col))
    score = sum(x.bit_count() for x, _ in col)

    def visit(t):
        nonlocal score
        if isinstance(t, int):
            return states[t]
        a, b = map(visit, t)
        score -= gain(a, b)
        states[t] = combine(a, b)
        return states[t]

    for node in forest:
        visit(node)
    return score, states


def quartet(a, b, c, d):
    return ((a[0]&b[0]&c[1]&d[1]) | (a[1]&b[1]&c[0]&d[0])).bit_count()


def replace(t, path, subtree):
    if not path:
        return subtree
    if path[0] == 0:
        return replace(t[0], path[1:], subtree), t[1]
    return t[0], replace(t[1], path[1:], subtree)


def exchange(root, col, verify_all=False):
    """Steepest improving NNI. The fixed zero leaf sits above the root."""
    dead = 0, col[0][0] | col[0][1]
    score, states = evaluate([root], col)
    for step in range(len(col)+1):
        best, pos, update = 0, None, None

        def visit(t, outside, path):
            nonlocal best, pos, update
            if isinstance(t, int):
                return
            for side in (0, 1):
                a, b = t[side], t[1-side]
                if isinstance(a, int):
                    continue
                x, y = a
                f = states[b]
                old = quartet(states[x], states[y], f, outside)
                for l, r in ((x, y), (y, x)):
                    delta = quartet(states[l], f, states[r], outside)-old
                    candidate = (l, b), r
                    if verify_all:
                        alt = replace(root, path, candidate)
                        check(evaluate([alt], col)[0] == score-delta, "NNI formula")
                    if delta > best:
                        best, pos, update = delta, path, candidate
                visit(a, combine(outside, f), path+(side,))

        visit(root, dead, ())
        if best == 0 or step == len(col):
            return root, score, step, best
        root = replace(root, pos, update)
        old = score
        score, states = evaluate([root], col)
        check(score == old-best, "NNI change")


def prune(t, states, price):
    """Return profit of the full tree, maximum profit, and its forest."""
    if isinstance(t, int):
        return 0, 0, [t]
    a, b = t
    s, x, left = prune(a, states, price)
    u, y, right = prune(b, states, price)
    full = s + u + gain(states[a], states[b]) - price
    if full > x + y:
        return full, full, [t]
    return full, x + y, left + right


def encode(forest, states, k):
    """Return (positive uses, negative uses) per ID, and child ID pairs."""
    uses = [None]*k
    code = []

    def visit(t, parent):
        p, z = states[t]
        value = p | (parent & ~z)
        slots = value & ~parent, parent & ~value
        if isinstance(t, int):
            check(uses[t] is None, "reused tree leaf")
            uses[t] = slots
            return t
        a, b = (visit(u, value) for u in t)
        code.append((min(a,b), max(a,b)))
        uses.append(slots)
        return len(uses)-1

    for node in forest:
        visit(node, 0)
    check(None not in uses, "missing leaf")
    return uses, code


def fill(uses, code, k, differences=True, price=COST):
    """Greedily coalesce signed pairs. A stale heap key is an upper bound."""
    uses, code = list(uses), list(code)
    queue = []

    def sharing(i, j, sub):
        a, b = uses[i]
        u, v = uses[j]
        if sub:
            u, v = v, u
        return a & u, b & v

    def offer(i, j):
        for sub in range(1+int(differences)):
            p, n = sharing(i, j, sub)
            q = (p | n).bit_count()
            if q > price:
                heappush(queue, (-q, i, j, sub))

    if len(code) < k-1:
        for j in range(len(uses)):
            for i in range(j):
                offer(i, j)
    while queue and len(code) < k-1:
        old, i, j, sub = heappop(queue)
        p, n = sharing(i, j, sub)
        q = (p | n).bit_count()
        if q != -old:
            check(q < -old, "heap upper bound")
            if q > price:
                heappush(queue, (-q, i, j, sub))
            continue
        mask = ~(p | n)
        for u in (i, j):
            a, b = uses[u]
            uses[u] = a & mask, b & mask
        h = len(uses)
        uses.append((p,n))
        code.append((j,i) if sub else (i,j))
        for i in range(h):
            offer(i, h)
    return uses, code


def header(p, q):
    """A simple optional 1/2-byte comparison. No lookup table or reordering."""
    if p < 16 and q < 8:
        return bytes([p | q << 4])
    if p == 128:
        return bytes([128,255])
    return bytes([128 | p, q])


def unpack(data):
    if data[0] < 128:
        return data[0] & 15, data[0] >> 4
    if data[1] == 255:
        return 128,0
    return data[0] & 127, data[1]


def serialize(m, k, uses, code, signed, flip, implicit):
    packets = bytearray()
    if flip is not None:
        packets.extend(flip.to_bytes((k+7)//8, "little"))
    if not implicit:
        packets.append(len(code))
        for i, j in code:
            packets.extend((i, j))
    pos = [bytearray() for _ in range(m)]
    neg = [bytearray() for _ in range(m)]
    for j, (plus, minus) in enumerate(uses):
        check(not (plus & minus) and (signed or not minus), "signs")
        for bits, lists in ((plus, pos), (minus, neg)):
            if not bits:
                continue
            for h, x in enumerate(bits.to_bytes((m+7)//8, "little")):
                for bit in SET[x]:
                    lists[8*h+bit].append(j)
    for a, b in zip(pos, neg):
        packets.append(len(a))
        if signed:
            packets.append(len(b))
        packets.extend(a)
        packets.extend(b)
    return packets


def symbols(x):
    result = 0
    while x:
        term = x & -x
        result |= 1 << (9*(term.bit_length()-1))
        x -= term
    return result


def decode(raw, rows, rhs, answers, signed, centered, implicit):
    """Rebuild the table from bytes. Check formal columns and all four lanes.

    The symbolic radix is 512. A separate bound checks the absolute sum of
    coefficients seen in each lane of the symbolic vector is at most 128.
    This rules out aliasing through a carry in the radix representation.
    """
    k = len(rhs)
    at = (k+7)//8 if centered else 0
    flip = int.from_bytes(raw[:at], "little")
    check(flip < 1 << k, "flip mask")
    base = [0]*4
    table, vectors, limits, formal = [], [], [], []
    for i, row in enumerate(rhs):
        if flip >> i & 1:
            base = [u+v for u, v in zip(base, row)]
            row = [-v for v in row]
        table.append(tuple(v & 65535 for v in row))
        vectors.append([int(i==j) for j in range(k)])
        limits.append(1)
        formal.append(1 << (9*i))
    if implicit:
        pairs = [(0,1)] + [(j,k+j-2) for j in range(2,k)] if k > 1 else []
    else:
        g = raw[at]
        at += 1
        pairs = list(iter_unpack("BB", raw[at:at+2*g]))
        at += 2*g
        check(g < k, "budget")
    for a, b in pairs:
        i, j = sorted((a,b))
        check(i < j < len(table), "topological order")
        sign = 1 if a < b else -1
        table.append(tuple((x+sign*y) & 65535 for x,y in zip(table[i],table[j])))
        vec = [x+sign*y for x,y in zip(vectors[i],vectors[j])]
        vectors.append(vec)
        limits.append(max(map(abs,vec)))
        formal.append(formal[i]+sign*formal[j])
    total = negative = short = 0
    lengths = []
    for n, (word, answer) in enumerate(zip(rows, answers, strict=True)):
        p, q = raw[at], raw[at+1] if signed else 0
        at += 1 + int(signed)
        lengths.append((p,q))
        if signed:
            packed = header(p, q)
            check(p+q <= k and unpack(packed) == (p,q), "compact header")
            short += int(len(packed)==1)
        total += p + q
        negative += q
        a, b, c, d = base
        value = bound = 0
        for size, direction in ((p,1), (q,-1)):
            for j in raw[at:at+size]:
                u, v, w, x = table[j]
                a += direction*u
                b += direction*v
                c += direction*w
                d += direction*x
                value += direction*formal[j]
                bound += limits[j]
            at += size
        check(bound <= k and value == symbols(word ^ flip), ("formal",n))
        check(tuple((v+32768)%65536-32768 for v in (a,b,c,d)) == answer, ("product",n))
    check(at == len(raw), "packet length")
    distinct = sorted(set(lengths))
    if signed and len(distinct) <= 256:
        index = {v:i for i,v in enumerate(distinct)}
        headers = bytes([len(distinct)-1]) + bytes(q for pair in distinct for q in pair)
        headers += bytes(index[v] for v in lengths)
        end = 1+2*(headers[0]+1)
        book = list(iter_unpack("BB", headers[1:end]))
        check([book[j] for j in headers[end:]] == lengths, "length dictionary")
    work = 8*(len(table)+int(centered))
    return Result(total, negative, len(pairs), sum(i>j for i,j in pairs),
                  len(raw), work, len(raw)-short, len(distinct))


def measure(rows, rhs, answers):
    m, k = len(rows), len(rhs)
    col = columns(rows,k)
    summary = {}

    def run(label, plan, signed=True, flip=None, implicit=False):
        uses, code = plan
        data = serialize(m,k,uses,code,signed,flip,implicit)
        row = decode(data,rows,rhs,answers,signed,flip is not None,implicit)
        check(row.terms == sum((p|q).bit_count() for p,q in uses), "term count")
        summary[label] = row

    initial = chain(list(range(k)))
    f, states = evaluate([initial],col)
    run("F", encode([initial],states,k), implicit=True)
    check(summary["F"].terms == f == sum(reference(x) for x in rows), "path reference")
    roots = greedy(col)
    score, states = evaluate(roots,col)
    run("G", encode(roots,states,k))
    check(summary["G"].terms == score, "greedy")
    t, best, moves, residual = exchange(chain(roots),col)
    optimum, states = evaluate([t],col)
    run("T", encode([t],states,k))
    check(best == optimum == summary["T"].terms <= score, "tree")
    flip = sum(1 << j for j,(x,y) in enumerate(col) if x.bit_count() > y.bit_count())
    for name, mask in (("D",None), ("C",flip)):
        slots = [(y if (mask or 0) >> j & 1 else x, 0) for j,(x,y) in enumerate(col)]
        run(name, fill(slots,[],k,False), signed=False, flip=mask)
    price = m//40
    _, _, slices = prune(t,states,price)
    partial = encode(slices,states,k)
    run("P", partial)
    run("X", fill(*partial,k))
    run("A", fill(*partial,k,differences=False))
    _, _, fixed = prune(t,states,COST)
    run("L", fill(*encode(fixed,states,k),k))
    u, length = spanning(col)
    tree, count, turns, last = exchange(u,col)
    s, states = evaluate([tree],col)
    run("M", encode([tree],states,k))
    check(summary["M"].terms == s == count <= length, "spanning seed")
    _, _, pieces = prune(tree,states,price)
    run("Y", fill(*encode(pieces,states,k),k))
    return summary, (moves, turns), (residual, last), length


def reference(x):
    # Independent count of a maximum matching on changed adjacent bits,
    # including the final edge into a zero attached at the right end.
    d = x ^ (x >> 1)
    n = 0
    while d:
        bit = d & -d
        d &= ~(3*bit)
        n += 1
    return n


def read_fixture(r):
    data = (ROOT/"build/row-groups-inputs"/(r["case"]+".pmm1")).read_bytes()
    m, k = int(r["m"]), int(r["k"])
    start = 64 + m*k
    end = start + 4*k
    check(k == 128 and len(data) == ((end+16*m+31)&~31), "fixture layout")
    data = data[:end+16*m]
    check(sha256(data[64:end]).hexdigest() == r["inputs"], "input digest")
    check(sha256(data[end:]).hexdigest() == r["answer"], "answer digest")
    lookup = {bytes((x>>j)&1 for j in range(8)):x for x in range(256)}
    rows = [int.from_bytes(bytes(lookup[data[j:j+8]] for j in range(i,i+k,8)), "little")
            for i in range(64,start,k)]
    rhs = list(iter_unpack("4b", data[start:end]))
    answers = list(iter_unpack("<4i", data[end:]))
    return rows, rhs, answers


def trees(leaves):
    if len(leaves) == 1:
        yield leaves[0]
        return
    for n in range(len(leaves)-1):
        for tail in combinations(leaves[1:], n):
            left = (leaves[0],)+tail
            right = tuple(x for x in leaves if x not in left)
            for a in trees(left):
                for b in trees(right):
                    yield a,b


def cuts(t):
    yield [t]
    if not isinstance(t,int):
        for a in cuts(t[0]):
            for b in cuts(t[1]):
                yield a+b


def exhaustive(t, word):
    """Enumerate internal labels, paying the edge to the zero terminal."""
    def choices(node):
        if isinstance(node,int):
            yield (word >> node) & 1, 0
        else:
            for (x,a),(y,b),r in product(choices(node[0]),choices(node[1]),(0,1)):
                yield r, a+b+(x!=r)+(y!=r)
    return min(s+r for r,s in choices(t))


def small():
    for n in range(129):
        for p in range(n+1):
            check(unpack(header(p,n-p)) == (p,n-p), "packed header")
    pairs = 0
    for k, expected in enumerate((1,1,3,15,105), 1):
        variants = list(trees(tuple(range(k))))
        check(len(variants) == expected, "tree count")
        words = list(range(1 << k))
        col = columns(words,k)
        tilted = columns(words[::3]+words[1::7]*3,k)
        histogram = Counter(map(reference, words))
        best = None
        for t in variants:
            brute = [exhaustive(t,x) for x in words]
            check(Counter(brute) == histogram, "tree dependence under uniform data")
            s, states = evaluate([t],col)
            uses, _ = encode([t],states,k)
            scores = [sum(((p|n)>>i)&1 for p,n in uses) for i in words]
            check(scores == brute and sum(brute) == s, "internal states")
            pairs += len(words)
            s, states = evaluate([t],tilted)
            best = s if best is None else min(best,s)
            exchange(t,tilted,verify_all=True)
            base = sum(x.bit_count() for x,_ in tilted)
            for price in range(6):
                def value(forest):
                    return base-evaluate(forest,tilted)[0]-price*(k-len(forest))
                _, net, plan = prune(t,states,price)
                check(value(plan) == net == max(map(value,cuts(t))), "pruning optimum")
        t, length = spanning(tilted)
        check(evaluate([t],tilted)[0] <= length and length*(k+1) <= 2*k*best, "MST")
    check(pairs == 3630, pairs)

    # This comb beats the greedy tree. A different case needs a neutral NNI.
    col = columns([3,7,13],4)
    check(evaluate(greedy(col),col)[0] == 5 and evaluate([chain(range(4))],col)[0] == 4,
          "greedy regression")
    col = columns([3,5,10],4)
    check(exchange(chain(greedy(col)),col)[1:] == (5,0,0)
          and evaluate([((0,2),(1,3))],col)[0] == 4, "strict NNI trap")
    col = columns([23]*9+[29]*9+[15]*10+[3]*11+[12]*11,5)
    cut = greedy(col,COST)
    whole = greedy(col)
    a, _ = evaluate(cut,col)
    b, states = evaluate(whole,col)
    check((a,len(cut),b,len(whole)) == (96,3,68,1), "later gain")
    check(prune(whole[0],states,COST)[2] == whole, "prune after building")

    # Both signs of a difference share a single descending descriptor.
    slots, code = fill([(0b11,0b1100),(0b1100,0b11)],[],2,True,0)
    check(code == [(1,0)] and slots == [(0,0),(0,0),(3,12)], "opposite pair")
    for k in (1,2,3,5,16,31,64,127,128):
        ones = (1 << k)-1
        words = [0,ones,1,ones-1,ones//3,2*(ones//3)]*12 + [ones]*8
        rhs = [(-128,127,(i % 256)-128,127-(i % 256)) for i in range(k)]
        answers = [tuple(sum(row[j] for i,row in enumerate(rhs) if x >> i & 1)
                         for j in range(4)) for x in words]
        measure(words,rhs,answers)
    print("checked", pairs, "tree/row pairs, NNI, cuts, MST, three traps and 1..128 width boundaries")


def fixtures(verbose=False):
    cases = ROOT/"results/row-order/alternating/cases.csv"
    with cases.open() as f:
        data = list(csv.DictReader(f))
    check(Counter(r["band"] for r in data) == dict(public=14,columns=7,piece8=3,
          piece4=3,piece2=3,piece1=3), "roster")
    print("case F G T D C P X A L M Y   X_nodes X_diffs X_bytes  T_moves M_moves MST"
          "  Y_lengths Y_bytes Y_short Y_book")
    digest = sha256()
    totals = Counter()
    for r in data:
        rows,rhs,answers = read_fixture(r)
        summary, steps, residual, length = measure(rows,rhs,answers)
        check(not any(residual), "unresolved NNI move after cap")
        if verbose:
            for label, stats in summary.items():
                print(r["case"],label,stats)
        out = tuple(summary.values())
        x, y = summary["X"], summary["Y"]
        check(y.distinct <= 256, "Y lengths do not fit")
        total = y.left+y.work
        book = total-len(rows)+2*y.distinct+1
        band = "pieces" if r["band"].startswith("piece") else r["band"]
        for label, value in summary.items():
            key = band,label
            totals[key,"terms"] += value.terms
            totals[key,"normal"] += value.left + value.work
            totals[key,"short"] += value.compact + value.work
        totals[(band,"Y"),"book"] += book
        print(r["case"], *(p.terms for p in out), " ", x.nodes, x.diff, x.left+x.work,
              " ", *steps, length, " ", y.distinct, total, y.compact+y.work, book, flush=True)
        digest.update(repr((r["case"], out, steps, length)).encode("ascii"))
    print("group method terms bytes short_bytes Y_book_bytes")
    for key in sorted({k for k,_ in totals}):
        print(*key, *(totals[key,field] for field in ("terms","normal","short")),
              totals.get((key,"book"), "-"))
    return digest.hexdigest()


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="run small exhaustive checks")
    parser.add_argument("--fixtures", action="store_true", help="check 33 existing PMM1 fixtures")
    parser.add_argument("--verbose", action="store_true", help="also print individual byte counts")
    args = parser.parse_args()
    if args.verbose and not args.fixtures:
        parser.error("--verbose needs --fixtures")
    if args.check or not args.fixtures:
        small()
    if args.fixtures:
        receipt = fixtures(args.verbose)
        check(receipt == "ee1a1602d97d539af55ce9f8a9f752c63e8a80845370963ade7b4c3e487796a1",
              "fixture regression")
        print("checked 33 inputs, 11 plans each", receipt)
