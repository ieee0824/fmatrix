"""Two additive triple lookups for the 74,613 sets of six holes.

Reproduce with python3 -B check.py. The lookup decoder uses only HELPER.
RANK, CATALOG and WITNESS are for preparation and verification only.
"""

from itertools import combinations
from math import comb


N = 11
M = (1 << N) - 1
INVALID = 255


def bits(points):
    return sum(1 << x for x in points)


def rotate(x, amount):
    a = amount % N
    return ((x << a) & M) | (x >> (N - a))


def catalog(h):
    reps = sorted({min(rotate(bits(s), a) for a in range(N))
                   for s in combinations(range(N), h)})
    order = [rotate(x, a) for a in range(N) for x in reps]
    assert len(set(order)) == len(order) == comb(N, h)
    return order


CATALOG = {h: catalog(h) for h in range(1, 7)}
RANK = {h: {x: i for i, x in enumerate(xs)} for h, xs in CATALOG.items()}
TYPES = {h: len(xs) // N for h, xs in CATALOG.items()}
assert tuple(TYPES.values()) == (1, 5, 15, 30, 42, 42)


def choose_jobs(h, cap):
    """Assign h-orbits to distinct (triple type, slot) pairs."""
    jobs = CATALOG[h][:TYPES[h]]
    edges = []
    for u in jobs:
        options = {}
        for i, triple in enumerate(CATALOG[3]):
            if triple & u == triple:
                a, t = divmod(i, 15)
                tail = rotate(u ^ triple, -a)
                options.setdefault(t, (a, RANK[h-3][tail]))
        edges.append(options)
    owner = [-1] * (15 * cap)

    def place(job, seen):
        for t in edges[job]:
            for slot in range(t * cap, (t + 1) * cap):
                if slot in seen:
                    continue
                seen.add(slot)
                if owner[slot] < 0 or place(owner[slot], seen):
                    owner[slot] = job
                    return True
        return False

    for job in range(len(jobs)):
        assert place(job, set())
    assigned, by_type = {}, [[INVALID] * cap for _ in range(15)]
    for number, job in enumerate(owner):
        if job >= 0:
            t, slot = divmod(number, cap)
            a, tail = edges[job][t]
            by_type[t][slot] = tail
            assert job not in assigned
            assigned[job] = (t, slot, a)
            assert rotate(CATALOG[3][t] | CATALOG[h-3][tail], a) == jobs[job]
    assert len(assigned) == len(jobs)
    return assigned, by_type


WITNESS = {}
entries = [[] for _ in range(15)]
for h, cap in ((4, 2), (5, 3), (6, 3)):
    WITNESS[h], part = choose_jobs(h, cap)
    for dest, src in zip(entries, part):
        dest.extend(src)
HELPER = bytes(x for row in entries for x in row)
assert len(HELPER) == 120 and HELPER.count(INVALID) == 6


def same(side, index):
    return 2 * index + side


def mixed(single_side, single, pair_index):
    return 330 + 2 * (55 * single + pair_index) + single_side


def table_order():
    items = [0] * 1540
    for side in (0, 1):
        for index, x in enumerate(CATALOG[3]):
            items[same(side, index)] = x << (N * side)
        for i in range(N):
            for j, pair in enumerate(CATALOG[2]):
                items[mixed(side, i, j)] = (1 << (i + N * side)) | (pair << (N * (1-side)))
    assert len(set(items)) == len(items) == comb(22, 3)
    assert all(x.bit_count() == 3 for x in items)
    return items


TABLE = table_order()


def encode(x):
    halves = (x & M, x >> N)
    counts = tuple(a.bit_count() for a in halves)
    assert sum(counts) == 6
    if counts[0] == 3:
        ii = [RANK[3][u] for u in halves]
        side = (ii[0] + ii[1]) & 1
        shift, t = divmod(ii[side], 15)
        v = 168 + (ii[side ^ 1] >> 1)
    else:
        side = int(counts[1] > 3)
        h = counts[side]
        u, small = halves[side], halves[side ^ 1]
        a, job = divmod(RANK[h][u], TYPES[h])
        t, slot, root = WITNESS[h][job]
        shift = (root + a) % 11
        if h == 4:
            v = 55 * slot + RANK[2][small]
        elif h == 5:
            v = 112 + 16 * slot + RANK[1][small]
        else:
            v = 160 + slot
    return ((shift << 5) | (t << 1) | side) | (v << 9)


def decode(word):
    """Return two physical indices, or None for unused bit patterns."""
    if not 0 <= word < 1 << 17:
        return None
    side = word & 1
    t = (word >> 1) & 15
    shift = (word >> 5) & 15
    if t >= 15 or shift >= 11:
        return None
    v = word >> 9
    i = 15 * shift + t
    s = same(side, i)
    if v >= 168:
        j = 2 * (v - 168) + ((i ^ side) & 1)
        return (s, same(side ^ 1, j)) if j < 165 else None
    if v < 110:
        k = int(v >= 55)
        pair = v - 55 * k
        atom = HELPER[8*t+k] + shift
        if atom >= 11:
            atom -= 11
        return s, mixed(side, atom, pair)
    if 112 <= v < 160 and (v & 15) < 11:
        slot = (v >> 4) - 7
        pair = HELPER[8*t+2+slot]
        if pair == INVALID:
            return None
        pair += 5 * shift
        if pair >= 55:
            pair -= 55
        return s, mixed(side ^ 1, v & 15, pair)
    if 160 <= v < 163:
        other = HELPER[8*t+5+v-160]
        if other == INVALID:
            return None
        other += 15 * shift
        if other >= 165:
            other -= 165
        return s, same(side, other)
    return None


def verify():
    used_first, used_second = set(), set()
    used_kind = {h: set() for h in range(3, 7)}
    accepted = set()
    histogram = [0] * 7
    for code in range(1 << 17):
        decoded = decode(code)
        if decoded is None:
            continue
        i, j = decoded
        assert 0 <= i < 330 and 0 <= j < 1540
        assert TABLE[i] & TABLE[j] == 0
        x = TABLE[i] | TABLE[j]
        assert x not in accepted and encode(x) == code
        accepted.add(x)
        used_first.add(i)
        used_second.add(j)
        h = max((x & M).bit_count(), (x >> N).bit_count())
        histogram[h] += 1
        used_kind[h].add(j)
    assert len(accepted) == 74613
    assert histogram[3:] == [27225, 36300, 10164, 924]
    assert used_first == set(range(330))
    assert used_kind[3] == set(range(330))
    assert used_kind[4] == set(range(330, 1540))
    assert used_second == set(range(1540))
    for row in combinations(range(22), 6):
        x = bits(row)
        i, j = decode(encode(x))
        assert (TABLE[i] | TABLE[j]) == x
    print("types", TYPES, "valid", len(accepted), "unused", (1 << 17) - len(accepted))
    print("rows", histogram[3:], "S", len(used_first), "T", len(used_second),
          "T by h", {h: len(js) for h, js in used_kind.items()})
    print("helper", len(HELPER), "bytes, right", 6 * len(used_first | used_second), "bytes")
    for i, row in enumerate(entries):
        print("type", i, "mask", list(chosen(CATALOG[3][i])), "helper", row)
    for code in ((168 << 9), (0 << 9), (55 << 9) | (10 << 5) | 1):
        i, j = decode(code)
        print("example", format(code, "017b"), "indices", i, j, "sets",
              list(chosen(TABLE[i])), list(chosen(TABLE[j])))


def chosen(word):
    return [i for i in range(22) if word >> i & 1]


if __name__ == "__main__":
    verify()
