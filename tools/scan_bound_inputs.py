"""Rebuild the scan references and signed four-lane partial sums from PMM1."""
import csv
import struct

from armprobe.factor_oracle import classify
from armprobe.report import require
from armprobe.rightmost import columns
import factor_inputs
import scan_common


def rebuild(raw, r):
    factor_inputs.check(raw, r)
    name = r["case"]
    m, k, n = (int(r[key]) for key in ("m", "k", "n"))
    require(n == 4 and k % 4 == 0, f"{name}: expected four-column product")
    b = 64+((m*k+31) & ~31)
    c = b+((k*n+31) & ~31)
    right = memoryview(raw)[b:b+k*n].cast("b")
    answer = list(struct.unpack_from(f"<{m*n}i", raw, c))

    # classify uses unsigned byte pairs as keys. Convert each byte to a
    # signed coefficient only after the class order has been determined.
    signed = [i if i < 128 else i-256 for i in range(256)]
    terms = classify(raw[64:64+m*k], m, k)
    rows, partial = [[] for _ in range(m)], []
    for j, (users, entries) in enumerate(terms.items()):
        for i in users:
            rows[i].append(j)
        total = [0]*n
        for slot, pair in entries:
            x, y = signed[pair & 255], signed[pair >> 8]
            u, v = columns(slot)
            for lane in range(n):
                total[lane] += x*right[n*u+lane] + y*right[n*v+lane]
        partial.extend(total)

    require(len(terms) == int(r["classes"]) and
            sum(map(len, terms.values())) == int(r["records"]) and
            sum(map(len, rows)) == int(r["references"]), f"{name}: changed incidence")
    # Gather every output independently of any interval or difference code.
    for i, row in enumerate(rows):
        for lane in range(n):
            got = sum(partial[n*j+lane] for j in row)
            require(got == answer[n*i+lane], f"{name}: wrong output at {i},{lane}")
    return rows, partial, answer


def cases():
    """Yield each original control, its sorted P rows, flat TB and flat AB."""
    with (scan_common.folder("scans")/"controls.csv").open() as stream:
        controls = list(csv.DictReader(stream))
    require(len(controls) == len({r["case"] for r in controls}) == 90,
            "incomplete scan controls")
    paths = [factor_inputs.DIRECTORY/(r["case"]+".pmm1") for r in controls]
    missing = {r["case"] for r, path in zip(controls, paths) if not path.is_file()}
    if missing:
        if missing.intersection(factor_inputs.archive()):
            factor_inputs.write()
        scan_common.archive("scans", write=True)
    for r, path in zip(controls, paths):
        rows, partial, answer = rebuild(path.read_bytes(), r)
        yield r, rows, partial, answer


if __name__ == "__main__":
    counts = [len(answer) for _, _, _, answer in cases()]
    print(len(counts), "cases,", sum(counts), "verified outputs")
