"""Adjacent-difference generation of all D values in the fixed 2,048-slot layout.

plan() yields (destination vector, source vector, signed edge, mask, stores).
Root edge 0 starts with the signed seed. For other rows edge +k means adding
2*(B[k]-B[k-1]) and -k subtracting it. No table value is reloaded.
"""
from collections import defaultdict, deque
from fixed2048 import table


ROOT = (1 << 0) | (1 << 2) | (1 << 4)


def plan():
    where = defaultdict(list)
    for i, x in enumerate(table()):
        if x:
            where[x].append(i)
    # Pick a short path from the seed to every triple.
    todo, depth, child = deque([ROOT]), {ROOT: 0}, defaultdict(list)
    while todo:
        x = todo.popleft()
        for i in range(21):
            pair = (x >> i) & 3
            if pair not in (1, 2):
                continue
            y = x ^ (3 << i)
            if y in where and y not in depth:
                depth[y] = depth[x]+1
                child[x].append((y, (-1 if pair == 1 else 1)*(i+1)))
                todo.append(y)
    assert set(depth) == set(where) and len(depth) == 1270
    # A high-pressure last child may overwrite its parent's register.
    pressure = {}
    for x in reversed(list(depth)):
        child[x].sort(key=lambda e: pressure[e[0]])
        r = [pressure[y] for y, _ in child[x]]
        pressure[x] = max(1, r[-1] if r else 0, 1+r[-2] if len(r) >= 2 else 0)
    assert pressure[ROOT] <= 11
    out = []
    def write(x, reg, src, edge):
        out.append((reg, src, edge, x, where[x]))
        for j, (y, change) in enumerate(child[x]):
            write(y, reg + (j+1 < len(child[x])), reg, change)
    write(ROOT, 0, None, 0)
    assert 1+max(row[0] for row in out) == pressure[ROOT]
    return out, max(depth.values())


def check():
    seq, depth = plan()
    width = 1+max(row[0] for row in seq)
    assert {abs(e) for _, _, e, _, _ in seq} == set(range(22))
    # Coefficient-level check on all 22 unit vectors, plus extreme int8 inputs.
    tests = [[int(j == k) for j in range(22)] for k in range(22)]
    tests.extend([[-128]*22, [127]*22, [(-128, 127)[i % 2] for i in range(22)]])
    for b in tests:
        raw = [b[k]-b[k-1] for k in range(1, 22)]
        seed = raw[0]+raw[2]+raw[4]+sum(b[6:])
        step = [0] + [2*d for d in raw]
        v = [None]*width
        slots = [None]*2048
        total = sum(b)
        for dst, src, edge, mask, stores in seq:
            if edge:
                v[dst] = v[src] + (step[edge] if edge > 0 else -step[-edge])
            else:
                v[dst] = seed
            assert v[dst] == total-2*sum(x for i, x in enumerate(b) if mask >> i & 1)
            for j in stores:
                assert slots[j] is None
                slots[j] = v[dst]
        assert sum(x is not None for x in slots) == 2034
    print("masks", len(seq), "vector adds/subs", 21+18+len(seq)-1,
          "shifts", 21, "stores", sum(len(p[-1]) for p in seq),
          "D registers", width, "with differences", width+21,
          "longest chain after seed", depth)


if __name__ == "__main__":
    check()
