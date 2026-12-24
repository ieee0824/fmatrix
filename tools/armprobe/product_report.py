"""Audit row-major panel measurements and price each full product."""
import argparse
import collections
import csv
from pathlib import Path
import re

if __package__:
    from . import panel_cost, patch_cases, probe, product_cases as pc
    from .report import ROW, counts, require
else:
    import panel_cost
    import patch_cases
    import probe
    import product_cases as pc
    from report import ROW, counts, require

DEFAULT = Path(__file__).resolve().parents[2]/"results"/"product"
PATCH = DEFAULT.parent/"product-patch"
META = "suite case m k n nnz active inputs answer".split()
GEOMETRY = ("retained_B records dense_pairs dense_segments right_B table_B temp_B loop_insns").split()
HEADER = META + ["method", "phase"] + GEOMETRY + ["arena_B"] + ROW[5:] + list(probe.DETAIL)
STR = {"suite", "case", "method", "phase", "inputs", "answer"}
CONTROL = pc.NAMES[:3]
MIXED = pc.NAMES[7:11]
FIXED = tuple(x for x in pc.NAMES if x not in MIXED)
TWO = tuple(x.replace("-patch", "-two") for x in patch_cases.PATCHES)
RANGES = patch_cases.PATCHES+TWO
CHAIN = tuple(x.replace("-two", "-chain") for x in TWO)
COVER = ("local-cover",)


def extension(names):
    if names in (patch_cases.NAMES+TWO+CHAIN, patch_cases.NAMES+TWO+CHAIN+COVER):
        return ["mixed", "second", "extra"]
    if names == patch_cases.NAMES+TWO:
        return ["mixed", "second"]
    return ["mixed"] if names == patch_cases.NAMES else []


def read(stream, totals=pc.TOTALS, names=pc.NAMES):
    reader = csv.DictReader(stream)
    header = list(HEADER)
    for field in extension(names):
        header.insert(header.index("arena_B"), field)
    require(reader.fieldnames == header, "wrong product header")
    groups = collections.defaultdict(lambda: collections.defaultdict(dict))
    for i, r in enumerate(reader, 2):
        try:
            require(None not in r and all(r.values()), "missing field")
            for k in r.keys()-STR:
                require(r[k].isascii() and r[k].isdecimal(), f"invalid {k}")
                r[k] = int(r[k])
            require(r["suite"] in totals and r["method"] in names, "unknown suite/format")
            m, k, n, z, active = (r[key] for key in META[2:7])
            require(0 < k <= 131071 and 0 < m and 0 < n and active <= min(k, z)
                    and z <= m*active, "unexpected shape")
            require(all(re.fullmatch("[a-f0-9]{64}", r[key]) for key in ("inputs", "answer")), "digest")
            counts(r)
            require(max(r[key] for key in ("taken", "flips", "model_mispredict")) <= r["bcc"] <= r["insns"],
                    "branch count")
            require(r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"] <= r["read_B"] and
                    r["arena_rmiss"]+r["work_rmiss"] <= r["l1_rmiss"], "memory count")
            phase, name = r["phase"], r["method"]
            dest = groups[r["suite"], r["case"]][name]
            require(phase in ("left", "fresh") and phase not in dest, "missing/duplicate phase")
            require(not r["dst_read_B"] and r["dst_write_B"] == (4*m*n if phase == "fresh" else 0),
                    "output coverage")
            if phase == "left":
                require(r["arena_B"] and not r["work_read_B"], "left region")
                if name != "dense" or k % 16:
                    require(r["retained_B"] <= r["arena_B"], "left allocation")
            else:
                require(not r["arena_B"], "allocated during product")
            dest[phase] = r
        except ValueError as exc:
            raise ValueError(f"line {i}: {exc}") from exc
    require(groups, "missing rows")
    return groups


