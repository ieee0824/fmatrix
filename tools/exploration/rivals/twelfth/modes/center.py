"""Radius-optimal adjacent-difference schedule for fixed2048.table()."""
from collections import defaultdict
from fixed2048 import table


START = (6, 10, 15)
ROOT = sum(1 << k for k in START)


def points(m):
    return tuple(i for i in range(22) if m >> i & 1)


def plan():
    where = defaultdict(list)
    for j, x in enumerate(table()):
        if x:
            where[x].append(j)
    dist = {x: sum(abs(i-j) for i, j in zip(START, points(x))) for x in where}
    assert len(where) == 1270 and dist[ROOT] == 0 and max(dist.values()) == 29
    child = defaultdict(list)
    registers = {}
    for x in sorted(where, key=lambda m: (-dist[m], m)):
        child[x].sort(key=lambda e: registers[e[0]])
        needs = [registers[y] for y, _ in child[x]]
        registers[x] = max(1, needs[-1] if needs else 0,
                           1+needs[-2] if len(needs) > 1 else 0)
        if x == ROOT:
            continue
        for k in range(1, 22):
            y = x ^ (3 << (k-1))
            if dist.get(y, -1) == dist[x]-1:
                child[y].append((x, k if x & (1 << (k-1)) else -k))
                break
        else:
            raise AssertionError(("no monotone step", points(x)))
    seq = []
    def visit(m, dst, src, delta):
        seq.append((dst, src, delta, m, where[m]))
        for j, (x, edge) in enumerate(child[m]):
            visit(x, dst + (j+1 < len(child[m])), dst, edge)
    visit(ROOT, 0, None, 0)
    assert len(seq) == 1270
    assert 1+max(x[0] for x in seq) == registers[ROOT] <= 10
    return seq, max(dist.values())


def check():
    seq, depth = plan()
    width = 1+max(row[0] for row in seq)
    omitted = set(START) | {i+1 for i in START}
    vectors = [[int(i == k) for i in range(22)] for k in range(22)]
    vectors += [[-128]*22, [127]*22, [(-128, 127)[i % 2] for i in range(22)]]
    for b in vectors:
        raw = [0] + [b[k]-b[k-1] for k in range(1, 22)]
        seed = raw[7]+raw[11]+raw[16]+sum(b[i] for i in range(22) if i not in omitted)
        steps = [2*v for v in raw]
        reg = [None]*width
        filled = set()
        for dst, src, e, m, stores in seq:
            if src is None:
                reg[dst] = seed
            else:
                reg[dst] = reg[src]+(steps[e] if e > 0 else -steps[-e])
            assert reg[dst] == sum(b)-2*sum(b[i] for i in points(m))
            assert not filled.intersection(stores)
            filled.update(stores)
        assert len(filled) == 2034
    print("root", START, "D registers", width, "with differences", width+21,
          "depth", depth, "adds/subs", 21+18+len(seq)-1, "stores", len(filled))


if __name__ == "__main__":
    check()
