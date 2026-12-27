"""Recompute column-tree admission without reading the executable's choices."""
from argparse import ArgumentParser
from array import array
from functools import lru_cache
from itertools import combinations
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_groups
import row_match
import row_states
from row_order import output
import row_recovery

ROOT = row_states.ROOT.parent/"coltree"
SIZES = (259, 4099, 83456)
STYLES = ("path", "pathmix", "tree", "treemix", "opposite", "random64", "rescue", "minor",
          "blocks", "blockmix", "hybrid", "pairs")
NAMES = ("dense", "ones-or-csr", "direct", "panel-byte", "lut4", "lut8", "path2", "path3",
         "plain3", "mean2", "mean3", "bound3", "go3", "rescue3", "union3", "blocks3")
PAIRS = [(a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = """lut8/lut4 lut8/dense mean2/path2 mean3/path3 mean3/plain3 mean3/mean2 bound3/mean3
    rescue3/bound3 rescue3/mean3 rescue3/go3 union3/rescue3 blocks3/rescue3 blocks3/union3
    mean2/lut8 mean3/lut8 mean2/dense mean3/dense mean2/direct mean3/direct
    rescue3/lut8 rescue3/lut4 rescue3/direct rescue3/panel-byte rescue3/dense rescue3/ones-or-csr
    union3/lut8 union3/lut4 union3/direct union3/panel-byte union3/dense union3/ones-or-csr
    blocks3/lut8 blocks3/lut4 blocks3/direct blocks3/panel-byte blocks3/dense blocks3/ones-or-csr"""
FULL = (1 << 128)-1
BITS = tuple(bytes((v >> j) & 1 for j in range(8)) for v in range(256))
GROUPS = tuple(((1 << w)-1) << j for w, span in ((3, range(0, 75, 3)), (2, range(75, 127, 2)),
                                                (1, (127,))) for j in span)


def tree_samples(rng, n, m, b, path=False):
    below = [1 << i for i in range(n)]
    for i in range(n-1, 0, -1):
        below[i-1 if path else (i-1)//2] |= below[i]
    # Sample distinct signed supports until the exact alphabet is exhausted.
    count = {(128, 2): 16258, (64, 3): 83456, (128, 3): 683008}[n, b]
    codes = rng.sample(range(count), min(m, count))
    needed = {code//2 for code in codes}
    support = {}
    j = 0
    for w in range(b+1):
        for edges in combinations(range(1, n), w):
            if j in needed:
                y = 0
                for e in edges:
                    y ^= below[e]
                support[j] = y
            j += 1
    require(2*j == count, "tree capacity")
    rows = [support[z//2] ^ ((1 << n)-1 if z & 1 else 0) for z in codes]
    return [rows[i % len(rows)] for i in range(m)]


def permute(rows, order):
    byte_maps = [[sum(1 << order[8*j+d] for d in range(8) if v >> d & 1) for v in range(256)]
                 for j in range(16)]
    return [sum(t[x] for x, t in zip(v.to_bytes(16, "little"), byte_maps)) for v in rows]


def sample(m, style, seed):
    rng = Random(seed)
    flip = rng.getrandbits(128)
    order = list(range(128))
    if style in ("path", "pathmix"):
        rows = tree_samples(rng, 128, m, 2, True)
    elif style in ("tree", "treemix", "hybrid"):
        rows = [v ^ flip for v in tree_samples(rng, 128, m, 3)]
        if style == "hybrid":
            for i in range(1, m, 2):
                rows[i] = flip ^ sum(1 << j for j in rng.sample(range(128), 3))
    elif style == "opposite":
        rows = [v | ((((1 << 64)-1) ^ v) << 64) for v in tree_samples(rng, 64, m, 3)]
    elif style == "random64":
        rows = [sum(1 << j for j in rng.sample(range(128), 64)) for _ in range(m)]
    elif style == "rescue":
        core = [i for i in range(128) if i.bit_count() <= 3 and i & 8 == 0]
        for i in range(1, 4):
            core += [(1 << i)-1, ((1 << i)-1) << (7-i)]*7
        core += [0]*42 + [1 << j for j in range(7, 13)]
        require(len(core) == 132, "rescue core")
        rows = core*(m//132)+[0]*(m % 132)
        rng.shuffle(rows)
    elif style == "minor":
        rows = [flip ^ rng.choice((0, FULL)) ^ sum(1 << j for j in rng.sample(range(128), rng.randrange(4)))
                for _ in range(m)]
    elif style in ("blocks", "blockmix"):
        rows = []
        for _ in range(m):
            x = flip ^ rng.choice((0, FULL))
            for group in rng.sample(GROUPS, 3):
                x ^= rng.randint(1, (1 << group.bit_count())-1)*(group & -group)
            rows.append(x)
    elif style == "pairs":
        pairs = [(1 << i) | (1 << j) for i, j in combinations(range(128), 2)]
        rng.shuffle(pairs)
        rows = [pairs[i % len(pairs)] for i in range(m)]
    else:
        raise ValueError(style)
    if style in ("pathmix", "treemix", "opposite", "blockmix"):
        Random(179*seed).shuffle(order)
        rows = permute(rows, order)
    b = array("b", [0])*512
    src = array("b", Random(193*seed).randbytes(512))
    for i, j in enumerate(order):
        b[4*j:4*j+4] = src[4*i:4*i+4]
    return rows, b


def roster():
    for m in SIZES:
        for style in STYLES:
            base = {"pathmix": "path", "treemix": "tree", "blockmix": "blocks",
                    "hybrid": "tree"}.get(style, style)
            yield f"coltree-{m}-{style}", m, style, 161803399+999983*STYLES.index(base)+m
    for ds in ("tic", "mushroom", "nursery", "connect"):
        for order in ("sorted-plain", "shuffle-plain", "shuffle-mixed"):
            style = f"{ds}-{order}"
            yield "coltree-512-"+style, 512, style, 0


@lru_cache(None)
def public():
    out = {}
    for r, p, _ in row_states.problems():
        if p.m != 512 or p.case.endswith("sorted-mixed"):
            continue
        style = p.case.removeprefix("states-").replace("-512-", "-")
        rows = [sum(int(v) << j for j, v in enumerate(p.a[off:off+p.k]))
                for off in range(0, p.m*p.k, p.k)]
        b = array("b", p.b)
        b.extend([0]*(512-len(b)))
        out[style] = rows, b, r["answer"]
    require(len(out) == 12, "public roster")
    return out


def fixture(name, m, style, seed):
    answer = None
    if seed:
        rows, b = sample(m, style, seed)
    else:
        rows, b, answer = public()[style]
    a = array("b", b"".join(BITS[ch] for x in rows for ch in x.to_bytes(16, "little")))
    p = Problem(name, m, 128, 4, a, b)
    raw, ih, ah = row_groups.raw_input(p)
    if answer is not None:
        require(ah == answer, "padding changed answer")
    return raw, p, rows, ih, ah

def mst(p, signed):
    cols = [int.from_bytes(p.a[j::128].tobytes(), "little") for j in range(128)]
    live = {i: (p.m+1, None, False) for i in range(1, 128)}
    parent = 0
    edges, q, total = [], 0, 0
    while live:
        for i in live:
            mismatch = (cols[parent] ^ cols[i]).bit_count()
            reverse = signed and mismatch > p.m-mismatch
            cost = p.m-mismatch if reverse else mismatch
            if cost < live[i][0]:
                live[i] = cost, parent, reverse
        child = min(live, key=lambda i: (live[i][0], i))
        cost, pred, flip = live.pop(child)
        total += cost
        edges.append((pred, child))
        q |= (((q >> pred) & 1) ^ int(flip)) << child
        parent = child
    return edges, q, total


def differences(edges, rows):
    incident = [0]*128
    for j, (a, b) in enumerate(edges):
        incident[a] |= 1 << j
        incident[b] |= 1 << j
    blocks = []
    for i in range(0, 128, 8):
        tab = [0]
        for v in incident[i:i+8]:
            tab += [x ^ v for x in tab]
        blocks.append(tab)
    for x in rows:
        y = 0
        for block, value in zip(blocks, x.to_bytes(16, "little")):
            y ^= block[value]
        yield y


def radius(words, groups=None):
    # A different search order from the guest: highest bit first.
    initial = words[0]
    if groups is None and any((x ^ initial).bit_count() > 6 for x in words):
        return False

    def search(center, fixed, left):
        for x in words:
            bits = x ^ center
            if bits.bit_count() <= 3:
                continue
            differing = []
            while bits and len(differing) < 4:
                j = bits.bit_length()-1
                part = 1 << j if groups is None else groups[j]
                bits &= ~part
                differing.append(part)
            if bits == 0 and len(differing) <= 3:
                continue
            return left > 0 and any(search((center & ~p) | (x & p), fixed | p, left-1)
                                    for p in differing if not fixed & p)
        return True
    return search(initial, 0, 3)


def star(rows, p):
    majorities = 0
    for i, v in enumerate(rows):
        d = (v ^ rows[0]).bit_count()
        if 6 < d < 122:
            return False
        if d > 64:
            majorities |= 1 << (i*8)
    for center in range(128):
        actual = int.from_bytes(p.a[center::128].tobytes(), "little")
        if actual & 1:
            actual ^= ((1 << (p.m*8))-1)//255
        if actual == majorities:
            return radius([x if (x >> center & 1) == 0 else x ^ FULL for x in rows])
    return False


def block_fits(rows):
    normalized = []
    for x in rows:
        d = (x ^ rows[0]).bit_count()
        if 18 < d < 110:
            return False
        normalized.append(x if d <= 18 else x ^ FULL)
    return radius(normalized, [v for v in GROUPS for _ in range(v.bit_count())])


def profile(spec):
    name, m, style, seed = spec
    buf, p, rows, ih, ah = fixture(*spec)
    nnz = list(map(int.bit_count, rows))
    _, panels, slots = row_groups.panels(p)
    unflipped, _, raw = mst(p, False)
    oriented, q, total = mst(p, True)
    path = max(((v ^ (v >> 1)) & (FULL >> 1)).bit_count() for v in rows)
    plain = list(differences(unflipped, rows))
    require(sum(map(int.bit_count, plain)) == raw, "unflipped edge objective")
    words = list(differences(oriented, (x ^ q for x in rows)))
    require(sum(map(int.bit_count, words)) == total <= raw, "signed edge objective")
    span = max(map(int.bit_count, words))
    bounded = 1 if span <= 3 else 2 if radius(words) else 0
    rescue = bounded or 3*int(star(rows, p))
    union = all(w.bit_count() <= 3 or (v ^ q).bit_count() not in range(4, 125)
                for v, w in zip(rows, words))
    routes = {"path2": int(path <= 2), "path3": int(path <= 3), "plain3": int(max(map(int.bit_count, plain)) <= 3),
              "mean2": int(span <= 2), "mean3": int(span <= 3), "bound3": bounded, "go3": rescue,
              "rescue3": rescue, "union3": 4*int(union), "blocks3": 5*int(block_fits(rows))}
    if style == "opposite":
        require(all(x == 64 for x in nnz) and len(set(rows)) == m, "weight-64 family")
        if m == 83456:
            require(raw > 3*m and total <= 3*m and span <= 3, "complete complementary family")
    if style == "rescue":
        require(not bounded and rescue == 3, "rescue control")
    if style == "pairs" and m >= 8128:
        require(not bounded and total > 3*m and union, "pairs control")
    if style in ("blocks", "pairs", "minor"):
        require(routes["blocks3"], "fixed centres not detected")
    return buf, dict(case=name, suite=style, m=m, k=128, n=4, seed=seed,
                     nnz=sum(nnz), minimum=min(nnz), degree=max(nnz), distinct=len(set(rows)),
                     panels=panels, slots=slots, raw_cuts=raw, signed_cuts=total,
                     path_max=path, plain_max=max(map(int.bit_count, plain)), mean_max=span,
                     inputs=ih, answer=ah, **routes)


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    paired = {}
    for spec in roster():
        buf, row = profile(spec)
        factor_inputs.check(buf, row)
        style = row["suite"]
        if style in ("pathmix", "treemix", "blockmix"):
            original = {"pathmix": "path", "treemix": "tree", "blockmix": "blocks"}[style]
            require(row["answer"] == paired[row["m"], original], "changed relabelled output")
        paired[row["m"], style] = row["answer"]
        (row_match.FIXTURES/(row["case"]+".pmm1")).write_bytes(buf)
        print("checked", row["case"], flush=True)
        yield row


def archive(write=False):
    data = row_compact.read(ROOT/"profiles.csv")
    require(len(data) == 48 and len({r["inputs"] for r in data}) == 48, "coltree roster")
    records = {}
    for spec, r in zip(roster(), data, strict=True):
        name = r["case"]
        require(spec == (name, int(r["m"]), r["suite"], int(r["seed"])), "coltree suite")
        if write:
            file = row_match.FIXTURES/(name+".pmm1")
            if not file.is_file():
                file.parent.mkdir(parents=True, exist_ok=True)
                file.write_bytes(fixture(*spec)[0])
            factor_inputs.check(file.read_bytes(), r)
        records[name] = r
    return records


def costs(r):
    m, z, lo, hi, panels, slots = (int(r[k]) for k in ("m", "nnz", "minimum", "degree", "panels", "slots"))
    sparse = 2*z+4*m, 0
    direct = (1+hi*m, 1032 if hi else 0) if hi <= 5 else (z, 0) if lo == hi else sparse
    out = {"dense": (128*m, 512), "ones-or-csr": sparse, "direct": direct,
           "panel-byte": (2*panels+32*((m+31)//32)*slots, 64*panels),
           "lut4": (16*m, 4096), "lut8": (16*m, 32768)}
    for label in NAMES[6:]:
        head = {"union3": 385, "blocks3": 17}.get(label, 257)
        out[label] = (head+int(label[-1])*m, 2064) if int(r[label]) else (1+16*m, 32768)
    return out


def cap(method, r):
    if method.removeprefix("setup-") == "dense":
        return 2048
    m = int(r["m"])
    estimate = 8*m*128+(64 << 10) if method.removeprefix("setup-") in NAMES[:4] else 128*m+(128 << 10)
    return max(1, min(2048, (24 << 20)//estimate))


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "coltree plans")
    for name, r in refs.items():
        expected = costs(r)
        if setup:
            expected = {"setup-"+k: v for k, v in expected.items()}
        require(actual[name] == expected, f"{name} {actual[name]} != {expected}")


class Pack:
    NAMES = tuple("setup-"+m for m in NAMES)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"profiles.csv", generate(), args.check)
        print("verified", len(archive(True)), "column-tree inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-coltree", "row-coltree-pack",
                                                         archive(), PAIRS), args.check)
