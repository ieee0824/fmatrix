"""Radius-five star schedule, same plan() interface as walk.py.

Use w[k] = B[k] - B[0] for k=1..21; no w[0] is required. The seed is
w[1] - B[3] - B[8] + sum(B[i] for 2 <= i <= 21 except 3 and 8).
Positive edge k adds 2*w[k] to the parent. Negative edge -k subtracts it.
All output positions are the exact fixed2048.table() layout.
"""
from collections import defaultdict, deque
from fixed2048 import table


START = (0, 3, 8)
ROOT = sum(1 << k for k in START)


def plan():
    where = defaultdict(list)
    for j, x in enumerate(table()):
        if x:
            where[x].append(j)
    todo, depth, child = deque([ROOT]), {ROOT: 0}, defaultdict(list)
    while todo:
        x = todo.popleft()
        for k in range(1, 22):
            y = x ^ (1 | (1 << k))
            if y in where and y not in depth:
                child[x].append((y, -k if x & 1 else k))
                depth[y] = depth[x]+1
                todo.append(y)
    assert set(depth) == set(where) and len(depth) == 1270
    assert max(depth.values()) == 5
    need = {}
    for x in reversed(list(depth)):
        child[x].sort(key=lambda e: need[e[0]])
        r = [need[y] for y, _ in child[x]]
        need[x] = max(1, r[-1] if r else 0, 1+r[-2] if len(r)>1 else 0)
    seq = []
    def visit(x, dst, src, edge):
        seq.append((dst, src, edge, x, where[x]))
        for i, (t, e) in enumerate(child[x]):
            visit(t, dst + (i+1 < len(child[x])), dst, e)
    visit(ROOT, 0, None, 0)
    assert 1+max(x[0] for x in seq) == need[ROOT] <= 6
    return seq, max(depth.values())


def check():
    seq, depth = plan()
    width = 1+max(row[0] for row in seq)
    assert {abs(e) for _, _, e, _, _ in seq} == set(range(22))
    vectors = [[int(i == j) for i in range(22)] for j in range(22)]
    vectors += [[-128]*22, [127]*22, [(-128, 127)[i % 2] for i in range(22)]]
    for b in vectors:
        raw = [0]+[b[k]-b[0] for k in range(1, 22)]
        seed = raw[1]-b[3]-b[8]+sum(b[i] for i in range(2, 22) if i not in (3, 8))
        delta = [2*d for d in raw]
        reg = [None]*width
        written = set()
        for dst, src, e, mask, slots in seq:
            if src is None:
                reg[dst] = seed
            else:
                reg[dst] = reg[src]+(delta[e] if e > 0 else -delta[-e])
            assert reg[dst] == sum(b)-2*sum(v for i, v in enumerate(b) if (mask>>i) & 1)
            assert not written.intersection(slots)
            written.update(slots)
        assert len(written) == 2034
    print("root", START, "D registers", width, "with differences", width+21,
          "depth", depth, "adds/subs", 21+20+len(seq)-1, "stores", len(written))


if __name__ == "__main__":
    check()
