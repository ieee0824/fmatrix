"""Pair observed (low,high) recipes without ever adding an absent slot.

Default: all 3 x 3 supports and deterministic examples.
Optional: python3 -B observed.py build/row-groups-inputs/transfer-*-4099.pmm1
The optional files are read only. They test PackObservedSubsets (active
columns sorted, pivot last), without attempting to reproduce detection.
"""
from dataclasses import dataclass
from collections import Counter
from pathlib import Path
from sys import argv
from random import Random
from rectangles import table_masks


def bits(mask):
    while mask:
        x = mask & -mask
        yield x.bit_length()-1
        mask -= x


def forest(a, b, edges):
    adj = [[] for _ in range(a+b)]
    for i, j in sorted(edges):
        adj[i].append(a+j)
        adj[a+j].append(i)
    order, parent, tree = [], {}, [0]*a
    for r in range(a+b):
        if r in parent or not adj[r]:
            continue
        queue = [r]
        parent[r] = -1
        for u in queue:
            for v in adj[u]:
                if v not in parent:
                    parent[v] = u
                    queue.append(v)
                    tree[min(u,v)] |= 1 << (max(u,v)-a)
        order.extend(queue)
    return order, parent, tree


def odd_components(a, b, edges):
    roots = list(range(a+b))
    def find(t):
        while roots[t] != t:
            roots[t] = roots[roots[t]]
            t = roots[t]
        return t
    for i, j in edges:
        roots[find(i)] = find(a+j)
    odd = set()
    for i, _ in edges:
        odd ^= {find(i)}
    return len(odd)


@dataclass
class Costs:
    pairs: int
    singles: int
    index: int
    words: int
    blocks: int

    def __str__(self):
        return f"s={self.singles},bytes={self.index},reads={self.words},blocks={self.blocks}"


def encode(a, b, edges, k, preserve):
    assert max(a,b) <= 128
    near = [0]*a
    for i, j in edges:
        near[i] |= 1 << j
    if preserve:
        order, parent, tree = forest(a, b, edges)
        near = [x ^ t for x,t in zip(near,tree)]
    recipe = bytearray()
    pairs, singles, loads, blocks = 0, 0, 0, 0
    if k:
        # Initial intersection lengths are upper bounds for the live
        # lengths. Sorting is optional. All ties are deterministic.
        cand = []
        for i, m in enumerate(near):
            for j in range(i+1,a):
                bound = (m & near[j]).bit_count()
                if bound >= k:
                    cand.append((-bound, j-i, i, j))
        for _, _, i, j in sorted(cand):
            common = near[i] & near[j]
            count = common.bit_count()
            if count >= k:
                recipe.extend((i,j,count))
                recipe.extend(bits(common))
                near[i] ^= common
                near[j] ^= common
                pairs += count
                loads += 2+count
                blocks += 1
    head = len(recipe)
    if preserve:
        rows = [[] for _ in range(a+b)]
        for i, m in enumerate(near):
            for j in bits(m):
                rows[a+j].append(i)
        for u in reversed(order):
            v = parent[u]
            if v < 0:
                continue
            center, other = (u,v) if len(rows[u]) % 2 else (v,u)
            rows[center].append(other-a if other >= a else other)
        for row in rows:
            recipe.append(len(row))
            recipe.extend(row)
            blocks += bool(row)
            loads += len(row) + bool(row)
            pairs += len(row)//2
            singles += len(row)%2
        assert singles == odd_components(a,b,edges)
    else:
        assert k >= 1
        rem = [0]*b
        for i, m in enumerate(near):
            for j in bits(m):
                recipe.extend((i,j))
                singles += 1
                rem[j] += 1
        loads += 2*singles
        assert sum(d*(d-1) for d in rem) <= (k-1)*a*(a-1)
        if k == 1:
            assert max(rem,default=0) <= 1
        assert len(recipe) <= 2*len(edges)
    # Decoder only sees the byte string plus fixed fields a, b, head
    # and preserve. Test exact output multiset and inverse remapping.
    out = []
    pos = 0
    while pos < head:
        i,j,n = recipe[pos:pos+3]
        pos += 3
        for h in recipe[pos:pos+n]:
            out.extend(((i,h),(j,h)))
        pos += n
    assert pos == head
    if preserve:
        for u in range(a+b):
            n = recipe[pos]
            pos += 1
            for v in recipe[pos:pos+n]:
                out.append((u,v) if u < a else (v,u-a))
            pos += n
    else:
        while pos < len(recipe):
            out.append(tuple(recipe[pos:pos+2]))
            pos += 2
    assert pos == len(recipe)
    assert len(out) == len(edges) == 2*pairs+singles
    index = {e:t for t,e in enumerate(out)}
    assert index.keys() == edges
    for e in edges:
        assert out[index[e]] == e
    return Costs(pairs, singles, len(recipe), loads, blocks)


