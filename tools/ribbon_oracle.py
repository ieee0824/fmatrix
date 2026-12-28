"""Independent row-wise oracle for the ribbon experiment.

plan(frame, row) returns the eight records in METHODS order. Planning needs
only Python's standard library and the supplied frame and metadata. The
optional fixture check compares the plain stream with the saved jump hashes.
"""
import argparse
import csv
from hashlib import sha256
from itertools import product
from pathlib import Path
import struct
from typing import NamedTuple


ROOT = Path(__file__).resolve().parents[1]
RESULTS = ROOT / "results/row-order"
FIXTURES = ROOT / "build/row-groups-inputs"
METHODS = ("plain", "single", "lines", "repeat", "together", "cross", "expand", "greedy")
BITS = bytes.maketrans(b"\x00\x01", b"01")


def require(condition, message):
    if not condition:
        raise ValueError(message)


class Panel(NamedTuple):
    case: str
    prefix: bytes
    pairs: tuple
    rows: list
    weights: list
    targets: list
    flip: int
    rhs: bytes
    expected: bytes


class Step(NamedTuple):
    kind: str
    n: int
    w: int
    h: int
    scan: int


def unpack_frame(frame, row):
    """Read one sprout PMM1 without the host packer's transposed columns."""
    case = row["case"]
    m = int(row["m"])
    require(frame[:4] == b"PMM1" and len(frame) == int.from_bytes(frame[4:8], "little"),
            f"{case} frame size")
    require(m > 0 and struct.unpack_from("<4I", frame, 36) == (m, 128, 4, 4*272),
            f"{case} dimensions")
    start = 64 + 128*m
    at = start + 512 + ((16*m + 31) & ~31)
    rhs = frame[start:start+512]
    expected = frame[start+512:start+512+16*m]
    aux = frame[at:at+4*272]
    for block, field in ((frame[64:start+512], "inputs"), (expected, "answer"), (aux, "recipe_sha")):
        require(sha256(block).hexdigest() == row[field], f"{case} {field} hash")
    hint = int.from_bytes(aux[:4], "little")
    require(hint == int(row["hint"]), f"{case} term hint")
    rec = aux[2*272:3*272]
    d = rec[0]
    require(d <= 127 and rec[1] == 0, f"{case} dictionary")
    flip = int.from_bytes(rec[2:18], "little")
    pair_data = rec[18:18+2*d]
    pairs = tuple(zip(pair_data[::2], pair_data[1::2]))
    supports = [1 << j for j in range(128)]
    rules = []
    for x, y in pairs:
        require(x < y < len(supports) and not supports[x] & supports[y], f"{case} children")
        mask = (1 << x) | (1 << y)
        rules.append((mask, mask | (1 << len(supports))))
        supports.append(supports[x] | supports[y])

    prefix = bytes([d]) + pair_data + rec[2:18]
    prefix += bytes(-len(prefix) % 4)
    rows, weights, targets = [], [], []
    raw = frame[64:start]
    require(raw.count(0) + raw.count(1) == len(raw), f"{case} binary input")
    digits = raw.translate(BITS)
    cache = {}
    for i in range(0, len(digits), 128):
        key = digits[i:i+128]
        if key not in cache:
            x = int(key[::-1], 2) ^ flip
            live = x
            for mask, replacement in rules:
                if live & mask == mask:
                    live ^= replacement
            labels = bytearray()
            used = 0
            while live:
                bit = live & -live
                j = bit.bit_length() - 1
                require(not used & supports[j], f"{case} reused source column")
                used |= supports[j]
                labels.append(j)
                live -= bit
            require(used == x, f"{case} coefficient mismatch")
            cache[key] = bytes(labels), x.bit_count(), x
        ids, weight, target = cache[key]
        rows.append(ids)
        weights.append(weight)
        targets.append(target)
    require(sum(map(len, rows)) == hint, f"{case} term count")
    return Panel(case, prefix, pairs, rows, weights, targets, flip, rhs, expected)


