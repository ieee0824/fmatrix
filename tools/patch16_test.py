"""Independent construction of the patch16 and patch16-combined wire."""
from random import Random
from struct import pack

from quad_test import words, records


def matrices(m, widths, n, exceptions):
    rng = Random(2027)
    k = sum(widths)
    a = [[0]*k for _ in range(m)]
    b = [[rng.randrange(-8, 9) for _ in range(n)] for _ in range(k)]
    book, coded = bytearray(), bytearray()
    first = 0
    for i in range(0, len(widths), 16):
        batch = widths[i:i+16]
        book.extend(words(len(batch)))
        refs = [[] for _ in range(m)]
        pos = first
        for g, w in enumerate(batch):
            row = [rng.randrange(-5, 6) for _ in range(w)]
            book.extend(words((1 << 16) | w)+pack(f"<{w}f", *row))
            for r in range(m):
                s = (1, -1, 2, -2)[(r+g) % 4]
                a[r][pos:pos+w] = [v*s for v in row]
                refs[r].append((int.from_bytes(pack("<f", s)[2:], "little")) | g)
            pos += w
        for ref in refs:
            book.extend(pack(f"<{len(ref)}H", *ref))
        if m*len(batch) % 2:
            book.extend(bytes(2))
        for j in range(0, n, 8):
            l = first
            for w in batch:
                for z in range(0, w, 64):
                    panel = [v*8 for row in b[l+z:l+min(w, z+64)] for v in row[j:j+8]]
                    coded.extend(b"".join(records(panel)))
                l += w
        first = pos
    corr = bytearray()
    if exceptions:
        indices = {(0, 0), (k-1, m-1), (0, m-1), (k//2, 0)}
        indices.update((l, l % m) for l in (1, 63, 64, 65, 111, 112, 113) if l < k)
        for l, r in sorted(indices):
            delta = 1 if r%2 else -3
            corr.extend(pack("<If", (l << 16) | r, delta))
            a[r][l] += delta
    raw = pack(f"<{k*n}f", *(v for row in b for v in row))
    out = pack(f"<{m*n}f", *(sum(x*y for x, y in zip(row, col)) for row in a for col in zip(*b)))
    return book, corr, raw, coded, out


def verify_patch16(call, proc):
    cases = [(5, [65, 64], 13, True)]
    if not getattr(verify_patch16, "checked", False):
        cases.extend([(1, [1], 1, False), (3, [17], 8, False), (4, [33], 7, True),
                      (11, [7]*17, 19, True), (9, [4]*32+[15], 9, True)])
    for m, widths, n, exceptions in cases:
        k = sum(widths)
        book, corr, raw, coded, expected = matrices(m, widths, n, exceptions)
        for mode, b in [(53, raw), (54, coded)]:
            head = words(mode, m, k, n, 2, 0)
            prefix = head+words(len(book), len(corr)//8)+book
            req = prefix+corr+b
            assert call(proc, 2, req)[16:] == expected, (mode, m, k, n)
            call(proc, 2, req[:-1], 4)
            call(proc, 2, req+bytes(1), 4)
            if (m, n) == (5, 13):
                for size, count in [(0, 0), (len(book)-1, 0), (0xfffffffc, 1),
                                    (len(book), 0xffffffff)]:
                    call(proc, 2, head+words(size, count)+req[32:], 4)
                for invalid in (words(k << 16), words(m), corr[8:12], words(0, 0),
                                words(0, 1), words(0, 0x7f800000), words(0, 0x7fc00000),
                                corr[8:16]+corr[:8]):
                    call(proc, 2, prefix+invalid+corr[len(invalid):]+b, 4)
    verify_patch16.checked = True
    print(f"verified fused residuals, multiple depth batches and malformed inputs on {len(cases)} shapes",
          flush=True)