def profile(name, cases):
    costs = []
    for a,b,edges in cases:
        direct = encode(a,b,edges,1,False)
        rev = {(h,l) for l,h in edges}
        trans = encode(b,a,rev,1,False)
        csr = encode(a,b,edges,0,True)
        mix = encode(a,b,edges,4,True)
        mix2 = encode(b,a,rev,4,True)
        assert csr.index == len(edges)+a+b and csr.singles == mix.singles == mix2.singles
        assert direct.singles == sum(v % 2 for v in Counter(h for _,h in edges).values())
        old = len(edges)
        costs.append((old,min((direct,trans),key=lambda c:c.index),csr,min((mix,mix2),key=lambda c:c.index)))
    def total(field):
        items = [c[field] for c in costs]
        return Costs(*(sum(getattr(v,key) for v in items) for key in Costs.__annotations__))
    print(name, "slots", sum(c[0] for c in costs), "direct", total(1), "forest", total(2), "mix4", total(3))


def split(s, masks):
    t = s//2
    return 1<<t, 1<<(s-t), {(x & ((1<<t)-1), x>>t) for x in masks}


def fixture(path):
    # Same row format as tools/row_residue.py positions().
    raw = path.read_bytes()
    m = int(path.stem.rsplit("-",1)[1])
    rows = []
    live = set()
    for i in range(64, 64+128*m, 128):
        indices = tuple(j for j, value in enumerate(raw[i:i+128]) if value)
        assert len(indices) == 16
        rows.append(indices)
        live.update(indices)
    ix = {v:1<<i for i,v in enumerate(sorted(live))}
    n = len(live)-1
    assert 6 <= n <= 42
    masks = [sum(ix[x] for x in row) for row in rows]
    at = 0
    parts = []
    for j in range(3):
        size = (n+j)//3
        values = {(mask >> at) & ((1<<size)-1) for mask in masks}
        parts.append(split(size, values))
        at += size
    assert at == n
    profile(path.stem,parts)


if __name__ == "__main__":
    for mask in range(1 << 9):
        support = {divmod(k,3) for k in bits(mask)}
        for k, preserve in ((1,False),(2,False),(0,True),(1,True),(2,True)):
            encode(3,3,support,k,preserve)
    print("all 512 supports of 3x3 verified")
    small = Random(1601)
    for name,edges in (("all-but-matching",{(i,j) for i in range(64) for j in range(64) if i!=j}),
                       ("random-50pct", {(i,j) for i in range(64) for j in range(64) if small.getrandbits(1)}),
                       ("matching", {(i,i) for i in range(64)}),
                       ("two-stars", {(0,1),(0,2),(1,3),(2,3)})):
        profile(name,[(64,64,edges)])
    for n in (32,36,40):
        sizes = {32:(11,11,11),36:(11,13,13),40:(13,13,13)}[n]
        cases = [split(s,{m for m in sorted(table_masks(n,j)) if small.randrange(4)}) for j,s in enumerate(sizes)]
        profile("trim75-"+str(n),cases)
    for filename in argv[1:]:
        fixture(Path(filename))
