"""Recompute band storage, product dispatch and the fixed-left crossover."""
import argparse
import collections
import csv
import io
from pathlib import Path
import re

if __package__:
    from . import band_cases as bc, layout, layout_report as lr, probe, shared_cases as sc
    from .report import ROW, counts, require
else:
    import band_cases as bc
    import layout
    import layout_report as lr
    import probe
    import shared_cases as sc
    from report import ROW, counts, require

DEFAULT = lr.DEFAULT.parent / "bands"
META = lr.META + lr.MORE + ["occupied"]
GEOM = list(bc.Geometry.__annotations__)
HEADER = META + lr.CONFIG + GEOM + ROW[1:] + list(probe.DETAIL)
TOTALS = dict(zip(bc.SUITES, (7, 4, 12, 9, 6, 3, 6), strict=True))
CSR_TOTALS = dict(TOTALS, partials=8, csr_edges=10)
ARMCSR = DEFAULT.parent / "armcsr"
NEAR = DEFAULT.parent / "near"
SHARED = DEFAULT.parent / "shared"
NEAR_TOTALS = {s: dict(CSR_TOTALS, distance=8, amortize=8)[s] for s in bc.NEAR_SUITES}
PAIR = list(bc.PairCounts.__annotations__)


def read(stream, csr=False, near=False, shared=False, extension=None):
    reader = csv.DictReader(stream)
    expected = META + bc.CSR_META + HEADER[len(META):] if csr else HEADER
    if near or shared:
        extra = sc.EXTRA if shared else []
        expected = META + bc.CSR_META + extra + lr.CONFIG + GEOM + PAIR + ROW[1:] + list(probe.DETAIL)
    totals = sc.TOTALS if shared else NEAR_TOTALS if near else CSR_TOTALS if csr else TOTALS
    if extension:
        totals, fields = extension
        i = expected.index("phase")
        expected = expected[:i] + fields + expected[i:]
    require(reader.fieldnames == expected, "wrong band header")
    groups = collections.defaultdict(lambda: collections.defaultdict(dict))
    for line, r in enumerate(reader, 2):
        try:
            require(None not in r and all(r.values()), "missing field")
            for k in r.keys()-{"suite", "case", "inputs", "answer", "layout", "phase"}:
                require(r[k].isascii() and r[k].isdecimal(), f"invalid {k}")
                r[k] = int(r[k])
            require(r["suite"] in totals and r["phase"] in layout.PHASES,
                    "unknown series")
            lr.audit_metrics(r)
            phases = groups[r["suite"], r["case"]][r["layout"]]
            require(r["phase"] not in phases, "duplicate phase")
            phases[r["phase"]] = r
        except ValueError as exc:
            raise ValueError(f"line {line}: {exc}") from exc
    require(groups, "empty input")
    return groups


