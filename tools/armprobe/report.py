"""Validate paired corner CSVs and price each method from the input it needs."""
import argparse
import collections
import csv
import io
import json
from pathlib import Path
import sys


DEFAULT = Path(__file__).resolve().parents[2] / "results" / "armprobe"
KEYS = "suite case m k n za zb source oracle s r v d".split()
ROW = """method phase retained_B work_B arena_B insns loads stores read_B write_B
         stack_read_B stack_write_B dst_read_B dst_write_B l1_rmiss l1_wmiss
         l1_dirty_evictions l1_dirty_end""".split()
TEXT = {"suite", "case", "source", "oracle", "method", "phase"}
RAW_GAPS = {"gaps", "gap-rows", "unit"}
METHODS = set("""degree rows span switch point position stars overlap word word-run word-add word-lift scaled scaled-go unpacked scaled-runs stream
                 dense one-left one-right""".split()) | RAW_GAPS


def require(ok, why):
    if not ok:
        raise ValueError(why)


def counts(row):
    """Logical bytes and a cold write-back model, not bus transactions."""
    require(row["insns"] > 0, "empty instruction count")
    for op, key in [("loads", "read"), ("stores", "write")]:
        total = row[f"{key}_B"]
        require(row[op] <= total <= 8 * row[op], f"{op} size")
        require(row[f"stack_{key}_B"] + row[f"dst_{key}_B"] <= total, f"{key} subregion")
    dirty = row["l1_dirty_evictions"] + row["l1_dirty_end"]
    fills = row["l1_rmiss"] + row["l1_wmiss"]
    require(row["l1_dirty_end"] <= 512 and dirty <= min(fills, row["stores"]),
            "dirty line count")
    require(row["l1_wmiss"] <= row["stores"] and row["l1_rmiss"] <= row["loads"],
            "cache misses exceed accesses")
    return dict(access_B=row["read_B"] + row["write_B"], fills=fills,
                cold_B=32*(fills+dirty))


def group(stream):
    reader = csv.DictReader(stream)
    headers = [KEYS + extra + ROW for extra in ([], ["p", "rank"], ["p", "rank", "changes"],
                "p rank changes factor shear bits packed updates".split())]
    require(reader.fieldnames in headers, "wrong raw columns")
    cases = collections.defaultdict(dict)
    for line, r in enumerate(reader, 2):
        try:
            require(None not in r and all(r.values()), "missing or extra data")
            for name in r.keys()-TEXT:
                require(r[name].isascii() and r[name].isdecimal(), f"invalid {name}")
                r[name] = int(r[name])
            counts(r)
            case = cases[(r["suite"], r["case"])]
            pair = r["method"], r["phase"]
            require(pair not in case, f"duplicate {pair}")
            case[pair] = r
        except ValueError as e:
            raise ValueError(f"line {line} {e}") from e
    require(cases, "empty file")
    return cases


def structural(row):
    m, k, n, a, b, s, r, v, d = (row[x] for x in "m k n za zb s r v d".split())
    require(0 < min(m, k, n) and max(m, k, n) < 2**31, "shape")
    require(a <= m*k and b <= k*n and d <= min(k, b), "marks or positions")
    require(s <= min(a*n, b*m) and v <= min(2*s+2*m*n, 2*r+8*m*n), "visit bound")
    if "p" in row:
        require(row["rank"] <= min(row["p"], s) and
                v <= min(3*row["p"], 4*row["rank"]), "intersection bound")
    if "changes" in row:
        require(row["changes"] <= a+b+m+n, "uncollapsed changes")
    if "updates" in row:
        require(row["factor"] <= 30 and 1 << row["factor"] <= k and row["shear"] <= k,
                "invalid common scale")
        require(row["bits"] in (0, 16, 32) and row["packed"] in (0, 1) and
                (row["bits"] == 0) == (row["updates"] == 0) and
                (row["bits"] != 16 or row["packed"] == 1) and
                (row["bits"] != 0 or row["packed"] == 0) and row["updates"] <= a+b+m+n,
                "invalid determinant encoding")
    require((row["source"], row["oracle"]) in {
        ("dense", "ikj"), ("dense", "suffix"), ("marks", "closed"), ("marks", "pairs")
    }, "source or oracle")


