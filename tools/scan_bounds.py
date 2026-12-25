"""Verify rank packing and priced scan starts on the fixed 90-case archive."""
import argparse
from bisect import bisect_right
import csv
import io
from pathlib import Path
import struct

from armprobe import probe
from armprobe.report import require
from scan_bound_inputs import cases


MODES = ("read_end", "read_free", "read_paid", "word_end", "word_free", "word_paid")
BUDGETS = (1, 3, 12)
MAGIC = 0x31444E42
OUTPUT = probe.ROOT/"results"/"scan-bounds"/"comparison.csv"


def optimum(rows, packed, fee, limit=None):
    """Each row chooses a parent: itself, the row before or the row after.

    The only cycle to forbid is a pair pointing at each other. A pattern of
    three arrows -> root <- incurs the interior fee. No interval recurrence.
    """
    edge = [0]
    for a, b in zip(rows, rows[1:]):
        x, y = len(a-b), len(b-a)
        edge.append(x+y+2*int(packed and (max(x, y) > 255 or x == y == 255)))
    best = {(0, 0, 0): 0}
    for i, row in enumerate(rows):
        options = [(0, len(row)+2*packed)]
        if i:
            options.append((-1, edge[i]))
        if i+1 < len(rows):
            options.append((1, edge[i+1]))
        current = {}
        for (a, b, roots), cost in best.items():
            for c, add in options:
                if b == 1 and c == -1:
                    continue
                middle = (a, b, c) == (1, 0, -1)
                if middle and fee < 0:
                    continue
                count = roots + (limit is not None and c == 0)
                if limit is not None and count > limit:
                    continue
                key = (b, c, count)
                current[key] = min(current.get(key, 1 << 60), cost+add+fee*middle)
        best = current
    if limit is not None:
        return [min(cost for (_, _, count), cost in best.items() if count <= k)
                for k in range(1, limit+1)]
    return min(best.values())+len(rows)*packed


def groups(rows, limits):
    total, consecutive = 0, 0
    k = len(limits)+1
    for row in rows:
        pending = []
        for x in reversed(row):
            del pending[bisect_right(pending, x+limits[-1]):]
            if len(pending) >= k-1 and all(pending[j] <= x+d for j, d in enumerate(limits)):
                for d in reversed(limits):
                    pending.pop(bisect_right(pending, x+d)-1)
                total += 1
            else:
                pending.insert(0, x)
        i = 0
        while i+k <= len(row):
            if all(row[i+1+j]-row[i] <= d for j, d in enumerate(limits)):
                consecutive += 1
                i += k
            else:
                i += 1
    require(total >= consecutive, "lost a consecutive group")
    return total, consecutive


def prepare():
    for control, rows, partial, answer in cases():
        m, n, r = len(rows), len(partial)//4, int(control["references"])
        record = dict(suite=control["suite"], case=control["case"], m=m, classes=n, refs=r)
        for limits in ((3, 7, 15), (63, 127, 127, 255, 255, 255, 255)):
            k = len(limits)+1
            record[f"groups{k}"], record[f"consecutive{k}"] = groups(rows, limits)
        sets = list(map(set, rows))
        ends = optimum(sets, False, -1, 16)
        free = optimum(sets, False, 0, 12)
        for k in BUDGETS:
            extra = (k+2)//3
            more = ends[k+extra-1]
            record[f"k{k}_free"] = free[k-1]
            record[f"k{k}_end"] = ends[k-1]
            record[f"k{k}_more"] = more
            require(2*ends[k-1] <= 3*free[k-1] and 3*more <= 4*free[k-1], "budget bound")
        for i, mode in enumerate(MODES):
            record[mode] = optimum(sets, i >= 3, i % 3 - 1)
        require(2*record["word_end"] == int(control["both_B"]), "old packed baseline differs")
        for kind in ("read", "word"):
            end, free, paid = (record[kind+"_"+k] for k in ("end", "free", "paid"))
            require(free <= paid <= end and 3*end <= 4*free, "bound violated")
        data = bytearray(struct.pack("<4I", 4+5*m+4*n+r, m, n, r))
        data.extend(struct.pack(f"<{m}I", *map(len, rows)))
        for row in rows:
            data.extend(struct.pack(f"<{len(row)}I", *row))
        data.extend(struct.pack(f"<{4*n}i", *partial))
        data.extend(struct.pack(f"<{4*m}i", *answer))
        yield record, data


def run(out, markers, prepared, reverse):
    header = bytearray(16)
    order = prepared[::-1] if reverse else prepared
    for _, data in order:
        header.extend(data)
    struct.pack_into("<4I", header, 0, MAGIC, len(header)//4, len(order), reverse)
    payload = out/"bound.bin"
    payload.write_bytes(header)
    measured = {}
    labels = MODES[::-1] if reverse else MODES

    def receive(words):
        for record, _ in order:
            name = record["case"]
            for k in BUDGETS:
                expected = tuple(record[f"k{k}_{j}"] for j in ("free", "end", "more"))
                require(words(3) == expected, name+": budget curve")
            require(words(2) == (record["groups4"], record["groups8"]), name+": rank packing")
            for mode in labels:
                cost, reads, reloads, spans = words(4)
                require(cost == record[mode], name+": "+mode)
                if mode.startswith("read"):
                    require(cost == reads+reloads*mode.endswith("paid"), name+": read count")
                require(not mode.endswith("end") or reloads == 0, name+": endpoint")
                measured[name, mode] = (reads, reloads, spans)

    stats = probe.boot(out, markers, "reverse" if reverse else "forward", payload,
                       receive, timeout=180, shift=1 if reverse else 3)
    # Three calibration runs precede the measured update interpreter.
    for key, stat in zip(measured, stats[3:], strict=True):
        measured[key] += (stat["insns"], stat["read_B"], stat["write_B"])
    return measured


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--out", type=Path, default=OUTPUT)
    args = parser.parse_args()
    prepared = list(prepare())
    out, markers = probe.build()
    measured = run(out, markers, prepared, False)
    require(measured == run(out, markers, prepared, True), "order-dependent observations")
    for record, _ in prepared:
        for mode in MODES:
            item = measured[record["case"], mode]
            for suffix, v in zip(("reads", "reloads", "spans", "insns", "read_B", "write_B"),
                                 item, strict=True):
                record[mode+"_"+suffix] = v
    buf = io.StringIO()
    writer = csv.DictWriter(buf, fieldnames=list(prepared[0][0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(r for r, _ in prepared)
    if args.check:
        require(args.out.read_text() == buf.getvalue(), "saved counters differ")
    else:
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(buf.getvalue())
    print(len(prepared), "cases,", len(measured), "scans per pass, both orders verified")


if __name__ == "__main__":
    main()