def _body(w):
    return 17*(w//4) + 5*(w % 4)


def _line(n, w, cross):
    if cross and n in (2, 4) and w % 4 and n*w % 4 == 0:
        return Step("cross", n, w, -43-2*(w-1)-(n//2-1), 8+6*n+17*(n*w//4))
    return Step("lines", n, w, -2-4*(w-1)-(n-1), 8+n*(6+_body(w)))


PLAIN = tuple(Step("plain", 1, w, w, 13+19*(w//4)+5*(w % 4)) for w in range(129))
LINES = {(n, w, cross): _line(n, w, cross) for n in range(1, 5)
         for w in range(1, 9) for cross in (False, True)}
REPEAT = {(n, w): Step("repeat", n, w, -34-w, 14+_body(w)+3*n)
          for n in range(2, 256) for w in range(9)}


def _greedy(rows, lengths):
    out = []
    j, m = 0, len(rows)
    while j < m:
        w = lengths[j]
        step = PLAIN[w]
        if w <= 8:
            end = j + 1
            while end < min(m, j+255) and rows[end] == rows[j]:
                end += 1
            if end > j+1:
                step = REPEAT[end-j, w]
            elif w:
                while end < min(m, j+4) and lengths[end] == w:
                    end += 1
                line = LINES[end-j, w, True]
                if line.scan < (end-j)*step.scan:
                    step = line
        out.append(step)
        j += step.n
    return out


def decide(rows, weights, method):
    """Minimize the scan. Break ties by the *last* group, then its prefix."""
    require(method in METHODS and len(rows) == len(weights), "method or row count")
    lengths = list(map(len, rows))
    if method == "plain" or 128 in lengths:
        return [PLAIN[t] for t in lengths]
    if method == "greedy":
        return _greedy(rows, lengths)

    limit = 0 if method == "repeat" else 1 if method == "single" else 4
    upper = weights if method == "expand" else lengths
    cross = method in ("cross", "expand")
    repeats = method in ("repeat", "together", "cross", "expand")
    cost, reduced, back = [0], [0], []
    run = 0
    for j, t in enumerate(lengths, 1):
        best = PLAIN[t]
        value = cost[-1] + best.scan
        low, high = 0, 8
        for n in range(1, min(j, limit)+1):
            i = j-n
            low = max(low, lengths[i])
            high = min(high, upper[i])
            if low > high:
                break
            if not low:
                continue
            candidate = LINES[n, low, cross]
            trial = cost[i] + candidate.scan
            if trial < value:
                best, value = candidate, trial
        if repeats and t <= 8:
            run = min(run+1, 255) if j > 1 and rows[j-1] == rows[j-2] else 1
            if run >= 2:
                # Inspect all starts, including the longest first. For a run
                # ending at j, the only varying cost is cost[i] - 3*i.
                start = j-run
                z = min(reduced[start:j-1])
                i = reduced.index(z, start, j-1)
                candidate = REPEAT[j-i, t]
                trial = cost[i] + candidate.scan
                if trial < value:
                    best, value = candidate, trial
        else:
            run = 0
        cost.append(value)
        reduced.append(value-3*j)
        back.append(best)
    steps = []
    j = len(rows)
    while j:
        step = back[j-1]
        steps.append(step)
        j -= step.n
    steps.reverse()
    return steps



# Indexed by width. See _local_laws for the finite proof.
_CUT = (0, 4, 3, 3, 2, 2, 2, 2, 2)


def split_cross(rows, weights):
    """Return cross's exact steps and a count of rows by shortcut.

    This check keeps the baseline decide() independent and tests whether
    dynamic programming can be restricted to ambiguous equal-length gaps.
    """
    from collections import Counter

    counts, out = Counter(), []
    sizes = list(map(len, rows))
    if 128 in sizes:
        counts["fallback"] = len(rows)
        return [PLAIN[t] for t in sizes], counts

    def gap(a, b, w, ambiguous):
        if a == b:
            return
        if ambiguous:
            counts["dp"] += b-a
            out.extend(decide(rows[a:b], weights[a:b], "cross"))
            return
        # _local_laws rules out extra tiles. With the smallest possible
        # number of tiles, the earliest final-tile tie is the short remainder.
        counts["distinct_neighbors"] += b-a
        q, r = divmod(b-a, 4)
        out.extend([LINES[4, w, True]]*q)
        if r:
            line = LINES[r, w, True]
            out.append(PLAIN[w] if r == 1 and PLAIN[w].scan <= line.scan else line)

    start = 0
    while start < len(rows):
        w = sizes[start]
        stop = start+1
        while stop < len(rows) and sizes[stop] == w:
            stop += 1
        if w > 8:
            counts["long"] += stop-start
            out.extend([PLAIN[w]]*(stop-start))
        elif w == 0:
            # Cost minus 3 per row is 10 per ordinary row and 14 per
            # repeat. A single leftover goes last, a repeat remainder first.
            counts["empty"] += stop-start
            q, r = divmod(stop-start, 255)
            if r > 1:
                out.append(REPEAT[r, 0])
            out.extend([REPEAT[255, 0]]*q)
            if r == 1:
                out.append(PLAIN[0])
        else:
            i = a = start
            ambiguous = False
            while i < stop:
                j = i+1
                while j < stop and rows[j] == rows[i]:
                    j += 1
                if _CUT[w] <= j-i <= 255:
                    gap(a, i, w, ambiguous)
                    out.append(REPEAT[j-i, w])
                    counts["forced"] += j-i
                    a, ambiguous = j, False
                elif j-i >= 2:
                    ambiguous = True
                i = j
            gap(a, stop, w, ambiguous)
        start = stop
    require(sum(counts.values()) == len(rows), "split coverage")
    return out, counts


def _open(ids, w, pairs):
    require(len(ids) < w, "expansion width")
    active = set(ids)
    while len(active) < w:
        parent = max(active, default=-1)
        require(parent >= 128, "no binary parent")
        x, y = pairs[parent-128]
        require(x not in active and y not in active, "overlapping expansion")
        active.remove(parent)
        active.update((x, y))
    return bytes(sorted(active))


def pack(panel, method, steps):
    """Construct the actual low-to-high byte string, including the dictionary."""
    words, tail = bytearray(panel.prefix), bytearray()
    i = scan = repeats = copies = lines = crosses = opened = plain = 0
    for kind, n, w, h, price in steps:
        tail.append(h & 255)
        scan += price
        if kind == "repeat":
            tail.append(n)
            repeats += 1
            copies += n-1
        elif kind == "lines":
            lines += 1
        elif kind == "cross":
            crosses += 1
        else:
            plain += 1
        cut = w if kind == "cross" else 4*(w//4)
        for j in range(i, i+(1 if kind == "repeat" else n)):
            ids = panel.rows[j]
            if len(ids) != w:
                opened += w-len(ids)
                ids = _open(ids, w, panel.pairs)
            words.extend(ids[:cut])
            tail.extend(ids[cut:])
        i += n
    groups = len(steps)
    require(i == len(panel.rows) and len(words) % 4 == 0, "stream shape")
    q = (len(words)-len(panel.prefix)) // 4
    r = len(tail)-groups-repeats
    left = bytes(words + tail[::-1])
    stats = dict(case=panel.case, method=method, left_B=len(left), sha256=sha256(left).hexdigest(),
                 scan=scan, terms=4*q+r, groups=groups, repeats=repeats, copies=copies,
                 lines=lines, crosses=crosses, opened=opened, words=q, tails=r, plain=plain)
    return stats, left


def plan(frame, row):
    """Public import API. No dependence on the CLI's local file paths."""
    p = unpack_frame(frame, row)
    return [pack(p, name, decide(p.rows, p.weights, name))[0] for name in METHODS]



def _lanes(a, b, c, d):
    # Each coefficient stays well inside +/-2**31. Equality of these integers
    # is equivalent to equality of all four components, including negative ones.
    return a + (b << 32) + (c << 64) + (d << 96)


def _header(h, count):
    """Decode a signed tag after a separate decision on the 128 fallback."""
    if 0 <= h <= 128:
        return "plain", 1, h
    if -33 <= h <= -2:
        w, n = divmod(-h-2, 4)
        return "lines", n+1, w+1
    if -42 <= h <= -34:
        require(2 <= count <= 255, "repeat count")
        return "repeat", count, -h-34
    if -58 <= h <= -43:
        w, n = divmod(-h-43, 2)
        w, n = w+1, 2*n+2
        require(w % 4 and n*w % 4 == 0, "reserved straddling tag")
        return "cross", n, w
    raise ValueError("reserved tag")


class Decoder:
    """Validate the stream itself from both ends, without the chosen steps."""

    def __init__(self, panel):
        self.p = panel
        self.unsigned = any(len(ids) == 128 for ids in panel.rows)
        self.answers = [_lanes(*t) for t in struct.iter_unpack("<4i", panel.expected)]
        self.bias = 0
        self.values, self.support = [], []
        for j, v in enumerate(struct.iter_unpack("4b", panel.rhs)):
            x = _lanes(*v)
            if panel.flip >> j & 1:
                self.bias += x
                x = -x
            self.values.append(x)
            self.support.append(1 << j)
        for x, y in panel.pairs:
            self.values.append(self.values[x]+self.values[y])
            self.support.append(self.support[x] | self.support[y])

    def check(self, left, stats):
        p = self.p
        require(left.startswith(p.prefix) and len(left) == stats["left_B"], "left prefix/size")
        require(sha256(left).hexdigest() == stats["sha256"], "left digest")
        lo, hi, m = len(p.prefix), len(left), len(p.rows)
        at = scan = groups = plain = lines = crosses = repeats = copies = opened = q = r = 0
        while at < m:
            require(lo < hi and not lo % 4, "bad word boundary")
            hi -= 1
            h = left[hi]
            if h >= 128 and not self.unsigned:
                h -= 256
            count = 0
            if -42 <= h <= -34:
                require(lo < hi, "missing repeat count")
                hi -= 1
                count = left[hi]
            kind, n, w = _header(h, count)
            require(at+n <= m, "output overrun")
            groups += 1
            if kind == "plain":
                scan += 13 + 2*(w//4)
                plain += 1
            elif kind == "lines":
                scan += 8 + 6*n
                lines += 1
            elif kind == "cross":
                scan += 8 + 6*n
                crosses += 1
            else:
                scan += 14 + 3*n
                repeats += 1
                copies += n-1
            if kind == "cross":
                q += n*w//4
            for i in range(at, at+n):
                if i == at or kind != "repeat":
                    require(lo+w <= hi, "reading through the opposite stream")
                    if kind == "cross":
                        ids = left[lo:lo+w]
                        lo += w
                    else:
                        a, b = divmod(w, 4)
                        q += a
                        r += b
                        ids = left[lo:lo+4*a] + left[hi-b:hi][::-1]
                        lo += 4*a
                        hi -= b
                    opened += w-len(p.rows[i])
                    seen, value, last = 0, self.bias, -1
                    for idx in ids:
                        require(last < idx < len(self.values), "unsorted label or missing slot")
                        require(not seen & self.support[idx], "duplicate source column")
                        last = idx
                        seen |= self.support[idx]
                        value += self.values[idx]
                require(seen == p.targets[i] and value == self.answers[i], "decoded product")
            at += n
            require((lo == hi) == (at == m), "wrong stream terminator")
        scan += 17*q + 5*r
        fields = dict(scan=scan, terms=4*q+r, groups=groups, repeats=repeats, copies=copies,
                      lines=lines, crosses=crosses, opened=opened, words=q, tails=r, plain=plain)
        require(all(stats[key] == v for key, v in fields.items()), "decoded counters")
        return fields


def _exhaustive():
    """Try every partition, every legal width and both layouts on short rows."""
    from functools import lru_cache

    alphabet = (b"", b"\x00", b"\x01", b"\x02\x03", b"\x80")

    def upper(ids):
        return 2 if ids == b"\x80" else len(ids)

    @lru_cache(None)
    def choices(part, method):
        n, t = len(part), len(part[0])
        opts = []
        if n == 1:
            opts.append((13+19*(t//4)+5*(t % 4), 0, "plain", 1, t))
        if method not in ("plain", "repeat") and (method != "single" or n == 1) and n <= 4:
            for w in range(1, 9):
                if all(len(x) <= w <= (upper(x) if method == "expand" else len(x)) for x in part):
                    opts.append((8+6*n+n*(17*(w//4)+5*(w % 4)), n, "lines", n, w))
                    if method in ("cross", "expand") and w % 4 and not n*w % 4:
                        opts.append((8+6*n+17*(n*w//4), n, "cross", n, w))
        if method in ("repeat", "together", "cross", "expand") and 2 <= n <= 255:
            if t <= 8 and len(set(part)) == 1:
                opts.append((14+17*(t//4)+5*(t % 4)+3*n, 260-n, "repeat", n, t))
        return min(opts) if opts else None

    def oracle(rows, method):
        best = None
        for cuts in range(1 << (len(rows)-1)):
            i, path = 0, []
            for j in range(1, len(rows)+1):
                if j == len(rows) or cuts & (1 << (j-1)):
                    step = choices(rows[i:j], method)
                    if step is None:
                        break
                    path.append(step)
                    i = j
            else:
                trial = (sum(s[0] for s in path), tuple(s[1] for s in reversed(path)),
                         tuple(s[2:] for s in path))
                if best is None or trial < best:
                    best = trial
        return best[0], best[2]

    checked = 0
    for m in range(1, 6):
        for rows in product(alphabet, repeat=m):
            weights = list(map(upper, rows))
            for method in METHODS[:-1]:
                got = decide(rows, weights, method)
                actual = sum(s.scan for s in got), tuple(s[:3] for s in got)
                require(actual == oracle(rows, method), f"partition {method} {rows}")
                if method == "cross":
                    require(split_cross(rows, weights)[0] == got, "split tie")
                checked += 1
    return checked


def _local_laws():
    """Finite certificates for two cost reductions specific to cross.

    No tile crosses a change in w. Within a constant-width interval lacking
    any adjacent duplicates, replacing two partial tiles by 4 and a remainder
    (or just one tile) never costs more. This proves greedy *cost*, not ties.

    For a maximal run of identical rows of length k..255, every optimum must
    contain a repeat. If none is present, remove k consecutive equal rows
    from at most k tiles, insert one repeat, then restore the a rows on the
    left and b on the right. All cuts strictly improve the old cost at the
    thresholds below. Once a repeat is present, absorbing a neighbor costs
    3, strictly less than shortening the neighboring tile saves. Adjacent
    repeats merge. The upper bound 255 is needed for this last argument.
    """
    margins = (7, 6, 7, 1, 3, 5, 6, 18)
    for w, (k, margin) in enumerate(zip(_CUT[1:], margins), 1):
        g = [0] + [LINES[n, w, True].scan for n in range(1, 5)]
        g[1] = min(g[1], PLAIN[w].scan)
        require(min(g[n]-g[n-1] for n in range(1, 5)) > 3, "absorb a neighbor")
        for a, b in product(range(1, 4), repeat=2):
            require(g[a]+g[b] >= g[min(a+b, 4)]+g[max(a+b-4, 0)]+int(a+b <= 4),
                    "partial tiles")
        gain = min(sum(g[n] for n in tiles) - g[a] - g[b] - REPEAT[k, w].scan
                   for count in range(1, k+1)
                   for tiles in product(range(1, 5), repeat=count)
                   for a in range(tiles[0]) for b in range(tiles[-1])
                   if sum(tiles)-a-b == k)
        require(gain == margin, "repeat cut bound")
    # The thresholds cannot uniformly be lowered by one. Each witness
    # contains just one repeated run, which an optimum leaves uncompressed.
    for w, symbols in ((1, "abcxxxde"), (2, "axxb"), (3, "abcxxdef")):
        rows = [bytes(range(ord(c)-97, ord(c)-97+w)) for c in symbols]
        require(all(x.kind != "repeat" for x in decide(rows, [w]*len(rows), "cross")),
                "short repeat counterexample")


def _edges():
    # Check the sparse set of legal negative tags independently of the encoder.
    valid = set(range(-42, -1)) | {-44, -45, -46, -48, -52, -53, -54, -56}
    for h in range(-128, 0):
        try:
            kind, n, w = _header(h, 255)
        except ValueError:
            require(h not in valid, f"legal tag {h} rejected")
            continue
        require(h in valid, f"reserved tag {h} accepted")
        step = REPEAT[n, w] if kind == "repeat" else LINES[n, w, kind == "cross"]
        require(step.h == h, "tag round trip")
    for w in range(9):
        for m in (2, 254, 255, 256, 257, 510, 511, 512):
            rows = [bytes(range(w))]*m
            greedy = decide(rows, [w]*m, "greedy")
            require(greedy[0].kind == "repeat" and greedy[0].n == min(m, 255), "greedy run")
            optimum = decide(rows, [w]*m, "cross")
            require(split_cross(rows, [w]*m)[0] == optimum, "long split")
            require(sum(s.n for s in optimum) == m and all(1 <= s.n <= 255 for s in optimum),
                    "run boundaries")
            if m == 256:
                require([(s.kind, s.n) for s in optimum] == [
                    ("repeat", 255), ("plain" if w < 4 else "lines", 1)], "ordinary tie")
            if m in (257, 512):
                require(optimum[0].n == 2 and all(s.n == 255 for s in optimum[1:]),
                        "longest last repeat tie")
    x = [b"\x00", b"\x01", b"\x01", b"\x02"]
    require(decide(x, [1]*4, "greedy") == [Step("cross", 4, 1, -44, 49)], "greedy lookahead")
    require(decide([b"\x80", b"\x02\x03"], [2, 2], "expand") ==
            [Step("cross", 2, 2, -45, 37)], "expand to word")
    require(_open(b"\x81\x83", 4, [(0, 1), (2, 3), (4, 5), (6, 130)]) == b"\x04\x05\x06\x81",
            "highest remaining parent")
    for method in METHODS:
        require(decide([bytes(range(9))]*4, [9]*4, method) == [PLAIN[9]]*4, "long duplicate")
        lengths = [0, 1, 1, 127, 128]
        require(decide([bytes(range(w)) for w in lengths], lengths, method) ==
                [PLAIN[w] for w in lengths], "unsigned fallback")



def _fixtures(verbose):
    from collections import Counter
    import sys

    # The stored jump hashes are used only to check the plain baseline after
    # reconstructing it. Planning itself does not read this file.
    with (RESULTS / "quads/plans.csv").open() as f:
        jump = {r["case"]: r for r in csv.DictReader(f) if r["method"] == "jump"}
    with (RESULTS / "sprout/cases.csv").open() as f:
        cases = list(csv.DictReader(f))
    require(len(cases) == len({r["case"] for r in cases}) == 42, "fixture roster")
    writer = None
    totals = {name: Counter() for name in METHODS}
    split = Counter()
    for row in cases:
        frame = (FIXTURES / (row["case"]+".pmm1")).read_bytes()
        p = unpack_frame(frame, row)
        decoder = Decoder(p)
        prices = {}
        for name in METHODS:
            steps = decide(p.rows, p.weights, name)
            if name == "cross":
                shortcut, counts = split_cross(p.rows, p.weights)
                require(shortcut == steps, f"{p.case} split cross")
                split.update(counts)
            stats, left = pack(p, name, steps)
            decoder.check(left, stats)
            if name == "plain":
                baseline = jump["arbor-"+row["source"]]
                require(all(str(stats[k]) == baseline[k] for k in ("terms", "left_B", "sha256", "tails"))
                        and stats["words"] == int(baseline["groups"]), f"{p.case} jump mismatch")
            if verbose:
                if writer is None:
                    writer = csv.DictWriter(sys.stdout, fieldnames=list(stats))
                    writer.writeheader()
                writer.writerow(stats)
            totals[name].update({k: v for k, v in stats.items() if isinstance(v, int)})
            prices[name] = stats["scan"]
        for old, new in (("plain", "single"), ("single", "lines"), ("plain", "repeat"),
                         ("lines", "together"), ("repeat", "together"), ("together", "cross"),
                         ("cross", "expand"), ("greedy", "cross")):
            require(prices[new] <= prices[old], f"{p.case} {new} exceeds {old}")
    if not verbose:
        print(f"verified {len(cases)} frames, {len(cases)*len(METHODS)} streams and all output rows")
        print("split cross rows", dict(split))
        fields = ("left_B", "scan", "terms", "groups", "repeats", "copies", "lines", "crosses", "opened")
        print("method", *fields)
        for name, stats in totals.items():
            print(name, *(stats[key] for key in fields))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", help="exhaustive small partitions and boundary tests")
    cli.add_argument("--fixtures", action="store_true", help="read and verify all 42 local PMM1 frames")
    cli.add_argument("--cases", action="store_true", help="run --fixtures and print individual records as CSV")
    args = cli.parse_args()
    if args.check or not (args.fixtures or args.cases):
        _edges()
        _local_laws()
        count = _exhaustive()
        if not args.cases:
            print(f"verified {count} small optimal partitions and the format boundaries")
    if args.fixtures or args.cases:
        _fixtures(args.cases)
