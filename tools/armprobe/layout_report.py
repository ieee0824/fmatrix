"""Audit the branch and alignment ablations, including the instruction delta."""
import argparse
import collections
import csv
import io
from pathlib import Path
import re

if __package__:
    from . import layout, layout_cases as cases, probe
    from .report import ROW, counts, require
else:
    import layout
    import layout_cases as cases
    import probe
    from report import ROW, counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "layout"
META = "suite case m k blocks nonflat nnz inputs answer".split()
CONFIG = "layout skip offset right_offset".split()
HEADER = META + CONFIG + ROW[1:] + list(probe.DETAIL)
TOTALS = dict(zip(cases.SUITES, (13, 14, 4, 4, 4, 9, 3), strict=True))
INDEX_TOTALS = dict(zip(cases.INDEX_SUITES, (13, 14, 4, 6, 9, 3, 6), strict=True))
INDEXED = DEFAULT.parent / "indexed"
MORE = ["constant", "signed"]
MASKED = DEFAULT.parent / "bitmap"
MASK_TOTALS = dict(zip(cases.MASK_SUITES, (13, 14, 4, 9, 3, 6, 11, 8), strict=True))


def audit_metrics(r):
    counts(r)
    require(r["bcc"] <= r["insns"] and max(r[x] for x in
            ("taken", "flips", "model_mispredict")) <= r["bcc"], "bad branch count")
    require(r["arena_read_B"] + r["work_read_B"] + r["stack_read_B"] <= r["read_B"] and
            r["arena_rmiss"] + r["work_rmiss"] <= r["l1_rmiss"], "bad region counter")
    require(not r["dst_read_B"] and r["dst_write_B"] == (4*r["m"] if r["phase"] == "mul" else 0),
            "wrong output coverage")


def read(stream, indexed=False, bitmap=False):
    reader = csv.DictReader(stream)
    extra = (MORE + ["occupied"]) if bitmap else MORE if indexed else []
    header = META + extra + HEADER[len(META):]
    totals = MASK_TOTALS if bitmap else INDEX_TOTALS if indexed else TOTALS
    require(reader.fieldnames == header, "wrong layout header")
    groups = collections.defaultdict(lambda: collections.defaultdict(dict))
    for line, row in enumerate(reader, 2):
        try:
            require(None not in row and all(row.values()), "missing field")
            for key in row.keys() - {"suite", "case", "inputs", "answer", "layout", "phase"}:
                require(row[key].isascii() and row[key].isdecimal(), f"bad {key}")
                row[key] = int(row[key])
            require(row["suite"] in totals and row["phase"] in layout.PHASES, "bad series")
            audit_metrics(row)
            data = groups[row["suite"], row["case"]][tuple(row[x] for x in CONFIG)]
            require(row["phase"] not in data, "duplicate phase")
            data[row["phase"]] = row
        except ValueError as exc:
            raise ValueError(f"line {line}: {exc}") from exc
    require(groups, "empty input")
    return groups


def configurations(meta):
    codes = {"align": cases.OFFSETS, "conflicts": cases.CONFLICTS}.get(meta["suite"], cases.DENSE)
    if "occupied" in meta:
        codes = cases.mask_codes(meta["signed"])
    elif "signed" in meta:
        codes = cases.indexed_codes(meta["suite"], meta["signed"])
    return {tuple(cfg[k] for k in CONFIG): size for cfg, size in
            (layout.configuration(code, meta) for code in codes)}


