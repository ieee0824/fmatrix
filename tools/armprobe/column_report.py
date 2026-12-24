"""Audit fresh-right experiments and report strict reuse thresholds."""
import argparse
import collections
import csv
import io
import json
from pathlib import Path
import sys

if __package__:
    from . import columns, report
else:
    import columns
    import report

DEFAULT = report.DEFAULT.parent / "columns"
MASKS = DEFAULT.parent / "masks"
require = report.require
KEYS = "suite case kind m k n w".split()
PHASE = "method phase retained_B work_B arena_B".split()
STATS = "together split tables exceptions".split()
COUNTERS = report.ROW[report.ROW.index("insns"):]
TEXT = {"suite", "case", "kind", "method", "phase"}
RAW = {"unrolled", "unrolled-pairs", "bytes", "byte-pairs"}
IDS = {v: k for k, v in (columns.METHODS | columns.MASK_METHODS).items()}
SPARSE_STATS = ["terms", "cuts"]


def group(stream):
    reader = csv.DictReader(stream)
    require(reader.fieldnames in [KEYS+PHASE+stats+COUNTERS
                                  for stats in ([], STATS[:3], STATS, STATS+SPARSE_STATS)],
            "wrong raw columns")
    cases = collections.defaultdict(dict)
    for line, row in enumerate(reader, 2):
        try:
            require(None not in row and all(row.values()), "missing or extra data")
            require(("terms" in row) == row["suite"].startswith("mask-"), "wrong sparse schema")
            for name in row.keys()-TEXT:
                require(row[name].isascii() and row[name].isdecimal(), f"invalid {name}")
                row[name] = int(row[name])
            for name in STATS:
                row.setdefault(name, 0)
            report.counts(row)
            case = cases[row["suite"], row["case"]]
            pair = row["method"], row["phase"]
            require(pair not in case, f"duplicate {pair}")
            case[pair] = row
        except ValueError as e:
            raise ValueError(f"line {line} {e}") from e
    require(cases, "empty file")
    return cases


