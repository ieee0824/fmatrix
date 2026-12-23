"""Independent time-cell oracle for large implicit and adversarial inputs."""
import struct

if __package__:
    from . import implicit
else:
    import implicit


def path_counts(x, y):
    children = {}
    for t, (a, b) in enumerate(zip(x, y, strict=True)):
        if not t or a != x[t-1]:
            u = (t, 0)
        if not t or b != y[t-1]:
            v = (t, 1)
        if a and b and (u[0] == t or v[0] == t):
            children.setdefault(min(u, v), []).append(max(u, v))
    for node in children:
        side = node[1]
        yield 0, side
        for i in range(1, 4):
            c = children[node]
            if len(c) != 1 or c[0] not in children:
                break
            node = c[0]
            yield i, side


def weighted(m, n, xs, ys):
    out = [[0, 0] for _ in range(4)]
    for i, x in enumerate(xs):
        for j, y in enumerate(ys):
            copies = len(range(i, m, len(xs))) * len(range(j, n, len(ys)))
            for length, side in path_counts(x, y):
                out[length][side] += copies
    return out


def witness(k, variant):
    children = [1]*(k-1+variant)+[2]+[1]*(k+2-variant)
    x, y = [], []
    for start in range(2):
        level = [-1, -1]
        level[start] = 1
        if start:
            x.extend([0, 0])
            y.extend([0, 1])
        for i, count in enumerate(children):
            child = 1-((start+i) % 2)
            for _ in range(count):
                level[child] *= -1
                x.append(level[0])
                y.append(level[1])
    return [x], [y]


def vector_schedules(d):
    """Full support and no equal internal boundaries across the two sides."""
    k = 5*d+6
    xs, ys = [], []
    for code in range(1 << d):
        bits = [(code >> j) & 1 for j in range(d)]
        left = {1} | {5*i+3-2*x for i, x in enumerate(bits, 1)}
        right = {k-1} | {5*i+2*y for i, y in enumerate(bits, 1)}
        xs.append(implicit.alternating(k, left))
        ys.append(implicit.alternating(k, right))
    return xs, ys


def adversarial():
    for k in range(1, 4):
        for variant in range(2):
            yield f"tight-{k}-{variant}", 1024, 1024, *witness(k, variant)
    for d, copies in [(6, 1), (8, 1), (8, 64)]:
        size = copies << d
        yield f"ov-{d}x{copies}", size, size, *vector_schedules(d)


def build(path, suite):
    data = bytearray(16)
    records = []
    for name, m, n, xs, ys in (implicit.cases() if suite == "implicit" else adversarial()):
        c = implicit.append_case(data, name, m, n, xs, ys)
        c["Windows"] = weighted(m, n, xs, ys)
        if name.startswith("ov-"):
            d, copies = map(int, name[3:].split("x"))
            if c["Rank"] != (d+1)*m*n + 3**d*copies**2 or c["P"] != (2*d+3)*m*n:
                raise ValueError("vector construction differs from elimination")
        records.append(c)
    if not records or len(data) > 96 << 20:
        raise ValueError("invalid window input size")
    struct.pack_into("<4I", data, 0, 0x31545041, len(data), len(records), 12)
    path.write_bytes(data)
    return records