def geometry(r):
    m, k, n, z, active = (r[key] for key in META[2:7])
    name, count, dense, pieces = (r[key] for key in ("method", "records", "dense_pairs", "dense_segments"))
    require((r["right_B"], r["temp_B"]) == ((0, 0) if n == 4 else (4*k, 16*m)), "workspace geometry")
    require(dense % 8 == 0 and 0 <= pieces <= dense//8 and bool(pieces) == bool(dense), "dense extent")
    require(count <= z <= 2*(count+dense), "coefficient coverage")
    mixed = r.get("mixed", 0)
    second = r.get("second", 0)
    extra = r.get("extra", second)
    require(not mixed or (name in RANGES+CHAIN and mixed <= min(pieces, count)), "split count")
    require(not second or (name in TWO+CHAIN+COVER and second <= pieces and pieces+second <= dense//8),
            "second range count")
    require(second <= extra and (extra == second or name in CHAIN+COVER and second > 0)
            and pieces+extra <= dense//8, "extension word count")
    table, size = 0, 0
    if name == "dense":
        stride = 16*((k+15)//16)
        size, table = m*stride, 8*stride
        require(not count and dense*2 == size and pieces == m, "dense storage")
    elif name in ("indexed", "csr"):
        span = 8192 if name == "indexed" else 65536
        size = 4*(z+m*((k+span-1)//span))
        table = 8*k if z and name == "indexed" else 0
        require(count == z, "CSR records")
    elif name in ("shared", "wide-shared"):
        slots = (active+1)//2
        cap = 4096 if name == "shared" else 16384
        size = 8*slots+4*(count+m*((slots+cap-1)//cap))
        table = 16*slots
    elif name in MIXED+RANGES+CHAIN+COVER:
        require(name not in COVER or not count and not mixed, "exceptions in whole cover")
        local = name.startswith("local-")
        slots = 2*((k+3)//4) if local else (active+1)//2
        capacity = m*((slots+4095)//4096)
        size = (0 if local else 8*slots)+4*(capacity+count+mixed+extra)+2*dense
        table = 128*((slots+7)//8) if z else 0
        require(pieces <= capacity and dense <= 8*m*((slots+7)//8), "mixed extent")
        cost = r["loop_insns"]-54*(dense//8)-12*mixed-10*extra
        require(38*count <= 4*cost <= 44*count and (11*count-cost) % 6 == 0,
                "mixed loop estimate")
        bound = r["loop_insns"]-3*extra if name in CHAIN+COVER else r["loop_insns"]
        require(r["insns"] >= ((n+3)//4)*bound, "loop count exceeds full cost")
    else:
        radius = 2 if name == "near2" else 1
        span = (4096 if name in ("near1", "near2") else 16384)//radius
        size = 4*(count+m*((k+span-1)//span))
        table = 16*k*radius if name != "direct" and z else 0
    require(name in MIXED+RANGES+CHAIN+COVER or not r["loop_insns"] and (not dense or name == "dense"), "not mixed")
    require((r["retained_B"], r["table_B"]) == (size, table), "left or table size")
    if n == 4:
        reads = 0 if not table else (8*count if name == "indexed" else 16*(count+dense))
        # The last partial four-byte group is ORed into cleared table entries.
        if table and (name == "dense" or name.startswith("local-")):
            reads += 16*(k % 4)
        require(r["work_read_B"] == reads, "table read count")


def summarize(g, names=pc.NAMES):
    metrics = GEOMETRY+extension(names)
    require(g.keys() == set(names), "incomplete method list")
    require(all(x.keys() == {"left", "fresh"} for x in g.values()), "incomplete phases")
    ctrl = g["dense"]["fresh"]
    rows = {}
    for name in names:
        a, b = g[name]["left"], g[name]["fresh"]
        require(all(a[k] == b[k] == ctrl[k] for k in META), "input identity")
        require(all(a[k] == b[k] for k in metrics), "geometry changed")
        geometry(b)
        work = sum(b[k] for k in ("temp_B", "right_B", "table_B"))
        rows[name] = dict({k: b[k] for k in META+["method"]+metrics}, work_B=work,
                          arena_B=a["arena_B"], out_B=b["dst_write_B"], left_insns=a["insns"],
                          fresh_insns=b["insns"], first_insns=a["insns"]+b["insns"],
                          read_B=b["read_B"], write_B=b["write_B"], **counts(b),
                          **{k: b[k] for k in probe.DETAIL})
    for stem in ("local", "shared"):
        x, y = rows[stem+"-ops"], rows[stem+"-bytes"]
        require(x["table_B"] == y["table_B"] and x["retained_B"] >= y["retained_B"]
                and x["loop_insns"] <= y["loop_insns"], "wrong local choice")
        if extension(names):
            a, b = rows[stem+"-patch"], rows[stem+"-patch-bytes"]
            require(a["table_B"] == b["table_B"] == x["table_B"] and
                    a["loop_insns"] <= min(x["loop_insns"], b["loop_insns"]) and
                    b["retained_B"] <= min(y["retained_B"], a["retained_B"]), "worse optimum")
        if stem+"-two" in rows:
            c, d = rows[stem+"-two"], rows[stem+"-two-bytes"]
            require(c["table_B"] == d["table_B"] == x["table_B"] and
                    c["loop_insns"] <= min(a["loop_insns"], d["loop_insns"]) and
                    d["retained_B"] <= min(b["retained_B"], c["retained_B"]), "worse two-range optimum")
    require(rows["direct"]["records"] == rows["wide-near"]["records"] and
            rows["shared"]["records"] == rows["wide-shared"]["records"], "wrong fixed count")
    return rows


def render(stream, complete=False, verify_inputs=False, patch=False, align=False, holdout=False):
    patch = patch or holdout
    cases = patch_cases if patch else pc
    if holdout:
        if __package__:
            from . import holdout_cases as cases
        else:
            import holdout_cases as cases
    if align:
        require(not patch, "incompatible input families")
        if __package__:
            from . import align_cases as cases
        else:
            import align_cases as cases
    groups = read(stream, cases.TOTALS, cases.NAMES)
    subsets = [("control", CONTROL), ("fixed", FIXED), ("mixed", MIXED)]
    if patch:
        subsets.extend([("base", pc.NAMES), ("patch", patch_cases.PATCHES)])
    subsets.append(("all", cases.NAMES))
    if complete:
        require(collections.Counter(s for s, _ in groups) == cases.TOTALS, "wrong suite count")
    lines, spans = [], []
    for suite in cases.TOTALS:
        if verify_inputs:
            _, tests = cases.series(suite)
            for meta, sizes in tests:
                key = suite, meta["case"]
                require(key in groups, "missing replay input")
                for name in cases.NAMES:
                    require(all(groups[key][name]["fresh"][k] == v for k, v in (meta | sizes[name]).items()),
                            f"independent geometry {key} {name}")
        for s, case in sorted(groups):
            if s != suite:
                continue
            rows = summarize(groups[s, case], cases.NAMES)
            if complete and s in ("permutations", "public", "islands", "external", "paired"):
                partner = case.removesuffix("-shuffle") if case.endswith("-shuffle") else case+"-shuffle"
                require((s, partner) in groups, "missing permutation")
                other = groups[s, partner]["shared"]["fresh"]
                require(all(rows["shared"][k] == other[k] for k in
                            ("m", "k", "n", "nnz", "active", "records", "answer")), "permutation")
            lines.extend(rows.values())
            for subset, names in subsets:
                prices = {name: (rows[name]["left_insns"], rows[name]["fresh_insns"]) for name in names}
                for lo, hi, method in panel_cost.intervals(prices):
                    left, fresh = prices[method]
                    spans.append(dict(suite=s, case=case, subset=subset, first=lo, last=hi,
                                      method=method, left=left, fresh=fresh))
    return {"summary.csv": panel_cost.csv_report(lines), "reuse.csv": panel_cost.csv_report(spans)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    kind = p.add_mutually_exclusive_group()
    kind.add_argument("--patch", action="store_true")
    kind.add_argument("--align", action="store_true")
    p.add_argument("--holdout", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if not args.dir:
        args.dir = DEFAULT.parent/"product-skew" if args.align else PATCH if args.patch else DEFAULT
    with (args.dir/"unified.csv").open() as stream:
        result = render(stream, True, args.verify_inputs, args.patch, args.align, args.holdout)
    for name, buf in result.items():
        path = args.dir/name
        if args.check:
            require(path.read_text() == buf, f"stale {name}")
        else:
            path.write_text(buf)


if __name__ == "__main__":
    main()
