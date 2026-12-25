"""Reconstruct classes and both packed streams directly from the PMM1 inputs."""
from bisect import bisect_right
from collections import defaultdict
from itertools import accumulate, chain
import struct

if __package__:
    from . import factors as f, right_report as before
else:
    import factors as f
    import right_report as before


def short_groups(pos):
    # Use a sorted list with binary searches for each constrained rank.
    # Entries are (slot, unsigned weight pair).
    pending, groups = [], []
    for token in reversed(pos):
        u, _ = token
        del pending[bisect_right(pending, (u+255, 65535)):]
        if len(pending) >= 7 and pending[0][0] <= u+63 and pending[2][0] <= u+127:
            chosen = [pending.pop(bisect_right(pending, (u+r, 65535))-1)
                      for r in (255, 255, 255, 255, 127, 127, 63)]
            groups.append([token]+chosen[::-1])
        else:
            pending.insert(0, token)
    return groups[::-1]


def packed(pos, groups):
    used = set()
    for group in groups:
        used.update(u for u, _ in group)
        first = group[0][0]
        d = [u-first for u, _ in group]
        yield first << 20 | d[1] << 14 | d[3] << 7 | d[2]
        weights = b"".join(v.to_bytes(2, "little") for _, v in group)
        for i in range(0, 16, 4):
            yield int.from_bytes(weights[i:i+4:2]+weights[i+1:i+4:2], "little")
        yield int.from_bytes(bytes(d[4:]), "little")
    rest = [(u, v) for u, v in pos if u not in used]
    cut = len(rest)//8*8
    for i in range(0, cut, 8):
        chunk = rest[i:i+8]
        yield from struct.unpack("<4I", struct.pack("<8H", *(v for _, v in chunk)))
        field = sum(u << (12*j) for j, (u, _) in enumerate(chunk))
        yield from struct.unpack("<3I", field.to_bytes(12, "little"))
    for u, v in rest[cut:]:
        yield u << 20 | v


def classify(a, m, k):
    classes = defaultdict(list)
    for u in range(k//2):
        j = u//2*4+u%2
        users = defaultdict(list)
        for row, (x, y) in enumerate(zip(a[j::k], a[j+2::k], strict=True)):
            if x or y:
                users[x+256*y].append(row)
        for weight, rows in sorted(users.items()):
            classes[tuple(rows)].append((u, weight))
    return classes


def measure(a, m, k):
    classes = classify(a, m, k)
    raw_index, compact_index = [], []
    raw_hash = packed_hash = 2166136261
    refs = [[] for _ in range(m)]
    slots = records = octets = accepted = segments = prefixes = only = 0
    unique = solo = solo_refs = 0
    for code, (rows, entries) in enumerate(classes.items()):
        slots += len(rows)*len(entries)
        records += len(entries)
        unique += len(entries)*(len(rows) == 1)
        solo += len(entries) == 1
        solo_refs += len(rows)*(len(entries) == 1)
        for i in rows:
            refs[i].append(code)
        chunks = [[] for _ in range((k+8191)//8192)]
        for u, v in entries:
            chunks[u//4096].append((u % 4096, v))
        for pos in chunks:
            groups = short_groups(pos)
            n, c = len(pos), len(groups)
            raw_index.append(n)
            compact_index.append(c << 16 | n-8*c)
            segments += n > 0
            octets += n//8
            accepted += c
            prefixes += c > 0
            only += n == 8*c > 0
            for u, v in pos:
                raw_hash = ((raw_hash ^ ((u << 20) | v))*16777619) & 0xffffffff
            for word in packed(pos, groups):
                packed_hash = ((packed_hash ^ word)*16777619) & 0xffffffff
    sizes = list(map(len, refs))
    ends = list(accumulate(sizes)) if len(set(sizes)) > 1 else []
    def finish(h, index):
        for word in chain(index, ends, *refs):
            h = ((h ^ word)*16777619) & 0xffffffff
        return h
    return dict(original_pairs=slots, records=records, classes=len(classes),
                references=sum(sizes), end_words=len(ends), private_tokens=unique,
                singleton_classes=solo, singleton_refs=solo_refs, sections=segments,
                octets=octets, groups=accepted, prefix=prefixes, only=only,
                words_checksum=finish(raw_hash, raw_index), paired_checksum=finish(packed_hash, compact_index))


def controls(suites=f.SUITES):
    rows = []
    for suite in suites:
        data, cases = f.series(suite)
        offset = 32
        for case in cases:
            size, m, k, n = struct.unpack_from("<4I", data, offset)
            before.require((m, k, n) == (case["m"], case["k"], 4), "wrong frame")
            a = memoryview(data)[offset+32:offset+32+m*k]
            rows.append(dict(**case, **measure(a, m, k)))
            offset += size
        before.require(offset == len(data), "frame count")
    return before.ENCODE(rows)


if __name__ == "__main__":
    print(controls(), end="")
