"""Check the two-table bounds in docs/RELAXED_PREFIX.md, without a device."""

from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from dataclasses import dataclass
from functools import reduce
from hashlib import sha256
from operator import and_
from pathlib import Path
from random import Random
from struct import unpack_from


ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ROOT / "build" / "row-groups-inputs"
MANIFEST = ROOT / "results" / "row-order" / "tags" / "cases.csv"
E = 1 << 20


def require(ok, why):
    if not ok:
        raise AssertionError(why)


def bits(x):
    while x:
        bit = x & -x
        yield bit.bit_length() - 1
        x ^= bit


@dataclass
class Instance:
    g: int
    n: int
    origins: list
    masks: dict
    carrier: list
    order: list
    columns: list
    rhs: bytes


def generate(g, n):
    """Logical coordinates before the row and column shuffles."""
    rng = Random(202612282300 + 1000 * g + n)
    tails = [rng.getrandbits(43) for _ in range(g)]
    columns = list(range(8, 128))
    rng.shuffle(columns)
    columns = list(range(8)) + columns
    r = n // 2
    origins, masks = [], {}
    carriers = [i | (tail << 8) for i, tail in enumerate(tails)]
    for i in range(g):
        head = i | (tails[i] << 21) | (E if i == 1 else 0)
        if i < g // 2:
            head |= 1 << (16 + (i + 1) % 4)
        for d in range(r):
            if i < g // 2:
                z = i % 4 + 4 * ((i // 4 * r + d) % 32)
            else:
                z = ((i - g // 2) * r + d) % 128
            for y in (z, 255 - z):
                x = head | (y << 8) | (1 << (16 + z % 4))
                require((x & 255) | ((x >> 21) << 8) == carriers[i], "carrier")
                origins.append((i, y))
                masks[i, y] = x
    require(len(masks) == len(set(masks.values())) == g * n, "distinct rows")
    require(all((i, 255 - y) in masks for i, y in origins), "complement")
    require(Counter(y for _, y in origins) == Counter({y: g * n // 256 for y in range(256)}),
            "owner frequency")
    order = list(range(len(origins)))
    rng.shuffle(order)
    rhs = bytes([128, 127] + [rng.randrange(-128, 128) & 255 for _ in range(510)])
    return Instance(g, n, origins, masks, carriers, order, columns, rhs)


def words(case, flip):
    out = case.masks.copy()
    if flip:
        target = (case.g // 2, 0)
        require(not out[target] & E and not out[0, 0] & E, "intervention")
        out[target] |= E
    return out


def check_input(case, masks, flip, manifest, mandatory):
    """Compare generated logical rows against the actual binary input, when present."""
    kind = "flip" if flip else "boundary"
    name = f"tags-g{case.g}-n{case.n}-{kind}"
    path = FIXTURES / (name + ".pmm1")
    m = len(case.origins)
    data = None
    if mandatory or path.exists():
        data = path.read_bytes()
        require(len(data) == 64 + 144 * m + 512, ("file size", path))
        require(data[:4] == b"PMM1" and unpack_from("<I", data, 4)[0] == len(data), "frame")
        require(unpack_from("<III", data, 36) == (m, 128, 4), "shape")
    digest = sha256()
    for k, j in enumerate(case.order):
        physical = bytearray(128)
        for bit in bits(masks[case.origins[j]]):
            physical[case.columns[bit]] = 1
        digest.update(physical)
        if data is not None:
            start = 64 + 128 * k
            require(data[start:start+128] == physical, ("row mismatch", path, k))
    digest.update(case.rhs)
    require(digest.hexdigest() == manifest[name], ("input digest", name))
    if data is None:
        return 0
    start = 64 + 128 * m
    require(data[start:start+512] == case.rhs, ("right matrix", path))
    return 1


def construct(case, masks, flip, *, split=False, extra_left=False):
    """Construct and check both masks at every actual lookup."""
    r = case.n // 2
    left_by, right_by = {}, {}
    for i, y in case.origins:
        z = min(y, 255 - y)
        color = 1 << (16 + z % 4)
        if not split:
            right = (y << 8) | color
        elif i < case.g // 2:
            right = (y & (4 * (r - 1))) << 8
        else:
            right = ((y & (r - 1)) << 8) | color
        special = flip and (i, y) == (case.g // 2, 0)
        if special and not extra_left:
            right |= E
        x = masks[i, y]
        left = x ^ right
        key = (i, (y >= 128) if split else False, special and extra_left)
        require(left_by.setdefault(key, left) == left, "one prototype per class")
        right_by.setdefault(right, len(right_by))
        require(not (left & right) and left + right == x, "disjoint masks")
    require(len(set(left_by.values())) == len(left_by), "different prototypes")
    actual = len(left_by), len(right_by)
    expected = ((2 if split else 1) * case.g + int(extra_left and flip),
                (3 * r if split else 256) + int(flip and not extra_left))
    require(actual == expected, ("construction sizes", actual, expected))
    return actual


def one_change(case):
    """After omitting a single row, complementary tags still join every old pair."""
    incidence = [set() for _ in range(256)]
    for i, y in case.origins:
        incidence[y].add(i)
    edges = [set() for _ in range(case.g)]
    for y, owners in enumerate(incidence):
        require(len(owners) >= 2 and owners == incidence[255 - y], "robust adjacency")
        for i in owners:
            edges[i].update(owners)
    unseen = set(range(case.g))
    margin = 51
    while unseen:
        root = unseen.pop()
        component = {root}
        todo = [root]
        while todo:
            i = todo.pop()
            for j in edges[i] & unseen:
                component.add(j)
                unseen.remove(j)
                todo.append(j)
        common = reduce(and_, (case.carrier[i] for i in component))
        for i in component:
            forced = case.carrier[i] & ~common
            margin = min(margin, min((forced & ~other).bit_count()
                                     for j, other in enumerate(case.carrier) if i != j))
    require(margin > 0, "a retained prototype could be shared")
    return margin


def seeds(carriers):
    """Enumerate Q(H_i minus H_j) of cardinality at least three."""
    possible = [sum(1 << i for i, x in enumerate(carriers) if (x >> k) & 1)
                for k in range(51)]
    full = (1 << len(carriers)) - 1
    result = [[] for _ in carriers]
    for i, x in enumerate(carriers):
        for j, other in enumerate(carriers):
            if i == j:
                continue
            diff = x & ~other
            require(diff, "incomparable carrier fields")
            owners = full
            for k in bits(diff):
                owners &= possible[k]
                if owners.bit_count() < 3:
                    break
            if owners.bit_count() >= 3:
                result[i].append((j, owners))
    return result


def check_charges(case):
    """Certificate for every possible shared word, not a search over dictionary pairs."""
    n = case.n
    require(case.g == 256, "charge proof needs 256 owners")
    neighbors = [0] * 256
    for i, y in case.origins:
        neighbors[y] |= 1 << i
    require(all(v.bit_count() == n for v in neighbors), "regularity")
    distinct = set(neighbors)
    choices = seeds(case.carrier)
    singles, pairs = Counter(), Counter()
    out1, out2 = {}, {}
    for i, row in enumerate(choices):
        for j, q in row:
            other = q ^ (1 << i)
            cap = max((other & v).bit_count() for v in distinct)
            singles[cap] += 1
            if 8 * cap > 5 * n:
                out1[i, j] = cap
            # For two distinct active owners i and k, both seeds have
            # to contain both owners. Order the owners, not the witnesses.
            for k in bits(q & ~((1 << (i + 1)) - 1)):
                active = (1 << i) | (1 << k)
                for l, r in choices[k]:
                    both = q & r
                    if both & active != active or both.bit_count() < 3:
                        continue
                    remaining = both ^ active
                    cap = max((remaining & v).bit_count() for v in distinct)
                    pairs[cap] += 1
                    if 4 * cap > n:
                        out2[i, k, j, l] = cap
                    # If a third owner is active, its seed contains i,k too.
                    for t in bits(remaining):
                        require(not any(z & active == active for _, z in choices[t]),
                                ("three active owners", i, k, t))

    if n == 8:
        require(out1 == {(165, 169): 8}, out1)
        require(out2 == {(6, 30, 157, 185): 3, (150, 214, 201, 117): 3}, out2)
        exceptional = dict(choices[165])[169] ^ (1 << 165)
        possible = {}
        for z, owners in enumerate(neighbors):
            cap = (owners & exceptional).bit_count()
            rows = [y for i, y in case.origins if i == 165 and y & z == z]
            if cap > 5 and rows:
                possible[z] = cap, sorted(rows)
        require(possible == {170: (6, [234, 235])}, possible)
    else:
        require(not out1 and not out2, (out1, out2))
    return sum(singles.values()), max(singles), sum(pairs.values()), max(pairs)


def check(mandatory):
    checked = 0
    with MANIFEST.open(encoding="utf-8", newline="") as file:
        manifest = {row["case"]: row["inputs"] for row in DictReader(file)}
    for g in (64, 256):
        for n in (8, 32, 64):
            case = generate(g, n)
            for flip in (False, True):
                rows = words(case, flip)
                checked += check_input(case, rows, flip, manifest, mandatory)
                normal = construct(case, rows, flip)
                extra = construct(case, rows, flip, extra_left=True)
                if g == 64:
                    small = construct(case, rows, flip, split=True)
            margin = one_change(case)
            info = (f"split {small}" if g == 64
                    else f"certificate {check_charges(case)}")
            print(f"g={g} n={n} margin={margin} flip {normal} or {extra}, {info}")
    print(f"checked 12 input digests and {checked}/12 local PMM1 inputs (A and B)")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.add_argument("--require-fixtures", action="store_true",
                        help="fail if any of the 12 local PMM1 inputs are missing")
    check(parser.parse_args().require_fixtures)