def bitmap_counts(meta, method, mul):
    """Instruction and conditional branch identities for the pinned guest."""
    m, k = meta["m"], meta["k"]
    g, h = m*((k+2047)//2048), meta["occupied"]
    u = meta["nonflat"]+meta["constant"]
    require(h <= min(g, u) and u <= 32*h and u <= meta["nnz"] <= 64*u,
            "inconsistent nonzero counts")
    if method == "csr":
        require(not mul["work_read_B"] and mul["arena_read_B"] >= 4*(m+meta["nnz"]),
                "csr traffic")
        return
    require(mul["work_read_B"] == (132 if method == "blocks4" else 128)*u,
            "masked right traffic")
    if not u:
        return
    block, setup, branches = {"blocks4": (86, 56, 6), "blocks8": (83, 46, 4),
                              "view8": (85, 40, 3)}[method]
    insns = 81+int(method == "blocks4")+11*(m+g)+setup*h+block*u
    require(mul["insns"] == insns and mul["bcc"] == 10 + 2*m + 3*g + branches*h + u,
            "unexpected bitmap arithmetic")


def price(group):
    first = next(iter(next(iter(group.values())).values()))
    indexed = "signed" in first
    bitmap = "occupied" in first
    meta = {k: first[k] for k in META + (MORE if indexed else []) + (["occupied"] if bitmap else [])}
    m, k, total, live = (meta[z] for z in ("m", "k", "blocks", "nonflat"))
    require(0 < m and 0 < k <= 131071 and total == m*((k+63)//64) and
            live <= total and live <= meta["nnz"] <= m*k, "invalid matrix sizes")
    require(all(re.fullmatch("[0-9a-f]{64}", meta[z]) for z in ("inputs", "answer")), "digest")
    if indexed:
        require(meta["signed"] in (0, 1) and live+meta["constant"] <= total, "indexed bounds")
    expected = configurations(meta)
    require(group.keys() == expected.keys(), "method set")
    for data in group.values():
        require(data.keys() == set(layout.PHASES), "incomplete phases")
        require(all(r[z] == meta[z] for r in data.values() for z in meta), "input changed")
    products = []
    for key, data in sorted(group.items()):
        method, skip, offset, right = key
        left, prep, mul = (data[z] for z in layout.PHASES)
        space, work, _, _, _, arena = expected[key]
        require(left["arena_B"] == arena and not prep["arena_B"] and not mul["arena_B"] and
                all((r["retained_B"], r["work_B"]) == (space, work) for r in data.values()),
                "retained, work or arena bytes")
        if method in cases.MASK_LAYOUTS:
            bitmap_counts(meta, method, mul)
        elif method == "unrolled":
            require(left["insns"] == prep["insns"] == 1 and not mul["work_read_B"], "plain control")
        elif method in ("bytes", "natural"):
            require(mul["work_read_B"] == 128*total, "byte control")
            if bitmap:
                require(mul["insns"] == 70+32*m+78*total, "byte dispatch")
        elif method == "signed":
            require(mul["work_read_B"] == 128*total+4, "global correction")
            if bitmap:
                require(mul["insns"] == 77+36*m+77*total, "signed dispatch")
        elif method == "index":
            require(mul["work_read_B"] == 132*live+4*meta["constant"], "indexed right reads")
            base = group["index", 0, 0, right]["mul"]
            require(all(mul[z] == base[z] for z in ("insns", "loads", "stores", "read_B",
                    "write_B", "bcc", "taken", "flips", "model_mispredict")), "index layout")
        else:
            used = live if skip else total
            require(mul["work_read_B"] == 128*used + 4*total and
                    mul["arena_read_B"] >= 32*used+4*total, "vector traffic")
            base = group["separate", skip, 0, right]["mul"]
            require(all(mul[z] == base[z] for z in ("insns", "loads", "stores", "read_B",
                    "write_B", "bcc", "taken", "flips", "model_mispredict")), "layout changed arithmetic")
            if skip:
                direct = group[method, 0, 0 if indexed else offset, right]
                full, flat = direct["mul"], total-live
                require(mul["insns"] - full["insns"] == 2*total - 78*flat and
                        mul["bcc"] - full["bcc"] == total and
                        full["arena_read_B"] - mul["arena_read_B"] == 32*flat, "skip delta")
                require(all(left[z] == direct["left"][z] and prep[z] == direct["right"][z]
                            for z in ("insns", "read_B", "write_B")), "unequal preparation")
        fresh = prep["insns"]+mul["insns"]
        products.append(dict(meta, **dict(zip(CONFIG, key)), retained_B=space, work_B=work,
                             arena_B=arena, out_B=m*4, left_insns=left["insns"],
                             right_insns=prep["insns"], mul_insns=mul["insns"],
                             fresh_insns=fresh, first_insns=left["insns"]+fresh, **counts(mul),
                             **{z: mul[z] for z in probe.DETAIL}))
    refs = (("natural", "view8", "blocks8", "csr") if bitmap else
            ("bytes", "natural", "unrolled") if indexed else ("bytes",))
    for row in products:
        for method in refs:
            reference = group[method, int(method in cases.MASK_LAYOUTS), 0, row["right_offset"]]
            advantage = reference["right"]["insns"]+reference["mul"]["insns"]-row["fresh_insns"]
            # 0 means a fresh product is no cheaper. The control is also zero.
            row["reuse_vs_"+method] = (max(1, 1+(row["left_insns"]-reference["left"]["insns"])//advantage)
                                       if advantage > 0 else 0)
        yield row


def render(stream, complete=False, verify_inputs=False, indexed=False, bitmap=False):
    indexed = bitmap or indexed
    groups = read(stream, indexed, bitmap)
    totals = MASK_TOTALS if bitmap else INDEX_TOTALS if indexed else TOTALS
    if complete:
        require(collections.Counter(s for s, _ in groups) == totals, "missing suite or case")
    if verify_inputs:
        for suite in totals:
            for problem in cases.problems(suite):
                _, expected = problem.encode(indexed, bitmap)
                key = suite, expected["case"]
                require(key in groups, f"missing input {key}")
                raw = next(iter(next(iter(groups[key].values())).values()))
                require(all(raw[k] == v for k, v in expected.items()), f"input replay {key}")
    buf = io.StringIO()
    writer = None
    identical = set()
    for key in sorted(groups):
        for r in price(groups[key]):
            if r["suite"] == "permutation":
                identical.add(tuple(r[k] for k in ("m", "k", "nnz", "answer")))
            if writer is None:
                writer = csv.DictWriter(buf, list(r), lineterminator="\n")
                writer.writeheader()
            writer.writerow(r)
    require(len(identical) <= 1, "permutations changed answers or nnz")
    return buf.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    modes = p.add_mutually_exclusive_group()
    modes.add_argument("--indexed", action="store_true")
    modes.add_argument("--bitmap", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.dir is None:
        args.dir = MASKED if args.bitmap else INDEXED if args.indexed else DEFAULT
    with (args.dir / "unified.csv").open(newline="") as stream:
        text = render(stream, complete=True, verify_inputs=args.verify_inputs,
                      indexed=args.indexed, bitmap=args.bitmap)
    out = args.dir / "summary.csv"
    if args.check:
        require(out.read_text() == text, "stale summary")
    else:
        out.write_text(text)


if __name__ == "__main__":
    main()