def dispatch(meta, name, g, row):
    """Coefficients from the pinned binary. Empty bands use a variable memclr."""
    m, k = meta["m"], meta["k"]
    w = (k+63)//64
    require(1 <= g.count <= m and 0 <= g.peak <= w and
            g.peak <= g.shared <= (g.count-g.zeros)*g.peak and
            g.shared <= g.stored <= (m-g.empty_rows)*g.peak and
            g.zeros <= g.empty_rows <= m-(g.count-g.zeros) and
            bool(g.zeros) == bool(g.empty_rows) and g.zeros <= g.count and
            g.shared >= g.count-g.zeros and meta["nnz"] <= 64*g.stored,
            "impossible row partition")
    mode = name.split("-")[1]
    if mode != "optimal":
        h = m if mode == "all" else int(mode)
        require(g.count == (m+h-1)//h, "wrong fixed height")
    require(row["work_read_B"] == 128*g.stored, "gather coverage")
    if g.zeros == 0:
        narrow = name.startswith("band4")
        start, per_row = (143, 38) if narrow else (133, 35)
        _, gather, cell = bc.price(narrow)
        expected = 62 + start*g.count + per_row*m + gather*g.shared + cell*g.stored
        require(row["insns"] == expected, f"band instruction delta {row['insns']-expected}")


def audit_controls(meta, name, row):
    total = meta["blocks"]
    if name == "armcsr":
        m, k, n = meta["m"], meta["k"], meta["nnz"]
        segments, live, octets, tails = (meta[z] for z in bc.CSR_META)
        require(segments == m*((k+65535)//65536) and live <= min(segments, n) and
                n == 8*octets+tails and tails <= 7*live and (live > 0) == (n > 0),
                "inconsistent CSR partition")
        require(not row["work_read_B"] and (not n or row["arena_read_B"] >= 4*(segments+n)),
                "armcsr traffic")
        if n:
            fixed = 54+24*m+25*live if k <= 65536 else 50+50*m+24*live
            require(row["insns"] == fixed+27*octets+6*tails and
                    row["bcc"] == 8+(5 if k <= 65536 else 9)*m+2*live+octets+tails,
                    f"armcsr dispatch {row['case']}")
    elif name in bc.cases.MASK_LAYOUTS:
        lr.bitmap_counts(meta, name, row)
    elif name == "natural":
        require(row["work_read_B"] == 128*total, "natural bytes")
    else:
        require(name == "signed" and row["work_read_B"] == 128*total+4, "signed bytes")


def paired(meta, c, p, row):
    m, k, n = (meta[z] for z in ("m", "k", "nnz"))
    shared = c >= sc.SHARED
    radius = 0 if shared else c-bc.NEAR
    span = 32768 if shared else 16384//radius
    width = meta["active"] if shared else k
    g, live, octets, tails = p.pieces, p.occupied_pieces, p.full_eights, p.leftovers
    require(p.radius == radius and n <= 2*p.records and p.records <= n and
            g == m*((width+span-1)//span) and live <= min(g, p.records) and tails <= 7*live and
            p.records == 8*octets+tails and (live > 0) == (n > 0), "bad pair count")
    require(row["work_read_B"] == 4*p.records, "wrong right pair traffic")
    if not n:
        return
    if shared and g == m:
        fixed, branches = 54+24*m+28*live, 8+5*m+3*live
    elif shared:
        fixed, branches = 56+28*m+34*g+31*live, 8+4*m+5*g+3*live
    elif g == m:
        fixed, branches = 58+24*m+28*live, 9+5*m+3*live
    else:
        fixed, branches = 98+27*m+39*g+27*live, 13+4*m+5*g+3*live
    require(row["insns"] == fixed+35*octets+7*tails and
            row["bcc"] == branches+octets+tails, "pair dispatch")


def price(group, oracle=None):
    first = next(iter(next(iter(group.values())).values()))
    csr = "segments" in first
    near = "radius" in first
    shared = "active" in first
    meta = {k: first[k] for k in META + (bc.CSR_META if csr else []) + (sc.EXTRA if shared else [])}
    m, k = meta["m"], meta["k"]
    require(m > 0 and 0 < k <= 131071 and meta["blocks"] == m*((k+63)//64) and
            meta["nonflat"]+meta["constant"] <= meta["blocks"] and meta["nnz"] <= m*k and
            meta["signed"] in (0, 1), "wrong dimensions")
    require(all(re.fullmatch("[0-9a-f]{64}", meta[z]) for z in ("inputs", "answer")), "digest")
    rows = {}
    if shared:
        s, z, lower = (meta[w] for w in ("active", "nnz", "row_bound"))
        require(s <= min(k, z) and z <= m*s and z <= 2*lower <= z+m and lower <= z and
                s <= 2*lower, "impossible active columns or row bound")
    methods = sc.methods(meta["signed"]) if shared else bc.methods(meta["signed"], csr, near)
    for c in methods:
        if c >= sc.SHARED:
            name = "shared-"+sc.ORDERS[c-sc.SHARED]
        elif c >= bc.NEAR:
            name = f"near-{c-bc.NEAR}"
        elif c >= bc.BAND:
            name = ("band4-" if c & 1 else "band8-")+bc.MODES[(c-bc.BAND)//2]
        else:
            name = layout.configuration(c, meta)[0]["layout"]
        require(name in group and set(group[name]) == set(layout.PHASES), "incomplete methods")
        left, right, mul = (group[name][p] for p in layout.PHASES)
        g = bc.Geometry(*(mul[key] for key in GEOM))
        key = meta["case"], c
        shape = bc.PairCounts(*(mul[z] for z in PAIR)) if c >= bc.NEAR else g
        if oracle is not None and c >= bc.BAND:
            require(shape == oracle[key], f"band oracle mismatch {key}")
        if c >= sc.SHARED:
            conf, size = sc.configuration(c, meta, {key: shape}, left["arena_B"])
            require(lower <= shape.records <= m*((s+1)//2), "shared pairing bounds")
            if meta["suite"] == "nested" and c > sc.SHARED:
                require(shape.records == lower, "nested support minimum")
            if (meta["suite"] == "duplicates" and c == sc.SHARED+2 and
                    not meta["case"].startswith("duplicates-0001")):
                require(shape.records == lower, "duplicate columns separated")
        else:
            conf, size = bc.configuration(c, meta, {key: shape}, left["arena_B"], near)
        require(left["arena_B"] == size[5] and not (right["arena_B"] or mul["arena_B"]),
                "wrong arena")
        for row in (left, right, mul):
            require(all(row[z] == v for z, v in {**meta, **conf}.items()), "inconsistent records")
            require((row["retained_B"], row["work_B"]) == size[:2], "wrong storage")
        if c >= bc.NEAR:
            paired(meta, c, shape, mul)
            if shared:
                require(shape.records >= lower, "record count below row bound")
        elif c >= bc.BAND:
            dispatch(meta, name, g, mul)
            require(right["insns"] == 1, "separate right phase")
        else:
            audit_controls(meta, name, mul)
        fresh = right["insns"]+mul["insns"]
        pairs = {z: mul[z] for z in PAIR} if near else {}
        rows[name] = dict(meta, layout=name, **g.__dict__, **pairs, retained_B=size[0], work_B=size[1],
                          arena_B=size[5], out_B=4*m, left_insns=left["insns"],
                          right_insns=right["insns"], mul_insns=mul["insns"], fresh_insns=fresh,
                          first_insns=fresh+left["insns"], **counts(mul),
                          **{z: mul[z] for z in probe.DETAIL})
    require(set(group) == set(rows), "unexpected method")
    refs = (("natural", "blocks8", "armcsr", "band8-optimal") if near else
            ("natural", "blocks8", "csr", "armcsr") if csr else ("natural", "blocks8", "csr"))
    if shared:
        refs += ("near-1", "shared-adjacent")
    for name, row in sorted(rows.items()):
        for ref in refs:
            diff = rows[ref]["fresh_insns"]-row["fresh_insns"]
            row["reuse_vs_"+ref] = (max(1, 1+(row["left_insns"]-rows[ref]["left_insns"])//diff)
                                    if diff > 0 else 0)
        yield row


def render(stream, complete=False, verify_inputs=False, csr=False, near=False, shared=False):
    near |= shared
    csr |= near
    groups = read(stream, csr, near, shared)
    totals = sc.TOTALS if shared else NEAR_TOTALS if near else CSR_TOTALS if csr else TOTALS
    if complete:
        require(collections.Counter(s for s, _ in groups) == totals, "missing input")
        if shared:
            for suite, name in groups:
                if suite in ("nested", "duplicates", "images"):
                    other = "remapped" if suite == "images" else suite
                    original = name.removesuffix("-shuffle")
                    require((suite, original) in groups and (other, original+"-shuffle") in groups,
                            "missing paired input")
    out = io.StringIO()
    writer = None
    same = collections.defaultdict(set)
    for suite in totals:
        shapes = None
        if verify_inputs:
            _, tests, shapes = sc.series(suite) if shared else bc.series(suite, csr, near)
            for meta, _ in tests:
                key = suite, meta["case"]
                require(key in groups and all(groups[key]["natural"]["mul"][z] == v
                        for z, v in meta.items()), f"input replay {key}")
        for key in sorted(groups):
            if key[0] != suite:
                continue
            for row in price(groups[key], shapes):
                if suite in ("distance", "permutation"):
                    same[suite].add((row["m"], row["k"], row["answer"], row["nnz"]))
                if shared and suite in ("nested", "duplicates", "images", "remapped"):
                    same[row["case"].removesuffix("-shuffle")].add(
                        tuple(row[z] for z in ("m", "k", "answer", "nnz", "active", "row_bound")))
                if not writer:
                    writer = csv.DictWriter(out, list(row), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(row)
    require(all(len(s) == 1 for s in same.values()), "permutation changed result")
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    modes = p.add_mutually_exclusive_group()
    modes.add_argument("--csr", action="store_true")
    modes.add_argument("--near", action="store_true")
    modes.add_argument("--shared", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.dir is None:
        args.dir = SHARED if args.shared else NEAR if args.near else ARMCSR if args.csr else DEFAULT
    with (args.dir / "unified.csv").open(newline="") as stream:
        result = render(stream, complete=True, verify_inputs=args.verify_inputs, csr=args.csr,
                        near=args.near, shared=args.shared)
    out = args.dir / "summary.csv"
    if args.check:
        require(out.read_text() == result, "stale summary")
    else:
        out.write_text(result)


if __name__ == "__main__":
    main()
