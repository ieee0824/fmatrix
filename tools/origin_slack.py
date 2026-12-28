"""Verify the disjoint-sum slack and the full independent byte optimum."""
from argparse import ArgumentParser
from collections import Counter
from fractions import Fraction
from functools import lru_cache
from itertools import combinations, combinations_with_replacement, permutations, product
from math import comb
from operator import itemgetter


def subsets(mask):
    """All submasks, including zero."""
    sub = mask
    while True:
        yield sub
        if not sub:
            return
        sub = (sub - 1) & mask


@lru_cache(None)
def coefficient(active, pattern):
    """Conditional Möbius coefficient when all the indicated words are usable."""
    options = []
    for (owners, spare), count in pattern:
        if not spare:
            options.append([(owners, count, 1)])
        else:
            options.append([(owners, i, comb(count, i) * ((1 << spare)-1)**(count-i))
                            for i in range(count+1)])
    total = 0
    ys = list(reversed(list(subsets(active))))
    for choice in product(*options):
        weight = 1
        scores = [0]*(active+1)
        for owners, n, multiplicity in choice:
            weight *= multiplicity
            scores[owners] += n
        # Subset sums and subset maxima.
        for bit in (1, 2, 4):
            if active & bit:
                for y in ys:
                    if y & bit:
                        scores[y] += scores[y ^ bit]
        for y in ys:
            scores[y] -= y.bit_count()
        for bit in (1, 2, 4):
            if active & bit:
                for y in ys:
                    if y & bit:
                        scores[y] = max(scores[y], scores[y ^ bit])
        total += weight * sum((-1)**(active ^ y).bit_count()*scores[y] for y in ys)
    exponent = sum(spare*n for (_, spare), n in pattern)
    return Fraction(total, 1 << exponent)


def profit(groups, active):
    """Unconditional expected saving for a given family of optional words."""
    answer = Fraction(0)
    for mask in subsets(active):
        if not mask:
            continue
        targeted = 0
        signature = Counter()
        for group in groups:
            owners = bits = 0
            for owner in group:
                if owner & mask:
                    owners |= owner
                    bits += 1
            if bits:
                targeted += bits
                signature[owners, len(group)-bits] += 1
        answer += coefficient(mask, tuple(sorted(signature.items()))) / (1 << targeted)
    return answer


def patterns(k, full=False, limit=5):
    """Owner 0 denotes a free bit. Repeated nonzero owners are allowed for full=True."""
    bits = tuple(1 << i for i in range(k))
    if full:
        types = [group for w in (2,3)
                 for group in combinations_with_replacement((0,)+bits,w)
                 if any(group)]
    else:
        types = [tuple(sorted([b for b in bits if mask & b]+([0] if mask.bit_count()==1 else [])))
                 for mask in range(1,1 << k)]
    def expand(j, remaining, groups):
        if j == len(types):
            if max(remaining) < limit:
                yield groups
            return
        group = types[j]
        spend = tuple(group.count(b) for b in bits)
        while min(remaining) >= 0:
            yield from expand(j+1, remaining, groups)
            remaining = tuple(r-c for r,c in zip(remaining,spend))
            groups += (group,)
    return expand(0,(limit,)*k,())

def partition_bound():
    """For k=2 keep unreduced groups also to bound conflicts at k=3."""
    for k, expected in enumerate((Fraction(5,64), Fraction(11,64), Fraction(277,1024)), 1):
        best = conflict = Fraction(-1)
        count = 0
        for groups in patterns(k, full=(k==2)):
            count += 1
            p = profit(groups,(1 << k)-1)
            best = max(best, p)
            if k == 2:
                conflict = max(conflict, 2*p - profit(groups,1))
        assert best == expected
        print("extra words", k, "profiles", count, "max saving", best)
        if k == 2:
            assert conflict == Fraction(17,64)
            print("one conflicting pair among three: bound", conflict)


