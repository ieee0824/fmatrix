"""Independent prefix costs and signed-operand checks for the direct-RHS study."""
import argparse
from collections import Counter
import csv
import struct

from armprobe import raw
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import factor_inputs

PATH = cm.RESULTS/"chain-raw"/"controls.csv"
EXTRA = ("base-8", "local-chain", "csr3")
TRIALS = ("modal-min", "modal-four", "flex-four", "flex-run")
BLANK = ("gather-paired", "scan-both", "palette")


def controls(native=False):
    return raw.NAMES[:8]+(EXTRA if native else ())


def comparisons(native=False):
    pairs = [(a, b) for a in TRIALS for b in controls(native)]
    pairs += [(a, b) for a in TRIALS[:2] for b in ("modal-direct", "flex-single")]
    pairs += [(a, b) for a in TRIALS[2:] for b in ("flex-single", "flex-fixed")]
    pairs += [("modal-min", "modal-go"), ("modal-four", "modal-min"),
              ("flex-run", "flex-go"), ("flex-run", "flex-four"),
              ("flex-fixed", "flex-single"), ("flex-run", "modal-min"),
              ("flex-four", "modal-four"), ("ones-or-csr", "csr")]
    require(len(pairs) == len(set(pairs)), "repeated comparison")
    return pairs


