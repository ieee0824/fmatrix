"""Held-out row-major products for up to two dense ranges per segment."""
import hashlib
from pathlib import Path
import random
import re

if __package__:
    from . import product_cases as pc
else:
    import product_cases as pc


TOTALS = {"dualfar": 8, "dualscatter": 8, "dualzero": 3, "dualone": 4, "dualmany": 4,
          "dualgap": 5, "dualholes": 4, "dualedge": 7, "dualtail": 9, "dualpublic": 4}
FAR = ((16, 16, 0), (33, 79, 0), (64, 60, 1), (95, 113, 2),
       (128, 96, 3), (159, 144, 4), (112, 207, 7), (210, 222, 11))
SOURCE = Path(__file__).resolve().parents[2]/"build"/"tworange-networkx-3.5.txt"
SOURCE_SHA256 = "2145605953149916941b6f14d0acc1fbed03b4a2dd0850f3e78b6427af56e26b"


def right(seed, k, n):
    rng = random.Random("two ranges, right "+seed)
    return [rng.randrange(-128, 128) for _ in range(k*n)]


def generated(case, m, k, n, positions, seed=None):
    """Draw support and values independently so we can hold either fixed."""
    seed = seed or case
    places = random.Random("two ranges, positions "+seed)
    values = random.Random("two ranges, left "+seed)
    a = []
    for i in range(m):
        row = [0]*k
        for j in sorted(positions(i, places)):
            row[j] = values.randrange(-128, 128) or 1
        a.extend(row)
    return pc.Problem(case, m, k, n, a, right(seed, k, n))


def far(left, last, extra):
    def positions(i, rng):
        a = rng.randint(8, 304-left)
        b = rng.randint(464, 760-last)
        # Different four-column words, separated from the two dense ranges.
        outside = rng.sample(range(328, 441, 8), extra)
        return set(range(a, a+left)) | set(range(b, b+last)) | set(outside)
    return generated(f"dualfar-{left:03}-{last:03}-{extra:02}", 41, 768, 4, positions)


def scatter(p):
    """The same inner permutation in A and B preserves every integer output."""
    order = list(range(p.k))
    random.Random("two ranges, scatter "+p.case).shuffle(order)
    return pc.Problem(p.case.replace("dualfar", "dualscatter"), p.m, p.k, p.n,
                      [p.a[i*p.k+j] for i in range(p.m) for j in order],
                      [p.b[j*p.n+t] for j in order for t in range(p.n)])


def public_matrices(path=SOURCE):
    """Read data literals as text only. Never import the downloaded module."""
    if not path.is_file():
        raise FileNotFoundError(f"see docs/TWO_RANGE_EVALUATION.md to fetch {path}")
    raw = path.read_bytes()
    if hashlib.sha256(raw).hexdigest() != SOURCE_SHA256:
        raise ValueError("unexpected NetworkX 3.5 social.py SHA-256")
    text = raw.decode("utf-8")
    # NetworkX inserts nonzero entries in row order into an undirected graph.
    # The literal is asymmetric. On a repeated edge the last weight wins.
    data = re.search(r'^    zacharydat = .*?\n(.*?)"""', text, re.M | re.S)[1]
    karate = [0]*(34*34)
    for pos, value in enumerate(map(int, data.split())):
        if value:
            i, j = divmod(pos, 34)
            karate[pos] = karate[j*34+i] = value
    yield "karate", 34, karate

    data = text.split("def les_miserables_graph():", 1)[1]
    edges = re.findall(r'^    G\.add_edge\("([^"]+)", "([^"]+)", weight=(\d+)\)$', data, re.M)
    nodes = {}
    novel = [0]*(77*77)
    for a, b, weight in edges:
        i = nodes.setdefault(a, len(nodes))
        j = nodes.setdefault(b, len(nodes))
        novel[i*77+j] = novel[j*77+i] = int(weight)
    yield "lesmis", 77, novel


def problems(suite):
    if suite in ("dualfar", "dualscatter"):
        for spec in FAR:
            p = far(*spec)
            yield p if suite == "dualfar" else scatter(p)
    elif suite == "dualzero":
        for count in (0, 1, 7):
            def positions(i, rng):
                return [] if i % 5 == 0 else rng.sample(range(0, 257, 32), count)
            yield generated(f"dualzero-{count}", 19, 257, 3, positions)
    elif suite == "dualone":
        for width in (17, 95, 240, 768):
            def positions(i, rng):
                x = rng.randint(0, 768-width)
                return range(x, x+width)
            yield generated(f"dualone-{width:03}", 27, 768, 5, positions, f"runs-{width}")
    elif suite == "dualmany":
        for runs in (3, 4, 5, 6):
            def positions(i, rng):
                cell, width = 768//runs, 240//runs
                for j in range(runs):
                    x = j*cell+rng.randint(8, cell-width-8)
                    yield from range(x, x+width)
            yield generated(f"dualmany-{runs}", 27, 768, 5, positions, "runs-240")
    elif suite == "dualgap":
        for gap in (1, 7, 16, 33, 63):
            def positions(i, rng):
                x = rng.randrange(152)
                return set(range(x, x+64)) | set(range(x+64+gap, x+160+gap))
            yield generated(f"dualgap-{gap:02}", 23, 384, 4, positions, "gap")
    elif suite == "dualholes":
        for missing in (16, 32, 48, 64):
            def positions(i, rng):
                for x in (rng.randrange(160), rng.randrange(464, 641)):
                    holes = rng.sample(range(x+1, x+127), missing)
                    yield from set(range(x, x+128)).difference(holes)
            yield generated(f"dualholes-{missing:02}", 23, 768, 4, positions)
    elif suite == "dualedge":
        for k in (8191, 8192, 8193, 8207, 8208, 8209, 8353):
            def positions(i, rng):
                if i == 0:
                    return range(k)  # All columns also survive shared pairing.
                if i == 1:
                    return set(range(55, 117)) | set(range(8153, min(k, 8232))) | set(range(k-35, k))
                if i == 2:
                    return set(range(13)) | {4095, 4096} | set(range(k-36, k-2))
                return []
            yield generated(f"dualedge-{k}", 4, k, 5, positions)
    elif suite == "dualtail":
        def positions(i, rng):
            x = rng.randrange(114)
            return set(range(x, x+65)) | {205, 231, 257, 283, 309} | set(range(476, 573))
        p = generated("dualtail", 17, 573, 9, positions)
        for n in range(1, 10):
            b = [v for j, v in enumerate(p.b) if j % p.n < n]
            yield pc.Problem(f"dualtail-{n}", p.m, p.k, n, p.a.copy(), b)
    elif suite == "dualpublic":
        for name, k, a in public_matrices():
            for n in (4, 7):
                case = f"dualpublic-{name}-{n}"
                yield pc.Problem(case, k, k, n, a.copy(), right(case, k, n))
    else:
        raise ValueError(suite)
