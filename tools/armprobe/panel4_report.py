"""Verify panel timing phase boundaries, retained arrays and memory traffic."""
import argparse
import collections
import csv
import io
from pathlib import Path
import re

if __package__:
    from . import panel4 as runner, panel4_cases as cases, probe
    from .report import ROW, counts, require
else:
    import panel4 as runner
    import panel4_cases as cases
    import probe
    from report import ROW, counts, require

DEFAULT = Path(__file__).resolve().parents[2]/"results"/"panel4"
OFFSETS = DEFAULT.parent/"panel4-offsets"
META = "suite case m k nnz active near1 near2 shared inputs answer".split()
HEADER = META + "method phase column retained_B work_B records arena_B".split() + ROW[5:] + list(probe.DETAIL)
OVERHEAD = "insns loads stores read_B write_B stack_read_B stack_write_B bcc taken arena_read_B work_read_B".split()


def read(source, methods=cases.NAMES, totals=cases.TOTALS):
    reader = csv.DictReader(source)
    fields = (META+list(cases.EXTRAS)+HEADER[len(META):]) if methods == cases.OFFSETS else HEADER
    require(reader.fieldnames == fields, "wrong panel header")
    groups = collections.defaultdict(lambda: collections.defaultdict(dict))
    for line, r in enumerate(reader, 2):
        try:
            require(None not in r and all(r.values()), "missing field")
            for k in r.keys()-{"suite", "case", "inputs", "answer", "method", "phase"}:
                require(r[k].isascii() and r[k].isdecimal(), f"invalid field {k}")
                r[k] = int(r[k])
            require(r["suite"] in totals and r["method"] in methods, "unknown panel case")
            counts(r)
            require(max(r[k] for k in ("taken", "flips", "model_mispredict")) <= r["bcc"] <= r["insns"],
                    "invalid branch count")
            require(r["arena_read_B"]+r["work_read_B"]+r["stack_read_B"] <= r["read_B"] and
                    r["arena_rmiss"]+r["work_rmiss"] <= r["l1_rmiss"], "region count")
            require(not r["dst_read_B"] and
                    r["dst_write_B"] == runner.output_bytes(r["method"], r["phase"], r["m"]),
                    "output coverage")
            phases = groups[r["suite"], r["case"]][r["method"]]
            key = r["phase"], r["column"]
            require(key not in phases, "duplicate phase")
            phases[key] = r
        except ValueError as exc:
            raise ValueError(f"line {line}: {exc}") from exc
    require(groups, "no inputs")
    return groups


def audit(meta, name, phases):
    require(set(phases) == set(runner.stages(name)), f"wrong panel phases {name}")
    size, work, records = cases.sizes(name, meta)
    for r in phases.values():
        require(all(r[k] == v for k, v in meta.items()), "wrong panel identity")
        require((r["retained_B"], r["work_B"], r["records"]) == (size, work, records), "wrong storage")
        if r["phase"] == "left":
            if not (name.endswith("-dense") and meta["k"] % 64 == 0 or
                    name.endswith("-tight") and meta["k"] % 16 == 0):
                require(r["arena_B"] >= size, "arena too small")
        else:
            require(not r["arena_B"], "allocated after packing")
    one = name.startswith("one-")
    left, fresh = phases["left", 0], phases["fresh", 0]
    calls = [v for (phase, _), v in phases.items() if phase in ("right", "mul")]
    # All four calls reuse the same buffer. Only the combined phase
    # includes the outer driver. The pinned loop is data independent.
    delta = (42, 17, 2, 68, 8, 64, 8, 14, 5, 0, 0) if one else (27, 8, 5, 32, 20, 28, 20, 5, 2, 0, 0)
    for k, fixed in zip(OVERHEAD, delta, strict=True):
        require(fresh[k] == fixed+sum(v[k] for v in calls), f"panel driver {k} {name}")
    reads = 0
    if name.endswith(("-dense", "-tight")):
        reads = 2*size
    elif name.endswith("-index"):
        reads = 2*records
    elif not name.endswith(("-direct", "-csr")):
        reads = 4*records
    for r in calls:
        if r["phase"] == "mul":
            require(r["work_read_B"] == reads*(1 if one else 4), "prepared table read count")
    right = sum(v["insns"] for v in calls if v["phase"] == "right")
    mul = sum(v["insns"] for v in calls if v["phase"] == "mul")
    return dict(meta, method=name, retained_B=size, work_B=work, records=records, arena_B=left["arena_B"],
                out_B=meta["m"]*16, left_insns=left["insns"], right_insns=right, mul_insns=mul,
                driver_insns=delta[0], fresh_insns=fresh["insns"], first_insns=fresh["insns"]+left["insns"],
                read_B=fresh["read_B"], write_B=fresh["write_B"], **counts(fresh),
                **{k: fresh[k] for k in probe.DETAIL})