def windows(xs):
    """Costs without descriptors. All PMM1 segment lengths are multiples of 4.

    The Go encoder works backwards on all columns. Instead process sorted
    nonzeros forwards. D[t] pays for the first t active positions. At x_t
    the earliest reachable nonzero is best for a single quad. For arbitrary
    lengths, keep the cheapest D[i] - 4 floor(x_i/4) in each residue.
    """
    aligned = sum(min(8, 3*n) for n in Counter(x//4 for x in xs).values())
    first, width = 0, [0]
    h = [1 << 50]*4
    run = 0
    for x in xs:
        while x-xs[first] >= 4:
            first += 1
        width.append(min(width[-1]+3, 8+width[first]))
        j, r = divmod(x, 4)
        h[r] = min(h[r], run-4*j)
        run = min(run+3, 8+4*j+min(h[s]-4*(s > r) for s in range(4)))
    require(run <= width[-1] <= aligned <= 3*len(xs), "bad window bound")
    return aligned, width[-1], run


def predict(a, m, k):
    require(m > 0 and k > 0 and k % 4 == 0 and len(a) == m*k, "unaligned prediction")
    binary = k <= 65536
    z = modes = chunks = omitted = threshold = fixed = free = run = best = 0
    for i in range(0, m*k, k):
        for pos in range(i, i+k, 65536):
            row = a[pos:min(pos+65536, i+k)]
            counts = Counter(row)
            counts.pop(0, None)
            if not counts:
                continue
            binary = binary and counts.keys() == {1}
            n = sum(counts.values())
            c = max(counts.values())
            gain = c-int(128 < c < n)
            z += n
            modes += c
            chunks += (c+255)//256
            omitted += gain
            if c == n or c >= 4:
                threshold += gain
            x, y, t = windows([j for j, value in enumerate(row) if value])
            fixed += x
            free += y
            run += t
            # Hypothetical lower bound ignoring the choice bit for each row segment.
            best += min(t, 3*n-gain)
    head = 4*m*((k+65535)//65536)
    direct = head+3*z
    return dict(binary=int(binary), common=modes, groups256=chunks, csr_B=head+4*z,
                unit_B=head+(2 if binary else 4)*z, direct_B=direct,
                modal_B=direct-omitted, threshold_B=direct-threshold,
                fixed_B=head+fixed, four_B=head+free, run_B=head+run, bound_B=head+best)


def fixtures(write, generate=raw.series, suites=raw.SUITES):
    if write:
        cm.FIXTURES.mkdir(parents=True, exist_ok=True)
    for suite in suites:
        data, meta = generate(suite)
        pos = 32
        for row in meta:
            n, = struct.unpack_from("<I", data, pos)
            frame = bytearray(32)+data[pos:pos+n]
            struct.pack_into("<3I", frame, 0, raw.pc.MAGIC, len(frame), 1)
            factor_inputs.check(frame, row)
            if write:
                (cm.FIXTURES/(row["case"]+".pmm1")).write_bytes(frame)
            a = frame[64:64+row["m"]*row["k"]]
            require(len(a)-a.count(0) == row["nnz"], "incorrect nonzero count")
            yield {k: row[k] for k in raw.c.o.BASE} | predict(a, row["m"], row["k"])
            pos += n
        require(pos == len(data), "trailing input data")


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == raw.SUITES,
            "unexpected corpus")
    for name, prev in cm.archive().items():
        require(name in refs and all(str(refs[name][k]) == str(prev[k]) for k in raw.c.o.BASE),
                "changed reference "+name)
    for r in refs.values():
        m, k, z = (int(r[v]) for v in ("m", "k", "nnz"))
        h = 4*m*((k+65535)//65536)
        require(k % 4 == 0 and int(r["n"]) == 4 and int(r["direct_B"]) == h+3*z and
                int(r["csr_B"]) == h+4*z and int(r["binary"]) in (0, 1) and
                int(r["unit_B"]) == h+(2 if int(r["binary"]) else 4)*z and
                0 <= int(r["groups256"]) <= int(r["common"]) <= z and
                h <= int(r["bound_B"]) <= int(r["run_B"]) <= int(r["four_B"]) <=
                int(r["fixed_B"]) <= h+3*z and int(r["bound_B"]) <= int(r["modal_B"]) <=
                int(r["threshold_B"]) <= h+3*z and int(r["modal_B"]) >= h+2*z, "bad costs")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        require(csv_text(sorted(fixtures(True), key=lambda r: r["case"])) == PATH.read_text(),
                "fixture mismatch")
    return refs


def check_plan(plan, r, mixed=False):
    m, k, z = (int(r[v]) for v in ("m", "k", "nnz"))
    pad = (k+15) & ~15
    work = (4 if "csr3" in plan else 8)*pad
    require(plan["dense"] == (m*pad, work), "dense bytes")
    tags = {"csr": "csr", "ones-or-csr": "unit", "modal-direct": "direct",
            "modal-min": "modal", "modal-four": "threshold", "modal-go": "modal",
            "flex-single": "direct", "flex-fixed": "fixed", "flex-four": "four",
            "flex-run": "run", "flex-go": "run"}
    if mixed:
        for name in ("modal-direct", "modal-go", "flex-fixed", "flex-single", "flex-go"):
            del tags[name]
    if "csr3" in plan:
        tags["csr3"] = "direct"
    for name, tag in tags.items():
        require(plan[name] == (int(r[tag+"_B"]), 0),
                f"{r['case']} {name} disagrees with prefix oracle")
    require(plan["words-8"][1] == plan["right-paired-8"][1] == (work if z else 0), "octet table")
    require(plan["scan-both"][1] == plan["gather-paired"][1] and
            plan["palette"][1] <= 2048, "workspace")
    if not z:
        require(all(plan[t] == (0, 0) for t in BLANK), "unexpected empty payload")
    else:
        require(all(t[0] > 0 for t in plan.values()), "empty payload")
        require((plan["gather-paired"][1]-work) % 16 == 0 and
                work < plan["gather-paired"][1] <= work+16*min(z, 65536), "class count")


def check_traffic(r):
    raw.c.traffic(r, r)
    w, read = r["work_B"], r["work_read_B"]
    if r["phase"] == "left":
        require(read == 0, "left read right scratch")
        return
    name, m, k = (r[k] for k in ("method", "m", "k"))
    table = 8*((k+15) & ~15)
    if name == "dense":
        require((w, read) == (table, m*table), "dense traffic")
    elif not r["nnz"] or name not in raw.NAMES[3:8]:
        require(w == read == 0, "nonzero scratch traffic")
    elif name == "palette":
        require(0 <= w <= 2048 and read % 8 == 0, "palette traffic")
    elif name in ("gather-paired", "scan-both"):
        require(w > table and read % 16 == 0, "partial products")
    else:
        require(w == table and read % 16 == 0, "octet traffic")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    rows = sorted(fixtures(True), key=lambda r: r["case"])
    index(rows)
    text = csv_text(rows)
    if args.check:
        require(text == PATH.read_text(), "different direct costs")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "products,", sum(4*r["m"] for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
