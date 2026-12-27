"""Enumerate the fixed programs independently of the mask legality oracle.
Use python3 -B factored.py. All identifiers are local bit positions.
"""
from itertools import product
from rectangles import table_masks


def weight(s, k):
    return [v for v in range(1 << s) if v.bit_count() == k]


def y36(move):
    # Columns 0..5 are X, columns 6..10 are Y with t=6. Group by
    # the allowed range of X. Each yielded pair is a complete output.
    groups = {"all": [], "lo": [], "hi": [], "mid": []}
    for y in range(32):
        k = y.bit_count()
        if not 1 <= k <= 4:
            continue
        if k == 1:
            groups["hi"].append(y)
        elif move and y & 1:
            if k == 2:
                groups["lo"].append(y)
            elif k == 3:
                groups["mid"].append(y)
        else:
            groups["lo" if k == 4 else "all"].append(y)
    assert list(map(len, groups.values())) == ([10, 5, 5, 6] if move else [20, 5, 5, 0])
    xs = weight(6, 2) + weight(6, 3) + weight(6, 4)
    spans = {"all": xs, "lo": xs[1:35], "hi": xs[15:-1], "mid": xs[15:35]}
    pairs = []
    for kind, ys in groups.items():
        row = spans[kind]
        assert len(row) % 2 == 0
        for y in ys:
            for i in range(0, len(row), 2):
                pairs.append(((row[i], y, 0), (row[i+1], y, 0)))
    for a, b in zip(groups["lo"], groups["hi"]):
        pairs.append(((xs[0], a, 0), (xs[-1], b, 0)))
    return pairs


def tails(n, part, move):
    # Entries describe which XY categories allow each z, in native z order.
    all4 = "UNDP"
    if n == 32 and part == 0:
        if move:
            return 2, ("UN", "NDP", all4, "N", all4, "N", all4, "")
        return 2, ("UN", *(all4 for _ in range(6)), "ND")
    if n == 32:
        return 0, (all4,)*4 + ("N",)*int(4*move)
    if n == 36:
        assert part != 0
        return 0, (all4,) + ("N",)*int(move)
    assert n == 40
    return 0, (all4,)*7 + (("ND" if part < 2 else all4),)


def bands(n, s):
    dx, dy = (3, 2) if n == 36 else (2, 2)
    # In width 36, U_x (4,2) and D_x (2,2) have identical tails and
    # are individually odd-by-odd. Concatenate before vectorization.
    if n == 36:
        yield "U", weight(s, dx+1) + weight(s, dx-1), weight(s, dy)
    for kind, i, j in (("U",1,0), ("U",0,1), ("N",0,0), ("D",-1,0),
                       ("D",0,-1), ("P",1,-1), ("P",-1,1)):
        if n == 36 and j == 0 and i != 0:
            continue
        yield kind, weight(s, dx+i), weight(s, dy+j)


def enumerate_sections(n, part, move):
    if n == 36 and part == 0:
        return (6, 5, 0, 0, [y36(move)])
    s = {32: 4, 36: 6, 40: 5}[n]
    z0, use = tails(n, part, move)
    assert all(use[z0] == "UNDP" and use[z] in ("UN","N","ND","NDP","UNDP","") for z in range(len(use)))
    sections = {z: [] for z in [z0] + [z for z in range(len(use)) if z != z0 and use[z]]}
    for kind, xs, ys in bands(n, s):
        swap = len(xs) % 2 != 0
        inner, outer = (ys, xs) if swap else (xs, ys)
        assert len(inner) % 2 == 0
        for j in outer:
            for a in range(0, len(inner), 2):
                # These stores share one anchor vector before the next
                # pair is generated. Each z has its own output pointer.
                for z, section in sections.items():
                    if kind in use[z]:
                        section.append(tuple((j, i, z) if swap else (i, j, z) for i in inner[a:a+2]))
    return (s, s, len(use), z0, list(sections.values()))


def check(n, part, move):
    sx, sy, zsize, z0, sections = enumerate_sections(n, part, move)
    pairs = [pair for sec in sections for pair in sec]
    triples = [t for pair in pairs for t in pair]
    masks = [x | (y << sx) | (z << (sx + sy)) for x, y, z in triples]
    target = table_masks(n, part, move)
    assert len(masks) == len(target) == len(set(masks)) and set(masks) == target, (n,part,move)
    for lane in range(4):
        def val(v):
            return sum(((53*i+73*lane+1) % 256)-128 for i in range(16) if v >> i & 1)
        bias = 0xfffd - lane
        zval = [val(z << (sx + sy)) for z in range(max(zsize, 1))]
        xval = [bias + zval[z0] + val(x) for x in range(1 << sx)]
        yval = [val(y << sx) for y in range(1 << sy)]
        for mask, (x,y,z) in zip(masks, triples):
            base = (xval[x] + yval[y]) & 0xffff
            assert (base + zval[z] - zval[z0]) & 0xffff == (bias + val(mask)) & 0xffff
    sizes = [len(sec)*2 for sec in sections]
    return len(target), (1 << sx) + (1 << sy) + zsize, sizes


if __name__ == "__main__":
    for n, move in product((32,36,40), (True,False)):
        tables = [check(n, part, move) for part in range(3)]
        slots = sum(v[0] for v in tables)
        peak = max(v[1] for v in tables)
        if move:
            assert (slots, peak) == {32:(2364,40),36:(4890,130),40:(11400,72)}[n]
        print(n, "move" if move else "plain", "slots", slots, "peak", peak,
              "output-vadd", slots//2, "tail-sections", [v[2] for v in tables])