def distribute_slack():
    """Only upper bounds are needed at 18..20 local words for q=3."""
    upper = [0]
    for s in (10,11,12):
        intersections = (s*(s-4)+7)//8
        if s==10:
            intersections = min((s*(s-3)+5)//6, 2*(s-4))
        r2 = 37 + 6*s + comb(s,2) - intersections
        upper.append(r2+s-118)
    assert upper==[0,22,41,57]
    # Grant even a free choice of tile type to each part of the slack.
    gains = [max(a,b) for a,b in zip(upper, (0,20,44,68))]
    assert max(gains[1]*3,gains[2]+gains[1])==66 < gains[3]
    assert 12*640+3*768+700==10684
    print("q=3 saving upper bounds", upper, "global byte minimum 10684/256")


def canonical(edges):
    """Canonical simple graph on up to eight nonisolated vertices."""
    vertices = [1 << i for i in range(8)]
    degree = {i:sum(bool(e&i) for e in edges) for i in vertices}
    buckets = {}
    for i in vertices:
        if degree[i]:
            s = (degree[i], tuple(sorted(degree[e^i] for e in edges if e&i)))
            buckets.setdefault(s,[]).append(i)
    best = None
    for order in product(*(permutations(buckets[s]) for s in sorted(buckets))):
        rename = {x:1 << i for i,x in enumerate(sum(order,()))}
        candidate = tuple(sorted(rename[e&-e] | rename[e&(e-1)] for e in edges))
        if best is None or candidate < best:
            best = candidate
    return best


def graphs(limit):
    """All simple graphs up to permutations. At each step add one edge."""
    base = [()]
    yield base
    pairs = [i for i in range(256) if i.bit_count()==2]
    for _ in range(limit):
        base = sorted({canonical(g+(p,)) for g in base for p in pairs if p not in g})
        yield base


def bits(word):
    while word:
        bit = word & -word
        yield bit.bit_length()-1
        word ^= bit


ALL = (1 << 256)-1
ZERO = [sum(1 << x for x in range(256) if not x&u) for u in range(256)]
SMALL = [sum(1 << x for x in range(256) if x.bit_count()==i) for i in range(9)]
LARGE = [sum(1 << u for u in subsets(x) if u.bit_count()>=3) for x in range(256)]
START = tuple(sum(SMALL[:j+1]) for j in range(5))


def include(reach, u):
    """Bit x of reach[i] means x admits a partition into at most i words."""
    z = ZERO[u]
    a,b,c,d,e = reach
    return a, b|((a&z)<<u), c|((b&z)<<u), d|((c&z)<<u), e|((d&z)<<u)


def perfect(edges):
    return any(a|b|c|d == 255 for a,b,c,d in combinations(edges,4))


def local_bound(q, limit):
    """Search by the graph of 2-bit words and the next uncovered input."""
    best = {}
    small = SMALL[q+1]
    capacity = (5,10)[q-3]  # 3-bit words can help at most this many weight q+1 inputs.
    for r, families in enumerate(graphs(limit)):
        for pairs in families:
            matching = perfect(pairs)

            def visit(extra, reach, allow):
                miss = ALL ^ reach[q]
                left = limit-len(extra)
                if not miss:
                    key = len(extra), matching
                    total = q*256-sum(v.bit_count() for v in reach[:q])
                    best[key] = min(best.get(key, 1 << 20), total)
                if not left or (miss&small).bit_count() > capacity*left:
                    return
                if left==1 and miss:
                    common = 255
                    for x in bits(miss):
                        common &= x
                        if common.bit_count()<3:
                            return
                    candidates = allow & LARGE[common]
                elif miss:
                    x = next(x for k in range(q+1,9) for x in bits(miss&SMALL[k]))
                    candidates = allow & LARGE[x]
                elif r == len(extra) == 4 and matching:
                    # Four disjoint pairs. Any first hyperedge can be relabeled to
                    # the least representative of its full/half pair counts.
                    seen = set()
                    for u in bits(allow):
                        shape = tuple(sorted((u&e).bit_count() for e in pairs))
                        if shape not in seen:
                            seen.add(shape)
                            visit(extra+(u,), include(reach,u), allow^(1<<u))
                    return
                else:
                    candidates = allow
                for u in bits(candidates):
                    allow ^= 1 << u
                    visit(extra+(u,), include(reach,u), allow)

            reach = START
            for u in pairs:
                reach = include(reach,u)
            visit(pairs, reach, LARGE[255])
        print("q", q, "pair words", r, "graphs", len(families))
    print("minimum totals by (#extra, contains perfect matching)", sorted(best.items()))
    return best


PAIRS = (0x03, 0x0c, 0x30, 0xc0)
AUGMENT = PAIRS + (0x2a, 0x54, 0x81)
REPLACE = (0x03, 0x0c, 0x30, 0x48, 0xa0, 0x45, 0x92)


def codebook(sums, width=8):
    """Direct shortest partitions, independent of bitset reachability."""
    words = tuple(1 << i for i in range(width)) + sums
    table = [()]
    for x in range(1,1 << width):
        ids = min((table[x^u] + (j,) for j, u in enumerate(words,1) if x&u==u),
                  key=lambda v:(len(v),v))
        remaining = x
        for j in ids:
            assert remaining & words[j-1] == words[j-1]
            remaining ^= words[j-1]
        assert remaining==0 and len(set(ids))==len(ids)
        table.append(ids)
    return table


def checks():
    for sums,total in ((PAIRS,768), (AUGMENT,701), (REPLACE,700)):
        book = codebook(sums)
        lengths = list(map(len,book))
        assert sum(lengths)==total and max(lengths)==4
        for ids in book:
            packed = int.from_bytes(bytes(ids),"little") | (len(ids)<<28)
            assert packed>>28==len(ids)
            assert (packed & 0x0fffffff).to_bytes(4,"little")[:len(ids)]==bytes(ids)
        original = list(map(len,codebook(PAIRS)))
        print("byte total", total, "changes", sorted(Counter(a-b for a,b in zip(lengths,original)).items()))

    # Consecutive pairs AB, AB, C-, AC, BC. Check with a direct shortest partition.
    pairs = tuple(3 << (2*i) for i in range(5))
    new = (0x045,0x10a,0x290)
    direct = codebook(pairs+new,10)
    assert sum(map(len,direct))==3840-277 and max(map(len,direct))==5
    # A three-bit origin and 0..51 additional IDs.
    for origin in range(8):
        for n in range(52):
            ids = list(range(1,n+1))
            length = n
            if origin & 4:
                if n<2:
                    length += 52
                else:
                    ids[0],ids[1] = ids[1],ids[0]
            h = (origin&3)<<6 | length
            t = h & 63
            high = t>=52 or (t>=2 and ids[0]>ids[1])
            assert (h>>6) + 4*high==origin and t%52==n
    print("10-bit saving 277/1024 and all 416 header choices checked")


def verify_scatter(tiles, origin, selected, expected):
    """Construct local IDs and replay every byte value, including unobserved ones."""
    from tile_codes import dictionary
    at, mask = origin
    slots = 1 << mask.bit_count()
    peak = 1
    saving = [0,0]
    for j,(sizes,hist) in enumerate(tiles):
        groups, entries = dictionary(sizes)
        chosen = [x for _,_,where,x in selected if where == j]
        anchor = mask if j==at else 0
        assert not (chosen and anchor)
        entries = [u for u in entries if not u & anchor] + chosen
        assert len(entries)==len(set(entries))
        index = {u:i for i,u in enumerate(entries,1)}
        slots += len(entries)
        local_peak = 0
        for x in range(256):
            to_add = x & ~anchor
            ids = [index[x]] if x in chosen else [index[to_add&g] for g in groups if to_add&g]
            packed = int.from_bytes(bytes(ids),"little")
            assert packed < 1 << 28
            for i in ids:
                u = entries[i-1]
                assert to_add & u == u
                to_add ^= u
            assert not to_add
            local_peak = max(local_peak,len(ids))
            gain = sum(bool(x&g) for g in groups)-len(ids)
            assert gain>=0
            for i,h in enumerate(hist):
                saving[i] += gain*h[x]
        peak += local_peak
    assert slots==253+len(selected)<=256 and peak<=52 and tuple(saving)==expected


def fixtures():
    """Replay the published choose split and base, with 128-row sampling."""
    from csv import DictReader
    from turns_rival_basis import read_fixture, ROOT
    from tile_codes import SHAPES
    root = ROOT/"results/row-order/tiles"
    with (root/"plans.csv").open() as f:
        plans = {r["case"]:r for r in DictReader(f) if r["method"]=="choose"}
    with (root/"cases.csv").open() as f:
        cases = list(DictReader(f))
    base,add,change = [list(map(len,codebook(s))) for s in (PAIRS,AUGMENT,REPLACE)]
    delta = [[a-b for a,b in zip(base,col)] for col in (add,change)]
    totals = {}
    for row in cases:
        m = int(row["m"])
        plan = plans[row["case"]]
        header = bytes.fromhex(plan["base"])
        flip = int.from_bytes(header[:16],"little")
        shape = int.from_bytes(header[16:],"little")
        words,_,_ = read_fixture(dict(row,case=row["source"]))
        data = [x^flip for x in words]
        subset = [data[(2*i+1)*m//256] for i in range(128)]
        origins = {2:[],3:[]}
        saving = [[(0,0)],[(0,0)]]
        offers = []
        hits = []
        tiles = []
        count = 0
        for j in range(16):
            sizes = SHAPES[(shape>>(2*j)) & 3]
            hist = [Counter((x>>(8*j))&255 for x in xs) for xs in (subset,data)]
            tiles.append((sizes,hist))
            shift = 0
            groups = []
            for w in sizes:
                group = ((1 << w)-1) << shift
                groups.append(group)
                sample,full = (sum(n for x,n in h.items() if x & group) for h in hist)
                origins[w].append((sample,full,j,group))
                count += full
                shift += w
            # Exact word hits within one byte. Keep the old output for every other input.
            gain = [sum(bool(x&g) for g in groups)-1 for x in range(256)]
            options = [x for x in sorted(hist[0]) if gain[x]>0]
            masks = sorted(options,key=lambda x:-hist[0][x]*gain[x])[:3]
            hits.extend((hist[0][x]*gain[x],hist[1][x]*gain[x],j,x) for x in masks)
            offers.append(tuple(sum(h[x]*gain[x] for x in masks) for h in hist))
            if sizes==(2,2,2,2):
                for d,candidates in zip(delta,saving):
                    candidates.append(tuple(sum(n*d[x] for x,n in h.items()) for h in hist))
        assert count==int(plan["terms"])
        pick = lambda options: max(options,key=itemgetter(0))[1]
        a,b = map(pick,saving)
        both = pick(saving[0]+saving[1][1:])
        adaptive = []
        joint = []
        scattered = []
        hits.sort(key=lambda z:-z[0])
        for width in (2,3):
            where = max(origins[width],key=itemgetter(0))[2]
            adaptive.append(pick([value for j,value in enumerate(offers) if j!=where]))
            joint.append(pick([(s+u,f+v) for s,f,i,_ in origins[width]
                               for j,(u,v) in enumerate(offers) if j!=i]))
            choices = []
            for s,f,i,group in origins[width]:
                selected = [z for z in hits if z[2]!=i][:3]
                choices.append((s+sum(z[0] for z in selected), f+sum(z[1] for z in selected),
                                (i,group),selected))
            sample,full,origin,selected = max(choices,key=itemgetter(0))
            verify_scatter(tiles,origin,selected,(sample,full))
            scattered.append(full)
        band = row["band"] if row["band"] in ("public","columns") else (
            "pieces" if row["band"].startswith("piece") else "other")
        t = totals.setdefault(band,Counter())
        t.update(cases=1,rows=m,old=count+m,pair=pick(origins[2]),triple=pick(origins[3]),
                 keep=a,replace=b,either=both,lost=int(b<0),either_lost=int(both<0),
                 exact_pair=adaptive[0],exact_triple=adaptive[1],
                 joint_pair=joint[0],joint_triple=joint[1],
                 scattered_pair=scattered[0],scattered_triple=scattered[1])
    assert sum(t["cases"] for t in totals.values())==42
    for k,t in totals.items():
        print(k,dict(t))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures",action="store_true")
    args = parser.parse_args()
    checks()
    partition_bound()
    assert local_bound(4,7)=={(4,True):768, (5,True):748, (6,True):724, (7,True):701,
                             (5,False):752, (6,False):727, (7,False):700}
    assert local_bound(3,9)=={(9,False):640}
    distribute_slack()
    if args.fixtures:
        fixtures()
