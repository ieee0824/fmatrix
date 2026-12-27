"""Independent cut-pair dictionary and exact checks on frozen column-tree fixtures.

Run from any directory. Inputs are read-only and no result files are written.
The one-byte mode tag (a caller's choice) is excluded from the payload digest.
"""

from argparse import ArgumentParser
from csv import DictReader
from hashlib import sha256
from heapq import heappop, heappush
from itertools import combinations
from pathlib import Path
from struct import unpack, unpack_from
import sys

ROOT = Path(__file__).resolve().parents[5]
FIXTURES = ROOT / "build/row-groups-inputs"
PROFILES = ROOT / "results/row-order/categorical/coltree/profiles.csv"
sys.path.insert(0, str(ROOT / "tools"))


def source(ref, regenerate=False):
    path = FIXTURES / (ref["case"] + ".pmm1")
    if not regenerate and path.is_file():
        raw = path.read_bytes()
    else:
        import row_coltree
        raw, *_ = row_coltree.fixture(ref["case"], int(ref["m"]), ref["suite"], int(ref["seed"]))
    assert unpack_from("<3I", raw) == (0x314d4d50, len(raw), 1)
    assert unpack_from("<4I", raw, 32) == (len(raw) - 32, 512, 128, 4)
    a, b, out = raw[64:65600], raw[65600:66112], raw[66112:]
    assert sha256(a + b).hexdigest() == ref["inputs"]
    assert sha256(out).hexdigest() == ref["answer"]
    cols = [int.from_bytes(a[i::128], "little") for i in range(128)]
    todo = {i: (513, 0, 0) for i in range(1, 128)}
    tree = [(0, 0, 0)]
    while todo:
        u, _, q = tree[-1]
        for v in todo:
            d = (cols[u] ^ cols[v]).bit_count()
            cost = min(d, 512 - d)
            if cost < todo[v][0]:
                todo[v] = (cost, len(tree) - 1, q ^ int(d > 256))
        v = min(todo, key=lambda v: (todo[v][0], v))
        _, parent, q = todo.pop(v)
        tree.append((v, parent, q))
    keys = []
    for off in range(0, len(a), 128):
        y = [a[off + v] ^ q for v, _, q in tree]
        cuts = tuple(i + 128 * y[p] for i, (_, p, _) in enumerate(tree) if y[i] != y[p])
        keys.append((y[0], cuts))
    lengths = [len(x) for h, x in keys]
    assert (sum(lengths), max(lengths)) == (int(ref["signed_cuts"]), int(ref["mean_max"]))
    return tree, keys, unpack("<512b", b), unpack("<2048i", out)


def plan(keys, relative=False, recursive=True, floor=None, limit=None, width=0):
    """Logical IDs never repeat. Only physical byte IDs are recycled."""
    if floor is None:
        floor = 1 if width else 4
    if limit is None:
        limit = 512 if width else 255
    assert 1 <= floor and 0 <= limit <= (512 if width else 255)
    occ = [0] * 256
    active = 0
    lengths = []
    for i, (h, items) in enumerate(keys):
        if len(items) > width:
            active |= 1 << i
        lengths.append(len(items))
        for x in items:
            occ[x ^ (128 * h * relative)] |= 1 << i
    spare = {i for i, rows in enumerate(occ) if not rows}
    if width:
        spare -= {0, 128}
    cap = len(spare)
    slot = list(range(256))
    heap = []

    def offer(a, b):
        hits = occ[a] & occ[b]
        g = hits.bit_count()
        owed = (hits & active).bit_count()
        if g >= floor and owed:
            heappush(heap, (-owed, -g, a, b))

    for a, b in combinations(range(256), 2):
        offer(a, b)
    script = []
    while heap and active and len(script) < limit:
        owed, neg, a, b = heappop(heap)
        hits = occ[a] & occ[b]
        bad = hits & active
        g = hits.bit_count()
        if g < floor or not bad:
            continue
        if g != -neg or bad.bit_count() != -owed:
            # Lazy upper bounds stay valid because old occurrence sets only shrink.
            offer(a, b)
            continue
        if not recursive and len(script) == cap:
            break
        if not spare and hits not in (occ[a], occ[b]):
            break
        occ[a] ^= hits
        occ[b] ^= hits
        if recursive:
            for x in (a, b):
                if not occ[x]:
                    spare.add(slot[x])
        k = len(occ)
        dest = min(spare)
        spare.remove(dest)
        slot.append(dest)
        script.append((dest, slot[a], slot[b]))
        occ.append(hits)
        if width:
            while bad:
                bit = bad & -bad
                r = bit.bit_length() - 1
                lengths[r] -= 1
                if lengths[r] == width:
                    active ^= bit
                bad ^= bit
        if recursive and active:
            for j in range(k):
                offer(j, k)
    data = [[] for _ in keys]
    for i, bits in enumerate(occ):
        while bits:
            bit = bits & -bits
            data[bit.bit_length() - 1].append(slot[i])
            bits ^= bit
    return relative, cap, script, data


