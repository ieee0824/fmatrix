"""Round-trip BAG destinations using each group's existing high halfword."""

import argparse
from array import array
from collections import Counter, defaultdict
import csv
from hashlib import sha256
from itertools import product
from pathlib import Path
import re
from statistics import median
from struct import pack, pack_into, unpack_from


ROOT = Path(__file__).resolve().parents[1]
NZ = re.compile(rb"[^\x00]")
INLINE, RANK, LINE, STRIDE, GAPS, MASK, RAW = 0, 2, 3, 4, 5, 6, 7
NAMES = ("inline", "", "rank", "line", "stride", "gaps", "mask", "raw")
LIMIT, ESCAPE, ABSENT = 65536, 8191, 65535


def choose(ids, rank):
    """Pick the shortest payload in halfwords. Includes a long-count escape."""
    f, lo, hi = len(ids), ids[0], ids[-1]
    if f == 1 and lo < 16384:
        return INLINE, 0
    ext = int(f > ESCAPE)
    if hi - lo == f - 1:
        return (RANK, ext) if lo == rank else (LINE, 1 + ext)
    step = ids[1] - lo
    if f > 2 and all(v == lo + j * step for j, v in enumerate(ids)):
        return STRIDE, 2 + ext
    size, mode = f, RAW
    if 1 + f // 2 < size and all(ids[j] - ids[j-1] <= 256 for j in range(1, f)):
        size, mode = 1 + f // 2, GAPS
    words = 1 + (hi - lo + 15) // 16
    if words < size:
        size, mode = words, MASK
    return mode, size + ext