def product_rows(case):
    first = next(iter(case.values()))
    metadata = {k: v for k, v in first.items() if k not in ROW}
    structural(metadata)
    require(all(all(r[k] == v for k, v in metadata.items()) for r in case.values()),
            "inconsistent metadata")
    methods = {name for name, phase in case if phase == "mul"}
    require(methods and methods <= METHODS, f"unknown or missing methods {methods-METHODS}")
    expected = {(name, phase) for name in methods for phase in ("mul", "prepare")}
    expected.update({("left", "input"), ("right", "input")})
    if "stream" in methods:
        expected.update({("stream", "prepare-left"), ("stream", "prepare-right")})
    require(expected == case.keys(), f"phase mismatch {expected ^ case.keys()}")
    m, k, n = (metadata[x] for x in ("m", "k", "n"))
    for key, row in case.items():
        if key[1] != "mul":
            require(row["dst_read_B"] == row["dst_write_B"] == 0, "early output access")
    for method in sorted(methods):
        pre, mul = (case[method, phase] for phase in ("prepare", "mul"))
        require(not mul["arena_B"] and mul["dst_write_B"] >= 8*m*n, "product bounds")
        require(all(pre[x] == mul[x] for x in ("retained_B", "work_B")), "memory mismatch")
        preparation = pre["insns"]
        if method == "stream":
            require(pre["arena_B"] == 0, "join allocated")
            total = 0
            for side, length, changes in (("left", m, metadata["za"]), ("right", n, metadata["zb"])):
                step = case[method, "prepare-" + side]
                size = 16*(changes + min(length, changes))
                require(step["retained_B"] == size <= step["arena_B"] and not step["work_B"],
                        "stream side storage")
                total += size
                preparation += step["insns"]
            require(total == mul["retained_B"] and
                    mul["work_B"] == (32*(m+n+2) if metadata["za"] and metadata["zb"] else 0),
                    "stream storage")
        if method == "position":
            require(mul["work_B"] == 8*metadata["d"] and not mul["dst_read_B"], "position workspace")
        if method in {"word", "word-run", "word-add", "word-lift"} and "changes" in metadata:
            require(mul["retained_B"] == 12*metadata["changes"], "word storage")
        if method in {"scaled", "scaled-go", "unpacked", "scaled-runs"}:
            require("updates" in metadata, "missing scaled controls")
            updates = metadata["updates"]
            packed = method != "unpacked" and metadata["packed"]
            terms = (8 if packed else 12) * updates
            require(bool(updates) == bool(metadata["za"] and metadata["zb"]) and
                    mul["work_B"] == (24*(m+n+4) if updates else 0) and
                    mul["retained_B"]-terms in (0, m+n+2 if updates else 0), "scaled storage")
        if method in RAW_GAPS:
            require(metadata["suite"] == "gaps" and mul["retained_B"] == 4*(m+n), "raw gaps")
        if method in RAW_GAPS | {"dense", "one-left", "one-right"}:
            require(metadata["source"] == "dense", "unavailable input")
        sides = {"dense": (), "one-right": ("right",), "one-left": ("left",)}.get(
            method, () if method in RAW_GAPS else ("left", "right"))
        read = sum(case[side, "input"]["insns"] for side in sides)
        start = "gaps" if method in RAW_GAPS else metadata["source"]
        yield dict(method=method, start=start, input_insns=read,
                   prepare_insns=preparation, mul_insns=mul["insns"],
                   first_insns=read+preparation+mul["insns"],
                   retained_B=mul["retained_B"], work_B=mul["work_B"], out_B=8*m*n,
                   dst_read_B=mul["dst_read_B"], dst_write_B=mul["dst_write_B"],
                   **counts(mul))


def summarize(stream):
    for key, case in group(stream).items():
        try:
            products = list(product_rows(case))
        except ValueError as e:
            raise ValueError(f"{key} {e}") from e
        for r in products:
            peers = [x for x in products if x["start"] == r["start"]]
            yield dict(suite=key[0], case=key[1], **r,
                       min_mul=int(r["mul_insns"] == min(x["mul_insns"] for x in products)),
                       min_first=int(r["first_insns"] == min(x["first_insns"] for x in peers)))


def report(directory):
    runs = json.loads((directory / "runs.json").read_text())
    data, seen, metadata = [], set(), {}
    for filename, job in runs.items():
        try:
            with (directory / filename).open(newline="") as f:
                rows = list(summarize(f))
            actual = collections.Counter(r["suite"] for r in rows)
            require(actual == job["products"], f"missing products, got {actual}")
            require(set(job["use"]) <= actual.keys(), "nonexistent suite selected")
            for r in rows:
                key = r["suite"], r["case"]
                if r["suite"] not in job["use"]:
                    continue
                require(metadata.setdefault(key, filename) == filename, "mixed runs in a case")
                seen.add(r["suite"])
                data.append(dict(file=filename, **r))
        except ValueError as e:
            raise ValueError(f"{filename} {e}") from e
    require(data and seen == {s for run in runs.values() for s in run["products"]},
            "missing final suites")
    out = io.StringIO()
    w = csv.DictWriter(out, list(data[0]), lineterminator="\n")
    w.writeheader()
    w.writerows(sorted(data, key=lambda r: (r["suite"], r["case"], r["method"])))
    return out.getvalue()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=DEFAULT)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    output = report(args.dir)
    if args.check:
        require(output.encode() == (args.dir / "summary.csv").read_bytes(), "stale summary")
    else:
        sys.stdout.write(output)


if __name__ == "__main__":
    main()