def check_storage(c, row):
    name = row["method"]
    code = IDS[name]
    m, k, n, w = c.m, c.k, c.n, c.w
    q = columns.LIMITS.get(code, 512 >> w)
    panels = (k+q-1)//q
    retained = row["retained_B"]
    work = 0
    if code in columns.MASK_GROUPS:
        g = columns.MASK_GROUPS[code]
        entries = 2048 if code == "w" else 4096
        span = entries if g == 1 else g*(entries >> g)
        terms, cuts = row["terms"], row["cuts"]
        require(cuts <= terms <= min(m*k, 257*cuts), "terms per chunk")
        size = 2*terms+4*cuts+4*m*((k+span-1)//span)
        work = 4*min(k, span) if g == 1 else 4*((min(k, span)+g-1)//g)*(1 << g)
        if code in columns.DUAL:
            work *= 2
    elif name in RAW:
        size = m*k
        if name.endswith("-pairs"):
            work = 4*min(k, q)
        if name == "unrolled" and n > 2:
            work = 4*((2*k+3)//4)
    elif name in ("lowbit", "lowbit2", "vector"):
        size = ((m+7)//8)*w*((k+15)//16)*16 + 4*m
    elif name == "csr":
        require(retained % 4 == 0 and m <= retained//4 <= m*(k+1), "CSR size")
        size = retained
    else:
        work = (128 if code in "ab" else 1024)*((min(k, q)+7)//8)
        size = m*w*((k+7)//8)
        if code in "FMHKEIJX":
            size += 2*m*panels
        if code in "HKIJX":
            size += 4*panels
        if code in "KJX":
            size += ((1 << w)-1)*panels
        if code == "X":
            size += 6*((1 << w)+1)*panels
    require(size == retained and work == row["work_B"], f"{name} storage")
    if code not in columns.MASK_GROUPS:
        require(not (row.get("terms") or row.get("cuts")), "unexpected sparse counts")
    a, b, t, e = (row[v] for v in STATS)
    if code not in columns.TREES | columns.FOUR:
        require(not (a or b or t or e), "unexpected panel counters")
        return
    require(e <= a and (not e or code == "X"), "exception count")
    need = n//4 + int(n % 4 == 3 and code in columns.TREES)
    groups = (k+7)//8
    require(need*panels <= a+b <= need*(groups if code == "G" else panels), "panel count")
    tail = (n % 4+1)//2 if code in columns.FOUR else int(n % 4 in (1, 2))
    minimum = (need+tail)*groups
    require(minimum+b <= t <= minimum+min(need*groups, b*(q//8)), "table count")
    if code != "G" and (k % q == 0 or k < q):
        require(t == minimum+b*min(groups, q//8), "full-panel table count")


def product_rows(case, complete):
    metadata = {k: next(iter(case.values()))[k] for k in KEYS}
    c = columns.Case(*(metadata[k] for k in ("w", "m", "k", "n", "kind")))
    require(c.w in (1, 2, 4) and min(c.m, c.k, c.n) > 0 and
            c.k <= 0x7fffffff >> (c.w+6) and c.name == metadata["case"], "shape or label")
    require(all(all(r[k] == v for k, v in metadata.items()) for r in case.values()),
            "inconsistent metadata")
    methods = {name for name, phase in case if phase == "fresh"}
    suite = metadata["suite"]
    allowed = {columns.available(suite)[k] for k in c.methods(None, suite)}
    extra = SPARSE_STATS if suite.startswith("mask-") else []
    require(methods and methods <= allowed, "missing or inapplicable methods")
    if complete:
        expected = allowed if complete is True else allowed.intersection(complete)
        require(methods == expected, f"incomplete methods {methods ^ expected}")
    require({(m, p) for m in methods for p in ("left", "fresh")} == case.keys(), "phase mismatch")
    for method in sorted(methods):
        left, fresh = (case[method, phase] for phase in ("left", "fresh"))
        require(all(left[k] == fresh[k] for k in STATS+extra+["work_B", "retained_B"]), "phase metadata")
        check_storage(c, fresh)
        require(not left["dst_read_B"] and not left["dst_write_B"], "early output")
        require(fresh["dst_write_B"] >= 4*c.m*c.n, "incomplete output")
        require(bool(fresh["arena_B"]) == (method in ("lowbit", "lowbit2")), "unexpected fresh allocation")
        if method in RAW:
            require(left["insns"] == 1 and not left["arena_B"], "raw preparation")
        else:
            require(left["arena_B"] >= left["retained_B"], "missing left arrays")
        keep = ("method", "retained_B", "work_B", *STATS, *extra)
        yield dict(**metadata, **{k: fresh[k] for k in keep}, left_insns=left["insns"],
                   fresh_insns=fresh["insns"], first_insns=left["insns"]+fresh["insns"],
                   out_B=4*c.m*c.n, fresh_arena_B=fresh["arena_B"],
                   stack_B=fresh["stack_read_B"]+fresh["stack_write_B"], **report.counts(fresh))


def strict_reuse(row, control):
    """First positive count after which a win persists. Zero means no such count."""
    saved = control["fresh_insns"]-row["fresh_insns"]
    cost = row["left_insns"]-control["left_insns"]
    if saved <= 0:
        return int(saved == 0 and cost < 0)
    return max(1, cost//saved + 1)


def summarize(stream, complete=False):
    for key, case in group(stream).items():
        try:
            data = list(product_rows(case, complete))
            raw = [r for r in data if r["method"] in RAW]
            require(raw, "no byte control")
            by_name = {r["method"]: r for r in data}
            if "memo4" in by_name and "basis4" in by_name:
                require(all(by_name["memo4"][k] == by_name["basis4"][k]
                            for k in ("terms", "cuts", "retained_B", "work_B", "fresh_insns")),
                        "packing cache changed the product path")
            if "sparse-pairs" in by_name:
                nnz = by_name["sparse-pairs"]["terms"]
                if "csr" in by_name:
                    csr = by_name["csr"]
                    require(csr["retained_B"] == 4*(nnz+csr["m"]), "CSR nonzeros")
                for g in ("4", "8"):
                    opt, equal = by_name.get("basis"+g), by_name.get("distinct"+g)
                    if opt and equal:
                        require(opt["cuts"] == equal["cuts"] and
                                opt["terms"] <= equal["terms"] <= nnz, "mask optimum")
                for a, b in [("dual-direct", "sparse-pairs"), ("dual4", "basis4"), ("dual8", "basis8")]:
                    if a in by_name and b in by_name:
                        require(all(by_name[a][k] == by_name[b][k] for k in ("terms","cuts","retained_B")),
                                "changed input in two-pair control")
        except ValueError as e:
            raise ValueError(f"{key} {e}") from e
        baseline = min(raw, key=lambda r: r["fresh_insns"])
        best = min(r["fresh_insns"] for r in data)
        first = min(r["first_insns"] for r in data)
        for r in data:
            if "terms" in r and "csr" in by_name:
                r["reuse_vs_csr"] = strict_reuse(r, by_name["csr"])
            yield dict(**r, byte_control=baseline["method"], reuse_vs_byte=strict_reuse(r, baseline),
                       min_fresh=int(r["fresh_insns"] == best), min_first=int(r["first_insns"] == first))


def render(directory):
    index = json.loads((directory / "runs.json").read_text())
    seen, corpus = {}, []
    suites = set()
    for filename, job in index.items():
        suites.update(job["products"])
        try:
            require(set(job["use"]) <= job["products"].keys(), "nonexistent suite")
            with (directory / filename).open(newline="") as stream:
                data = list(summarize(stream, complete=job.get("complete", False)))
            require(collections.Counter(r["suite"] for r in data) == job["products"],
                    "wrong product counts")
            if job["methods"]:
                require(set(job["methods"].split(",")) == {r["method"] for r in data},
                        "unexpected methods")
            for suite in job["use"]:
                require(suite not in seen, "mixed runs")
                seen[suite] = filename
                rows = [r for r in data if r["suite"] == suite]
                require({r["case"] for r in rows} == {c.name for c in columns.suites(suite)},
                        "incomplete inputs")
                corpus.extend(dict(file=filename, **r) for r in rows)
        except ValueError as e:
            raise ValueError(f"{filename} {e}") from e
    require(corpus and suites == seen.keys(), "missing final suites")
    result = io.StringIO()
    writer = csv.DictWriter(result, list(corpus[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(sorted(corpus, key=lambda r: (r["suite"], r["case"], r["method"])))
    return result.getvalue()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path)
    parser.add_argument("--masks", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    args.dir = args.dir or (MASKS if args.masks else DEFAULT)
    output = render(args.dir)
    if args.check:
        require(output.encode() == (args.dir / "summary.csv").read_bytes(), "stale summary")
    else:
        sys.stdout.write(output)


if __name__ == "__main__":
    main()