def payload(src, ans, width=0):
    tree, keys, _, _ = src
    _, _, script, data = ans
    image = bytearray(v + 128 * q for v, _, q in tree)
    image.extend(parent for _, parent, _ in tree)
    image.extend(len(script).to_bytes(2 if width else 1, "little"))
    for triple in script:
        image.extend(triple)
    for (h, _), items in zip(keys, data, strict=True):
        if width:
            assert len(items) <= width, "uncovered fixed-width row"
            row = sorted(items + [0] * (width - len(items)), reverse=not h)
            if h and not items:
                row[-1] = 128
            image.extend(row)
        else:
            image.append(128 * h + len(items))
            image.extend(items)
    return image


def check(src, ans, width=0):
    tree, keys, b, out = src
    relative, _, script, data = ans
    image = payload(src, ans, width)
    offset = 256 + (2 if width else 1)
    assert int.from_bytes(image[256:offset], "little") == len(script)
    assert [(image[i] & 127, image[128+i], image[i] >> 7) for i in range(128)] == tree
    assert [tuple(image[i:i+3]) for i in range(offset, offset + 3*len(script), 3)] == script
    offset += 3 * len(script)
    decoded = []
    for (h, _), items in zip(keys, data, strict=True):
        if width:
            row = image[offset:offset+width]
            offset += width
            assert int(row[0] < row[-1]) == h
            assert sorted(j for j in row if j not in (0, 128)) == sorted(items)
        else:
            n = image[offset] & 127
            assert image[offset] >> 7 == h
            offset += 1
            row = image[offset:offset+n]
            offset += n
            assert list(row) == items
        decoded.append(row)
    assert offset == len(image)
    # Validate the exact signed occurrence set, including after in-place overwrites.
    labels = [1 << j for j in range(256)]
    labels[0] = labels[128] = 0
    for dst, x, y in script:
        assert labels[x] and labels[y] and not labels[x] & labels[y]
        labels[dst] = labels[x] | labels[y]
    for (h, items), row in zip(keys, data, strict=True):
        used = 0
        for j in row:
            assert labels[j] and not used & labels[j]
            used |= labels[j]
        assert used == sum(1 << (x ^ (128 * h * relative)) for x in items)
    # Check signed 16-bit lane addition and the final signed 32-bit reference.
    for t in range(4):
        w = [0] * 256
        for i, (v, _, q) in enumerate(tree):
            w[i] = b[4 * v + t] * (1 - 2 * q)
        for i in range(127, 0, -1):
            w[tree[i][1]] += w[i]
            w[128 + i] = -w[i]
        k0 = sum(b[4 * v + t] for v, _, q in tree if q)
        base = [k0, k0 + w[0]]
        w[0] = 0
        for dst, x, y in script:
            w[dst] = (w[x] + w[y]) & 65535
        for r, (row, (h, _)) in enumerate(zip(decoded, keys, strict=True)):
            value = base[h] + (1 - 2 * relative * h) * sum(w[j] for j in row)
            assert (value + 32768) % 65536 - 32768 == out[4 * r + t]


def edge_cases():
    # A path with five initial cuts. The three positive terms overlap and
    # their sum on the first lane is -48000, though the final sum is in range.
    tree = [(i, max(i-1, 0), 0) for i in range(128)]
    keys = [(0, ()), (1, ()), (0, (127,)), (1, (255,)),
            (0, (1, 130, 3, 132, 5)), (1, (129, 2, 131, 4, 133))]
    b = (-128, 127, -1, 1)
    out = tuple(x * n for n in (0, 128, 1, 127, 125, 3) for x in b)
    src = tree, keys, b * 128, out
    rules = [(1, 1, 3), (1, 1, 5), (130, 130, 132),
             (129, 129, 131), (129, 129, 133), (2, 2, 4)]
    rows = [[], [], [127], [255], [1, 130], [129, 2]]
    for width in (0, 2, 3):
        check(src, (False, 0, rules, rows), width)
        check(src, plan(keys, width=width), width)


def main():
    args = ArgumentParser()
    args.add_argument("--limit", type=int)
    args.add_argument("--floor", type=int)
    args.add_argument("--width", type=int, choices=(0, 2, 3, 4), default=0)
    args.add_argument("--relative", action="store_true")
    args.add_argument("--static", action="store_true")
    args.add_argument("--regenerate", action="store_true")
    args.add_argument("--case", default="")
    opts = args.parse_args()
    edge_cases()
    with PROFILES.open() as fp:
        refs = [r for r in DictReader(fp) if r["m"] == "512" and opts.case in r["case"]]
    assert refs
    print("case,base,free,rules,reads,peak,left,payload_sha256")
    for ref in refs:
        src = source(ref, opts.regenerate)
        ans = plan(src[1], opts.relative, not opts.static, opts.floor, opts.limit, opts.width)
        check(src, ans, opts.width)
        image = payload(src, ans, opts.width)
        _, free, script, data = ans
        lengths = list(map(len, data))
        written = len(data) * opts.width if opts.width else len(data) + sum(lengths)
        assert len(image) == 257 + bool(opts.width) + 3 * len(script) + written
        reads = len(data) * opts.width if opts.width else sum(lengths)
        print(ref["suite"], ref["signed_cuts"], free, len(script), reads,
              max(lengths), len(image) + 1, sha256(image).hexdigest(), sep=",")


if __name__ == "__main__":
    main()
