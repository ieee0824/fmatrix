"""Count dense terms, sparse scalar updates and adjacent pair updates.

This model reads only MNIST test images. It does not execute the kernels or
use the reported speeds. The Go and ARM encoders are independent of this code.
"""
import csv
import gzip
from hashlib import sha256
from pathlib import Path
from struct import unpack
import sys


def counts(a, b):
    """Rows of a and b contain A and B^T respectively."""
    m, n, k = len(a), len(b), len(a[0])
    if not all(len(row) == k for row in a + b):
        raise ValueError("inconsistent depths")
    shared = 0
    for pos in range(0, min(m, n), 32):
        if a[pos:pos+32] != b[pos:pos+32]:
            break
        shared += 1
    active, scalar, both, saved = 0, 0, 0, 0
    for l in range(0, k, 2):
        def positions(rows):
            mask = [0] * ((len(rows)+31)//32)
            nz0, nz1 = 0, 0
            for r, row in enumerate(rows):
                first = row[l] != 0
                second = l+1 < k and row[l+1] != 0
                nz0 += first
                nz1 += second
                mask[r//32] += first or second
            return nz0, nz1, mask

        u, v, x = positions(a)
        p, q, y = positions(b)
        scalar += u*p + v*q
        both += sum(x) * sum(y)
        active += sum(x) + sum(y[shared:])
        prefix = 0
        for h in x[:shared]:
            saved += prefix*h
            prefix += h
    strips = (m+31)//32 + (n+31)//32 - shared
    payload = 4 + 4*strips*((k+1)//2) + 2*active
    return dict(m=m, k=k, n=n, dense_terms=m*k*n, sparse_updates=scalar,
                pair_full_updates=both, pair_updates=both-saved,
                shared_stripes=shared, active_pairs_stored=active, pair_bytes=payload)


def report():
    data = Path("build/t10k-images-idx3-ubyte.gz").read_bytes()
    if sha256(data).hexdigest() != "8d422c7b0a1c1c79245a5bcf07fe86e33eeafee792b84584aec276f5a2dbc4e6":
        raise ValueError("run sh tools/mnist.sh")
    raw = gzip.decompress(data)
    if unpack(">4I", raw[:16]) != (2051, 10000, 28, 28) or len(raw) != 7840016:
        raise ValueError("invalid IDX file")
    rows = [raw[p:p+784] for p in range(16, len(raw), 784)]
    for label, offset in (("mnist", False), ("mnist-cross", True)):
        for m, n in [(33, 19), (256, 256), (512, 512), (1024, 256), (1024, 1024), (4096, 4096)]:
            start = m if offset else 0
            yield dict(kind=label, **counts(rows[:m], rows[start:start+n]))


if __name__ == "__main__":
    rows = list(report())
    writer = csv.DictWriter(sys.stdout, fieldnames=list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
