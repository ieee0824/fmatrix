"""Plan once on the host. Verify full and restore-only products on QEMU ARMv6."""
import argparse
import csv
import io
import json
from pathlib import Path
import struct
import subprocess

from armprobe import probe
from armprobe.report import require
import factor_inputs
from scan_bound_inputs import cases
from scan_bounds import optimum

MAGIC = 0x3144524f
NAMES = ("csr", "right-paired-8", "gather", "span", "replay", "fixed", "free", "natural", "tuned")
REPORT = probe.ROOT/"results"/"row-order"
BUILD = probe.ROOT/"build"
FIELDS = ("Components", "Largest", "Cycles", "Exact", "Rounds", "Tree",
          "Priced", "Assignment", "Lower", "Original", "Greedy", "Cut", "Forward",
          "BeforeRefine", "AfterRefine")


def visits(sets, plan):
    """Recount set differences and wide fields independently of the Go encoder."""
    stream, prior, starts, reads, extra, instructions = [], set(), 0, 0, 0, 0
    for step in plan["Visits"]:
        i, start = step["Row"], step["Start"]
        if start:
            starts += 1
            reads += len(sets[i])
            extra += int(len(sets[i]) >= 32768)
            n = len(sets[i])
            instructions += 15 if not n else 6+9*n+(n == 1)+5*(n >= 32768)
        else:
            drop, add = len(prior-sets[i]), len(sets[i]-prior)
            reads += drop+add
            wide = drop > 127 or add > 255 or drop == 127 and add >= 254
            extra += 2*int(wide)
            instructions += 9*(drop+add)+(20+(add == 0) if wide else 15)
        stream.append(i+(start << 16))
        prior = sets[i]
    require(stream[0] >= 65536 and reads == plan["Reads"], "invalid row schedule")
    require(sorted(x & 65535 for x in stream) == list(range(len(sets))), "lost output")
    return stream, (reads, starts, 4*len(sets)+2*(reads+extra), instructions)


