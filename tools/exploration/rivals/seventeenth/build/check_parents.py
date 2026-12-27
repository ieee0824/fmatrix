"""Construct and replay the parent reassignment, bounded scratch, and last-column corrections."""
from collections import Counter
from itertools import permutations
from math import comb
from random import Random


def prefixes(rows, order):
    states = tree = {0}
    extras = 0
    mask = 0
    for j in order:
        high = {x & mask for x in rows if x >> j & 1}
        low = {x & mask for x in rows if not x >> j & 1}
        assert high | low == states
        mask |= 1 << j
        extras += len(high - low)
        states = {x & mask for x in rows}
        tree = tree | states
    assert len(tree) == len(rows)+extras and rows == states
    return tree


def choose_parents(rows, tree):
    needed = set(rows)
    layers = {}
    for x in tree:
        layers.setdefault(x.bit_count(), []).append(x)
    edges = {}
    for level in range(max(layers), 0, -1):
        pending = needed.intersection(layers[level])
        choices = {v: {x for x in layers[level-1] if x & v == x} for v in pending}
        assert all(choices.values())
        for v in list(pending):
            existing = choices[v] & needed
            if existing:
                edges[v] = min(existing)
                pending.remove(v)
        while pending:
            popularity = Counter(x for v in pending for x in choices[v])
            u = max(popularity, key=lambda x: (popularity[x], -x))
            needed.add(u)
            for v in list(pending):
                if u in choices[v]:
                    edges[v] = u
                    pending.remove(v)
    assert needed <= tree and set(edges) == needed - {0}
    return edges


def replay(rows, edges, values, flag=None, tail=0):
    # Physical slots, including placeholder 0. Fill only at the end or
    # overwrite the last need for a temporary. No unused interior slots.
    flag = flag or {}
    root = flag.get(0, 0)
    slots = [(root*tail, root*values.get(tail, 0))]
    ids = {0: 0}
    order = sorted(edges, key=lambda v: (v.bit_count(), v ^ edges[v], v))
    remaining = Counter(edges.values())
    for v in order:
        u, step = edges[v], v ^ edges[v]
        assert step.bit_count() == 1 and u < v
        src = ids[u]
        mask, value = slots[src]
        assert mask == u | (tail*flag.get(u, 0))
        delta = flag.get(v, 0)-flag.get(u, 0)
        new = (v | (tail*flag.get(v, 0)), value + values[step] + delta*values.get(tail, 0))
        remaining[u] -= 1
        if remaining[u] or u in rows:
            ids[v] = len(slots)
            slots.append(new)
        else:
            slots[src] = new
            ids[v] = ids.pop(u)
        assert len(slots) <= len(rows)
    assert len(slots) == len(rows) and ids.keys() == rows
    return slots


def verify(rows, order):
    tree = prefixes(rows, order)
    edges = choose_parents(rows, tree)
    assert len(rows)-1 <= len(edges) <= len(tree)-1
    values = {1 << j: -128 + ((j*91 + 19) % 256) for j in order}
    expected = {v: sum(x for b, x in values.items() if v & b) for v in rows}
    assert dict(replay(rows, edges, values)) == expected
    a = 1 << order[-1]
    low = {v for v in rows if not v & a}
    high = {v ^ a for v in rows if v & a}
    projected = low | high
    t = prefixes(projected, order[:-1])
    edges = {x: x ^ max((1 << j for j in order[:-1] if x >> j & 1),
                         key=lambda bit: order.index(bit.bit_length()-1)) for x in t if x}
    candidates = [set(), high-low, {v for v in high-low if v % 3 == 0}]
    for marked in candidates:
        flags = {v: 1 for v in marked}
        out = dict(replay(projected, edges, values, flags, a))
        moves = {(v ^ u, flags.get(v, 0)-flags.get(u, 0)) for v, u in edges.items()
                 if flags.get(v, 0) != flags.get(u, 0)}
        assert len(moves) <= 2*(len(order)-1)
        for v in high-marked:
            out[v | a] = out[v]+values[a]
            if v not in low:
                del out[v]
        assert out == expected


def main():
    for support in range(1, 256):
        rows = {x for x in range(8) if support >> x & 1}
        for order in permutations(range(3)):
            verify(rows, order)
    rng = Random(321109)
    for _ in range(100):
        n = rng.randint(4, 10)
        rows = set(rng.sample(range(1 << n), rng.randint(1, min(64, 1 << n))))
        verify(rows, rng.sample(range(n), n))
    # Two orders can have complementary useful temporary parents.
    rows = {0, 3, 5, 24, 40}
    order = [0, 1, 2, 4, 5, 3]
    a = prefixes(rows, order)
    b = prefixes(rows, order[::-1])
    assert [len(choose_parents(rows, t)) for t in (a, b, a | b)] == [7, 7, 6]
    for r in range(1, 7):
        n, base = 2*r+1, (1 << r)-1
        rows = {v ^ base for v in range(1 << n) if v.bit_count() in (r, r+1)}
        assert len(rows) == 2*comb(n, r)
        tree = prefixes(rows, range(n))
        assert len(tree) == len(rows)+comb(n, r+2)
        edges = {v: v ^ ((v & base & -(v & base)) if (v ^ base).bit_count() == r
                         else ((v & ~base) & -(v & ~base))) for v in rows if v}
        assert set(edges.values()) <= rows
        values = {1 << j: (61*j)%256-128 for j in range(n)}
        assert dict(replay(rows, edges, values)) == {
            v: sum(x for b, x in values.items() if v & b) for v in rows}
        print("middle", n, len(tree)-1, len(edges))
    n = 12
    a = 1 << (n-1)
    rows = {x for x in range(1 << n) if x.bit_count()%2 == 0}
    tree = prefixes(rows, range(n))
    edges = {x: x ^ (1 << (x.bit_length()-1)) for x in range(1, a)}
    flags = {x: x.bit_count()%2 for x in range(a)}
    deltas = {(v ^ u, flags[v]-flags[u]) for v, u in edges.items()}
    assert len(tree)-1 == 3071 and len(edges)+len(deltas) == 2068
    result = replay(set(range(a)), edges, values, flags, a)
    assert dict(result) == {v: sum(x for b, x in values.items() if v & b) for v in rows}
    print("parity", n, len(tree)-1, len(edges)+len(deltas))


if __name__ == "__main__":
    main()