def emit(ids, rank, data):
    f, lo = len(ids), ids[0]
    old = len(data)
    mode, words = choose(ids, rank)
    if mode == INLINE:
        return lo, mode
    descriptor = (mode << 13) | min(f - 1, ESCAPE)
    assert descriptor != ABSENT
    if f > ESCAPE:
        data.extend(pack("<H", f - 1))
    if mode == RAW:
        data.extend(pack(f"<{f}H", *ids))
    elif mode != RANK:
        data.extend(pack("<H", lo))
        if mode == STRIDE:
            data.extend(pack("<H", ids[1] - lo))
        elif mode == GAPS:
            data.extend(ids[j] - ids[j-1] - 1 for j in range(1, f))
            if len(data) & 1:
                data.append(0)
        elif mode == MASK:
            start = len(data)
            data.extend(bytes(2 * ((ids[-1] - lo + 15) // 16)))
            for j in range(1, f):
                bit = ids[j] - lo - 1
                data[start + bit // 8] |= 1 << (bit % 8)
    assert len(data) - old == 2 * words <= 2 * f
    return descriptor, mode


def encode(groups):
    """Input is (symbol count, increasing IDs), empty rows first if present."""
    header, data = bytearray(4), bytearray()
    rank, blank = 0, ABSENT
    modes = Counter()
    for n, ids in groups:
        assert ids and all(x < y for x, y in zip(ids, ids[1:]))
        desc, mode = emit(ids, rank, data)
        if n:
            header.extend(pack("<HH", n - 1, desc))
        else:
            assert rank == 0
            blank = desc
        rank += len(ids)
        modes[NAMES[mode]] += len(ids)
    pack_into("<HH", header, 0, rank - 1, blank)
    return bytes(header), bytes(data), modes


def decode(header, data):
    """Yield (nonempty group number or -1, symbol count, destination) in order."""
    m0, blank = unpack_from("<HH", header)
    assert len(header) % 4 == len(data) % 2 == 0
    at = rank = 0
    for g in range(-1, len(header) // 4 - 1):
        if g == -1:
            if blank == ABSENT:
                continue
            n, desc = 0, blank
        else:
            n0, desc = unpack_from("<HH", header, 4 * (g + 1))
            n = n0 + 1
        if desc < 16384:
            yield g, n, desc
            rank += 1
            continue
        mode, f = desc >> 13, 1 + (desc & ESCAPE)
        if f > ESCAPE:
            f = 1 + unpack_from("<H", data, at)[0]
            at += 2
        if mode == RAW:
            for _ in range(f):
                yield g, n, unpack_from("<H", data, at)[0]
                at += 2
        elif mode == RANK:
            for r in range(rank, rank + f):
                yield g, n, r
        else:
            lo = unpack_from("<H", data, at)[0]
            at += 2
            if mode in (LINE, STRIDE):
                step = 1
                if mode == STRIDE:
                    step = unpack_from("<H", data, at)[0]
                    at += 2
                for j in range(f):
                    yield g, n, lo + j * step
            elif mode == GAPS:
                yield g, n, lo
                for j in range(f - 1):
                    lo += 1 + data[at + j]
                    yield g, n, lo
                at += 2 * (f // 2)
            else:
                assert mode == MASK
                yield g, n, lo
                base, left = lo + 1, f - 1
                while left:
                    bits = unpack_from("<H", data, at)[0]
                    at += 2
                    while bits:
                        yield g, n, base + (bits & -bits).bit_length() - 1
                        bits &= bits - 1
                        left -= 1
                    base += 16
        rank += f
    assert at == len(data) and rank == m0 + 1


def groups_for(a, m, k):
    """Stable LSD grouping, visiting each digit's bins in encounter order."""
    by_size = defaultdict(dict)
    for i in range(m):
        word = bytes(sorted(a[i*k:(i+1)*k].replace(b"\0", b"")))
        by_size[len(word)].setdefault(word, []).append(i)
    for n, groups in sorted(by_size.items()):
        # Identical words always enter the same bin. Keep their IDs together
        # and use just the first occurrence to determine bin order.
        order = list(groups)
        if len(order) > 1:
            for j in range(n - 1, -1, -1):
                bins = defaultdict(list)
                for word in order:
                    bins[word[j]].append(word)
                order = [key for block in bins.values() for key in block]
        for word in order:
            yield word, groups[word]


def verify_order(groups):
    """Repeat the Go radix passes on individual rows, including duplicates."""
    by_degree = defaultdict(list)
    for word, ids in groups:
        by_degree[len(word)].extend((i, word) for i in ids)
    original = []
    for n, pairs in sorted(by_degree.items()):
        pairs.sort()
        if any(w != pairs[0][1] for _, w in pairs):
            for j in range(n - 1, -1, -1):
                rank = {}
                for _, word in pairs:
                    rank.setdefault(word[j], len(rank))
                pairs.sort(key=lambda pair: rank[pair[1][j]])
        original.extend(i for i, _ in pairs)
    assert original == [i for _, ids in groups for i in ids]


def verify_ids(groups, header, data):
    actual = iter(decode(header, data))
    g, m = -1, 0
    for n, ids in groups:
        if n:
            g += 1
        for r in ids:
            assert next(actual) == (g, n, r)
            m += 1
    assert next(actual, None) is None
    assert sorted(r for _, ids in groups for r in ids) == list(range(m))
    assert len(header) == 4 + 4 * (g + 1)


def bag_product(a, b, m, k):
    groups = list(groups_for(a, m, k))
    verify_order(groups)
    lengths = [(len(word), ids) for word, ids in groups]
    header, data, modes = encode(lengths)
    verify_ids(lengths, header, data)
    # Build the unmodified BAG positions and coefficient streams before
    # reading a single destination. Only the new decoder routes the output.
    pos = array("H")
    coeff = b"".join(word for word, _ in groups)
    for word, ids in groups:
        if word:
            for i in ids:
                row = a[i*k:(i+1)*k]
                pos.extend(sorted((x.start() for x in NZ.finditer(row)), key=row.__getitem__))
    out = bytearray(16 * m)
    p = end = 0
    prev = -1
    word = b""
    for g, n, dest in decode(header, data):
        if g != prev:
            word = coeff[end:end+n]
            end += n
            prev = g
        s0 = s1 = s2 = s3 = 0
        for v in word:
            col = pos[p]
            assert a[dest*k + col] == v
            p += 1
            j = 4 * col
            if v >= 128:
                v -= 256
            s0 += v * b[j]
            s1 += v * b[j+1]
            s2 += v * b[j+2]
            s3 += v * b[j+3]
        pack_into("<4i", out, 16 * dest, s0, s1, s2, s3)
    assert p == len(pos) and end == len(coeff)
    runs = [(sum((x+255)//256 for x in Counter(w).values()), ids) for w, ids in groups]
    other, same, _ = encode(runs)
    assert other[2::4] == header[2::4] and other[3::4] == header[3::4] and same == data
    verify_ids(runs, other, same)
    return out, dict(
        groups=len(header)//4-1, blank=len(groups[0][1]) if not groups[0][0] else 0,
        words=len(coeff), runs=2*sum(n for n, _ in runs), positions=len(pos),
        row_B=4+len(data), modes=modes)


def oracle(ids, rank):
    """Try all eligible payload sizes independently, in bytes."""
    n = len(ids)
    sizes = [2*n]
    if n == 1 and ids[0] < 16384:
        sizes.append(0)
    if all(x == rank + i for i, x in enumerate(ids)):
        sizes.append(0)
    diffs = [b-a for a, b in zip(ids, ids[1:])]
    if all(d == 1 for d in diffs):
        sizes.append(2)
    if len(set(diffs)) == 1:
        sizes.append(4)
    if all(1 <= d <= 256 for d in diffs):
        sizes.append(2 + len(diffs) + len(diffs) % 2)
    sizes.append(2 + 2 * ((ids[-1] - ids[0] + 15) // 16))
    return min(sizes) + 2 * (n >= 8192)


def test_groups(groups):
    header, data, modes = encode(groups)
    verify_ids(groups, header, data)
    rank = cost = 0
    for _, ids in groups:
        cost += oracle(ids, rank)
        rank += len(ids)
    assert cost == len(data)
    return modes


def selftest():
    cases, modes = 0, Counter()
    for m in range(1, 8):
        for labels in product(range(4), repeat=m):
            groups = []
            for label, width in enumerate((0, 1, 257, LIMIT)):
                ids = [i for i, x in enumerate(labels) if x == label]
                if ids:
                    groups.append((width, ids))
            modes.update(test_groups(groups))
            cases += 1
    for m in (8191, 8192, 8193, 65535, LIMIT):
        modes.update(test_groups([(LIMIT, list(range(m)))]))
        modes.update(test_groups([(0, list(range(m)))]))
    for ids in ([0, 1, 257, 260], [0, 2, 5, 6, 10, 14], [0, 257, 515, 799],
                [0, 3, 6, 9], [65535], [16383], [16384], list(range(1, LIMIT, 2))):
        picked = set(ids)
        rest = [i for i in range(ids[-1]+1) if i not in picked]
        modes.update(test_groups([(1, ids), (2, rest)]))
    assert set(modes) == set(NAMES) - {""}
    # Pairs with no compression, even at the maximum row count.
    pairs = [(3, [i, i+32768]) for i in range(32768)]
    assert test_groups(pairs) == {"raw": LIMIT}
    # Two long, interleaved groups put consecutive results 32 bytes apart.
    out, info = bag_product(b"\x01\x02" * 32768, memoryview(b"\x80\x7f\x00\x01").cast("b"), LIMIT, 1)
    assert info["row_B"] == 16 and info["modes"] == {"stride": LIMIT}
    assert out == pack("<8i", -128, 127, 0, 1, -256, 254, 0, 2) * 32768
    b = memoryview(bytes([128, 127, 255, 0, 7, 1, 3, 251, 77, 17, 9, 23])).cast("b")
    for values in product((0, 1, 128), repeat=9):
        a = bytes(values)
        out, _ = bag_product(a, b, 3, 3)
        src = memoryview(a).cast("b")
        want = [sum(src[3*i+j] * b[4*j+d] for j in range(3)) for i in range(3) for d in range(4)]
        assert out == pack("<12i", *want)
    print("group assignments", cases, "ternary products", 3**9, "all modes checked")


def corpus():
    with (ROOT/"results/chain-bag/controls.csv").open() as f:
        controls = list(csv.DictReader(f))
    assert len(controls) == len({r["case"] for r in controls}) == 50
    report, totals = [], Counter()
    run_totals = []
    for r in controls:
        name = r["case"]
        raw = (ROOT/"build/factor-inputs"/(name+".pmm1")).read_bytes()
        m, k, n = unpack_from("<III", raw, 36)
        assert (m, k, n) == (int(r["m"]), int(r["k"]), 4)
        a = raw[64:64+m*k]
        off = 64 + ((m*k+31) & ~31)
        b = raw[off:off+4*k]
        off += (4*k+31) & ~31
        answer = raw[off:off+16*m]
        assert sha256(a + b).hexdigest() == r["inputs"]
        assert sha256(answer).hexdigest() == r["answer"]
        out, result = bag_product(a, memoryview(b).cast("b"), m, k)
        assert out == answer
        for field, col in (("groups", "canonical"), ("words", "sorted_bytes"),
                           ("runs", "run_bytes"), ("positions", "nnz"), ("blank", "blank")):
            assert result[field] == int(r[col])
        totals.update(result["modes"])
        d, size = result["groups"], result["row_B"]
        old = 2*m + 4*d + 2*result["positions"] + result["words"]
        report.append((name, 2*m, size, old, old - 2*m + size))
        runs = old - result["words"] + result["runs"]
        run_totals.append((runs, runs - 2*m + size))
    print("case,old_rows_B,new_rows_B,old_sorted_B,new_sorted_B")
    for result in report:
        print(*result, sep=",")
    for label, rows in (("all", report), ("except bag-max-m", [x for x in report if x[0] != "bag-max-m"])):
        print(label, "cases", len(rows), "smaller/equal/larger",
              sum(x > y for _, x, y, _, _ in rows), sum(x == y for _, x, y, _, _ in rows),
              sum(x < y for _, x, y, _, _ in rows), "totals", [sum(x[j] for x in rows) for j in range(1, 5)],
              "median cuts %", round(median(100*(1-y/x) for _, x, y, _, _ in rows), 4),
              round(median(100*(1-y/x) for _, _, _, x, y in rows), 4))
    print("destinations", dict(sorted(totals.items())), "output values", 4*sum(totals.values()))
    print("bag-runs totals", sum(x for x, _ in run_totals), sum(y for _, y in run_totals),
          "median cut %", round(median(100*(1-y/x) for x, y in run_totals), 4))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--all", action="store_true", help="also reload the 50 BAG inputs")
    args = parser.parse_args()
    if not __debug__:
        parser.error("the checks require Python assertions")
    selftest()
    if args.all:
        corpus()