def prepare(selected=(), *, first_slot="fixed"):
    require(first_slot in ("fixed", "natural", "tuned"), "unknown input plan")
    BUILD.mkdir(exist_ok=True)
    tool = BUILD/"rowstudy"
    subprocess.run(["go", "build", "-o", tool, "./cmd/rowstudy"], check=True, cwd=probe.ROOT)
    matrices = [(r, rows) for r, rows, _, _ in cases() if not selected or r["case"] in selected]
    records = [json.dumps(dict(Name=r["case"], Rows=rows)) for r, rows in matrices]
    text = subprocess.run([tool], check=True, input="\n".join(records), text=True,
                          capture_output=True).stdout
    for (r, rows), line in zip(matrices, text.splitlines(), strict=True):
        name, result = r["case"], json.loads(line)
        m, k, c, rawrefs = (int(r[x]) for x in ("m", "k", "classes", "references"))
        require(name == result["Name"], "mismatched case")
        report = result["Study"]
        sets = list(map(set, rows))
        fixed, cost = visits(sets, result["Fixed"])
        free, routed = visits(sets, report["Plan"])
        natural, ordered = result["Natural"], result["Ordered"]
        nstream, nc = visits(sets, natural["Plan"])
        ostream, oc = visits(sets, ordered["Plan"])
        for x, y in ((natural, nc), (ordered, oc)):
            require(y[3] == x["End"] and 3*x["End"] <= 4*x["Interior"] <= 4*x["End"],
                    name+": asymmetric cost bound")
        tuned = min((nc, oc), key=lambda v: v[3])
        require(cost[0] == optimum(sets, False, -1), name+": fixed optimum")
        require(report["Lower"] <= routed[0] <= cost[0], name+": invalid bracket")
        require(report["Lower"] >= c, name+": incomplete tree")
        unique = sorted(set(tuple(r) for r in rows if r), key=len)
        # Python bitsets independently test all undirected pairs.
        masks = [sum(1 << j for j in r) for r in unique]
        edges = sum(2*(x & y).bit_count() > len(unique[i])
                    for i, x in enumerate(masks) for y in masks[i+1:])
        require((len(unique), edges) == (result["Groups"], result["Edges"]), name+": edges")
        info = dict(suite=r["suite"], case=name, m=m, k=k, classes=c, refs=rawrefs,
                    unique=len(unique), empty=result["Empty"], pairs=len(unique)*(len(unique)-1)//2,
                    candidates=result["Candidates"], probes=result["Probes"], edges=edges)
        info.update({key.lower(): report[key] for key in FIELDS})
        info.update(fixed=cost[0], free=routed[0])
        info.update(natural=nc[3], natural_inner=natural["Interior"],
                    ordered=oc[3], ordered_inner=ordered["Interior"], tuned=tuned[3])
        # For matched-placement experiments change only the first input
        # stream. Keep the second fixed, including the planning allocations
        # it triggers before the first schedule is encoded.
        if first_slot != "fixed":
            fixed, cost = nstream, nc
            if first_slot == "tuned" and oc[3] < nc[3]:
                fixed, cost = ostream, oc
        raw = (factor_inputs.DIRECTORY/(name+".pmm1")).read_bytes()
        data = bytearray(32)+raw[64:]+struct.pack(f"<{2*m}I", *fixed, *free)
        data.extend(bytes(-len(data) % 32))
        struct.pack_into("<7I", data, 0, len(data)//4, m, k, cost[0], routed[0], c, rawrefs)
        span = tuple(int(r["both_"+x]) for x in ("reads", "spans", "B"))
        check = dict(span=span, fixed=cost, free=routed, natural=nc, tuned=tuned,
                     gather=(rawrefs, m, int(r["source_index_B"])))
        yield info, data, check


def run(out, markers, prepared, reverse, lines=None):
    record = bytearray(32)
    for _, frame, _ in prepared:
        record.extend(frame)
    require(len(record) <= 96 << 20, "input exceeds guest area")
    struct.pack_into("<4I", record, 0, MAGIC, len(record)//4, len(prepared), reverse)
    path = out/"order.bin"
    path.write_bytes(record)
    direction = -1 if reverse else 1
    measured = {}

    def receive(words):
        for info, _, check in prepared[::direction]:
            name = info["case"]
            for mid in list(range(len(NAMES)))[::direction]:
                method = NAMES[mid]
                i, size, work, reads, starts, refs = words(6)
                require(i == mid, name+": method")
                if method in check:
                    require((reads, starts, refs) == check[method][:3],
                            f"{name}: {method} encoding {(reads, starts, refs)} != {check[method]}")
                if method == "replay":
                    require((reads, starts) == check["span"][:2], name+": changed control")
                for phase in ("restore", "full")[::direction]:
                    if mid < 2 and phase == "restore":
                        continue
                    bad, = words(1)
                    if bad:
                        raise ValueError(f"{name}: {method} {phase} at {bad-1}, got/want {words(2)}")
                    measured[name, method, phase] = dict(suite=info["suite"], case=name,
                        method=method, phase=phase, bytes=size, work_B=work, reads=reads,
                        starts=starts, ref_B=refs)

    label = "reverse" if reverse else "forward"
    stats = probe.boot(out, markers, label, path, receive, timeout=240,
                       shift=1 if reverse else 3, detail=True, lines=lines)
    expected = {r["case"]: check for r, _, check in prepared}
    overhead = set()
    for row, stat in zip(measured.values(), stats[3:], strict=True):
        require(stat["dst_read_B"] == 0, f"unexpected output read {row}")
        if row["phase"] == "restore" and row["method"] in NAMES[5:]:
            control = expected[row["case"]]
            predicted = (control["min_loop"] if row["method"] == "tuned" and "min_loop" in control
                         else control[row["method"]][3])
            overhead.add(stat["insns"]-predicted)
        row.update(stat)
    require(len(overhead) == 1 and min(overhead) > 0, f"inconsistent decoder cost {overhead}")
    print(label, "verified", len(measured), "products, wrapper", min(overhead), flush=True)
    return measured


def output(dest, rows, check):
    rows = list(rows)
    buf = io.StringIO()
    writer = csv.DictWriter(buf, fieldnames=list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    if check:
        require(dest.read_bytes() == buf.getvalue().encode(), "changed "+str(dest))
    else:
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(buf.getvalue().encode())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--dir", type=Path, default=REPORT, help="directory for both result files")
    parser.add_argument("--case", action="append", default=[], help="smoke test only, no output files")
    parser.add_argument("--plans-only", action="store_true")
    args = parser.parse_args()
    prepared = list(prepare(args.case))
    require(len(prepared) == (len(set(args.case)) or 90), "unknown or missing input")
    print(len(prepared), "validated plans", flush=True)
    if not args.plans_only:
        out, markers = probe.build()
        observed = run(out, markers, prepared, False)
        other = run(out, markers, prepared, True)
        for key, v in observed.items():
            require(v == other[key], f"order dependence at {key}: {v} vs {other[key]}")
        if not args.case:
            output(args.dir/"qemu.csv", observed.values(), args.check)
    if not args.case:
        output(args.dir/"plans.csv", (x[0] for x in prepared), args.check)


if __name__ == "__main__":
    main()