def price(methods, names=cases.NAMES):
    require(methods.keys() == set(names), "missing method")
    r = next(iter(next(iter(methods.values())).values()))
    offsets = names == cases.OFFSETS
    meta = {k: r[k] for k in META + (list(cases.EXTRAS) if offsets else [])}
    m, k, z = (meta[t] for t in ("m", "k", "nnz"))
    require(0 < k <= 131071 and 0 < m and meta["active"] <= min(k, z) and z <= m*meta["active"],
            "panel dimensions")
    for attr in ("near1", "near2", "shared"):
        require(z <= 2*meta[attr] <= 2*z, "record bounds")
    if offsets:
        for i, attr in enumerate(cases.EXTRAS, 1):
            old = meta["near"+str(i)]
            require(old <= meta[attr] <= min(z, old+m*((k-1)//(4096//i))),
                    "invalid extra segment count")
    require(all(re.fullmatch("[0-9a-f]{64}", meta[k]) for k in ("inputs", "answer")), "digest")
    rows = {name: audit(meta, name, methods[name]) for name in names}
    for name in names:
        row = rows[name]
        for target in (("one-dense", "four-dense", "four-csr") +
                       (("four-tight", "four-index") if offsets else ())):
            ref = rows[target]
            saving = ref["fresh_insns"]-row["fresh_insns"]
            row["reuse_vs_"+target] = (max(1, 1+(row["left_insns"]-ref["left_insns"])//saving)
                                       if saving > 0 else 0)
        yield row


def render(stream, complete=False, verify_inputs=False, offsets=False):
    names = cases.OFFSETS if offsets else cases.NAMES
    groups = read(stream, names)
    if complete:
        require(collections.Counter(s for s, _ in groups) == cases.TOTALS, "missing input")
    out = io.StringIO()
    writer = None
    for suite in cases.TOTALS:
        if verify_inputs:
            _, tests = cases.series(suite, offsets)
            for meta in tests:
                key = suite, meta["case"]
                require(key in groups and all(groups[key]["one-dense"]["fresh", 0][k] == v
                        for k, v in meta.items()), f"panel replay {key}")
        for s, name in sorted(groups):
            if s != suite:
                continue
            if complete and s in ("nested", "duplicates", "images", "remapped"):
                t = {"images": "remapped", "remapped": "images"}.get(s, s)
                pair = name.removesuffix("-shuffle") if name.endswith("-shuffle") else name+"-shuffle"
                require((t, pair) in groups, "missing permutation")
                a, b = (groups[key]["four-shared"]["fresh", 0] for key in ((s, name), (t, pair)))
                require(all(a[z] == b[z] for z in ("m", "k", "nnz", "active", "shared", "answer", "insns")),
                        "permutation changed shared product")
            for row in price(groups[s, name], names):
                if not writer:
                    writer = csv.DictWriter(out, list(row), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(row)
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    p.add_argument("--offsets", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.dir is None:
        args.dir = OFFSETS if args.offsets else DEFAULT
    with (args.dir/"unified.csv").open() as stream:
        result = render(stream, True, args.verify_inputs, args.offsets)
    dest = args.dir/"summary.csv"
    if args.check:
        require(dest.read_text() == result, "stale panel summary")
    else:
        dest.write_text(result)


if __name__ == "__main__":
    main()
