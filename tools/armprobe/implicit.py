"""Implicit matrices with an independent, multiplicity-weighted rank oracle."""
import struct


def alternating(k, cuts):
    out = [1]
    for i in range(1, k):
        out.append(-out[-1] if i in cuts else out[-1])
    return out


def overlap_rank(x, y):
    """Sparse integer elimination on the actual intersection lengths."""
    i = j = -1
    rows = []
    for t, (a, b) in enumerate(zip(x, y, strict=True)):
        if a and (t == 0 or a != x[t-1]):
            i += 1
            rows.append({})
        if b and (t == 0 or b != y[t-1]):
            j += 1
        if a and b:
            rows[i][j] = rows[i].get(j, 0) + 1
    edges = sum(map(len, rows))
    basis = {}
    for row in rows:
        while row:
            key = min(row)
            if key not in basis:
                basis[key] = row
                break
            pivot = basis[key]
            reduced = {k: row.get(k, 0)*pivot[key] - pivot.get(k, 0)*row[key]
                       for k in row.keys() | pivot.keys()}
            row = {k: v for k, v in reduced.items() if v}
    return edges, len(basis)


def marks(signal):
    return {t: v-(signal[t-1] if t else 0) for t, v in enumerate(signal)
            if v != (signal[t-1] if t else 0)}


def append_case(payload, name, m, n, xs, ys):
    """Repeated signal types are used only by the independent oracle."""
    k = len(xs[0])
    p = rank = 0
    for i, x in enumerate(xs):
        for j, y in enumerate(ys):
            copies = len(range(i, m, len(xs))) * len(range(j, n, len(ys)))
            edges, r = overlap_rank(x, y)
            p += copies * edges
            rank += copies * r
    start = len(payload)
    payload.extend(bytes(32))
    entry = struct.Struct("<iiq").pack
    left, right = [marks(x) for x in xs], [marks(y) for y in ys]
    for i in range(m):
        for t, v in left[i % len(xs)].items():
            payload.extend(entry(i, t, v))
    za = (len(payload)-start-32)//16
    for t in range(k):
        for j in range(n):
            value = right[j % len(ys)].get(t)
            if value:
                payload.extend(entry(t, j, value))
    length = len(payload)-start
    zb = (length-32)//16-za
    struct.pack_into("<8I", payload, start, length, m, k, n, za, zb, 1, 4)
    return dict(Name=name, M=m, K=k, N=n, ZA=za, ZB=zb, P=p, Rank=rank)


def cases():
    x1, y1 = alternating(9, {1, 3, 4, 7}), alternating(9, {2, 5, 6, 8})
    x2, y2 = alternating(9, {1, 3, 6, 7}), alternating(9, {2, 4, 5, 8})
    hole = [1, 0, 2, 0, 0, 0, -1, -1, -1]
    yield "all", 65536, 65536, [[1]], [[1]]
    yield "odd", 65536, 65536, [x1], [y1]
    yield "even", 65536, 65536, [x2], [y2]
    yield "mixture", 43691, 32771, [hole, x1, x2], [y2, y1, [1]*9, hole]
    yield "none", 32769, 32767, [[1, 0, 0]], [[0, 0, 1]]
    for k, m, n in [(513, 251, 197), (4097, 7, 19)]:
        yield (f"chain-{k}", m, n, [alternating(k, set(range(1, k, 2)))],
               [alternating(k, set(range(2, k, 2)))])


def build(path):
    data = bytearray(16)
    records = [append_case(data, *args) for args in cases()]
    if len(data) > 96 << 20:
        raise ValueError("implicit input too large")
    struct.pack_into("<4I", data, 0, 0x31545041, len(data), len(records), 4)
    path.write_bytes(data)
    return records
