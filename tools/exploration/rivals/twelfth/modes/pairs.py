"""Build all 1,270 triple values from the minimum 102 selected pair values."""
from itertools import combinations
from collections import defaultdict
from fixed2048 import table


def plan():
    anchors = [set(range(a, a+8)) for a in (0, 11)]
    w = [{a+6, a+7} for a in (0, 11)]
    v = [set(range(a, a+11)) - t for a, t in zip((0, 11), w)]
    graph = {x for block in w+v for x in combinations(sorted(block), 2)}
    graph.update((a, b) for a in anchors[0] for b in anchors[1]
                 if a in w[0] or b in w[1])
    assert len(graph) == 102
    slots = defaultdict(list)
    for index, mask in enumerate(table()):
        if mask:
            slots[mask].append(index)
    assert len(slots) == 1270
    ordinary = set()
    required = set()
    for off in (0, 11):
        opp = 11-off
        required.update(sum(1 << (off+x) for x in t)
                        for t in combinations(range(11), 3))
        special = {p for c in ((0, 3, 8), (1, 4, 9), (2, 5, 10), (6, 7))
                   for p in combinations(c, 2)}
        assert len(special) == 10
        for i in range(11):
            for j, k in combinations(range(11), 2):
                if i < 8 or (j, k) in special:
                    required.add((1 << (opp+i)) | (1 << (off+j)) | (1 << (off+k)))
    assert required == set(slots)
    withheld = {6, 8, 19}
    pair_plan = defaultdict(list)
    for mask, addresses in sorted(slots.items()):
        t = tuple(i for i in range(22) if (mask >> i) & 1)
        i, j = next(e for e in combinations(t, 2) if e in graph)
        if i in withheld:
            i, j = j, i
        assert i not in withheld
        k = next(x for x in t if x != i and x != j)
        pair_plan[i, j].append((k, addresses))
        ordinary.add(i)
    assert len(pair_plan) == 102 and len(ordinary) == 19
    return sorted(pair_plan.items())


def check():
    steps = plan()
    masks = table()
    for b in ([-128]*22, [127]*22, [(89*x+27) % 256-128 for x in range(22)]):
        z = [-2*x for x in b]
        total = sum(b)
        result = [0]*len(masks)
        old = None
        qn = pn = tn = copies = 0
        for (i, j), out in steps:
            if i != old:
                q = total + z[i]
                old = i
                qn += 1
            p = q + z[j]
            pn += 1
            for k, addrs in out:
                d = p + z[k]
                tn += 1
                copies += len(addrs)-1
                for x in addrs:
                    result[x] = d
        assert (qn, pn, tn, copies) == (19, 102, 1270, 764)
        assert all(result[t] == total-2*sum(v for j, v in enumerate(b) if m >> j & 1)
                   for t, m in enumerate(masks) if m)
    print("Q", qn, "P", pn, "T", tn, "repeated stores", copies,
          "stores", tn+copies, "adds with K", 21+qn+pn+tn)


if __name__ == "__main__":
    check()
