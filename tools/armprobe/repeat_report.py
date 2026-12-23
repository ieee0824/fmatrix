"""Price a fixed A once, and each fresh B only for methods that read it."""
import argparse
import collections
import csv
import io
from pathlib import Path

if __package__:
    from .report import ROW, counts, require
else:
    from report import ROW, counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "repeat"
HEADER = "suite case m k n za zb source".split() + ROW
RAW_LEFT = {"dense", "one-right", "table"}
RAW_RIGHT = {"dense", "one-left"}
HELD = {"one-left", "table", "position", "overlap", "stream"}
BOTH = {"position", "overlap", "word-lift", "stream", "scaled"}
PANELS = {"panel24": 24, "panel48": 48, "panel96": 96, "panel192": 192, "visit48": 48}


def panel_size(count, owners, width):
    if owners <= width:
        return 16*(count + min(owners, count)), 16*(count + min(owners, count))
    offsets = 4*((owners+width-1)//width)
    return 16*count+offsets, 16*(count+min(owners, count))+offsets


def read(stream):
    reader = csv.DictReader(stream)
    require(reader.fieldnames == HEADER, "wrong series columns")
    series = collections.defaultdict(lambda: collections.defaultdict(dict))
    for line, row in enumerate(reader, 2):
        try:
            require(None not in row and all(row.values()), "missing field")
            for k in set(HEADER) - {"suite", "case", "source", "method", "phase"}:
                require(row[k].isascii() and row[k].isdecimal(), f"invalid {k}")
                row[k] = int(row[k])
            key = (row["method"], row["phase"])
            case = series[row["suite"]][row["case"]]
            require(key not in case, "duplicate phase")
            counts(row)
            if row["phase"] == "mul":
                require(not row["arena_B"] and row["dst_write_B"] >= 8*row["m"]*row["n"],
                        "output coverage or allocation")
            else:
                require(not row["dst_read_B"] and not row["dst_write_B"], "early output")
            case[key] = row
        except ValueError as e:
            raise ValueError(f"line {line} {e}") from e
    require(series, "empty series")
    return series


def price(suite, inputs):
    require("shared" in inputs and len(inputs) > 1, "missing fixed or fresh operand")
    shared = inputs["shared"]
    require(("left", "input") in shared, "missing left input")
    lhs = shared["left", "input"]
    m, k, za, source = (lhs[x] for x in ("m", "k", "za", "source"))
    require(0 < m < 2**31 and 0 < k < 2**31 and 0 < za <= m*k and
            source in ("marks", "dense"), "invalid left shape")
    methods = BOTH | (RAW_LEFT | RAW_RIGHT if source == "dense" else set())
    panels = set(PANELS) if any(x in PANELS for x, _ in shared) else set()
    methods |= panels
    expected = {("left", "input")} | {(x, "prepare-left") for x in methods & (HELD | panels)}
    require(shared.keys() == expected, "fixed phases")
    fixed_keys = ("m", "k", "za", "source")
    for name, case in inputs.items():
        require(all(all(row[f] == lhs[f] for f in fixed_keys) for row in case.values()),
                "inconsistent fixed input")
        if name == "shared":
            require(all(not row["n"] and not row["zb"] and not row["work_B"]
                        for row in case.values()), "unexpected shared dimensions")
            require(case["stream", "prepare-left"]["retained_B"] == 16*(za+min(m, za)),
                    "left stream size")
            if source == "dense":
                require(case["table", "prepare-left"]["retained_B"] == 8*m*k, "table size")
            for method in panels:
                lo, hi = panel_size(za, m, PANELS[method])
                size = case[method, "prepare-left"]["retained_B"]
                require(lo <= size <= hi and (size-lo) % 16 == 0, "left panel size")
            continue
        expected = {("right", "input"), ("stream", "prepare-right")}
        expected.update((x, "prepare-right") for x in panels)
        expected.update((x, y) for x in methods for y in ("prepare", "mul"))
        require(case.keys() == expected, f"fresh phases {name}: {case.keys() ^ expected}")
        rhs = case["right", "input"]
        n, zb = rhs["n"], rhs["zb"]
        require(0 < n < 2**31 and 0 < zb <= k*n and
                all((r["n"], r["zb"]) == (n, zb) for r in case.values()), "right shape")
        require(not case["stream", "prepare"]["arena_B"] and
                case["stream", "prepare-right"]["retained_B"] == 16*(zb+min(n, zb)) and
                case["stream", "mul"]["work_B"] == 32*(m+n+2) and
                case["stream", "mul"]["retained_B"] ==
                case["stream", "prepare-right"]["retained_B"] +
                shared["stream", "prepare-left"]["retained_B"], "stream join")
        for method in methods:
            p, q = (case[method, phase] for phase in ("prepare", "mul"))
            require(all(p[f] == q[f] for f in ("retained_B", "work_B")), "plan storage")
            if method in panels:
                width = PANELS[method]
                lo, hi = panel_size(zb, n, width)
                size = case[method, "prepare-right"]["retained_B"]
                rows, cols = min(m, width), min(n, width)
                work = 32*(rows+cols+2)+4*rows*cols
                if method == "visit48":
                    work += 8*(n+rows)
                require(lo <= size <= hi and (size-lo) % 16 == 0 and not p["arena_B"] and
                        p["retained_B"] == shared[method, "prepare-left"]["retained_B"] + size
                        and p["work_B"] == work, "panel join")
    for method in sorted(methods):
        base = 0 if method in RAW_LEFT else lhs["insns"]
        left_bytes = 4*m*k if method in RAW_LEFT else lhs["retained_B"]
        if method in HELD | panels:
            build = shared[method, "prepare-left"]
            base += build["insns"]
            left_bytes = build["retained_B"]
        for name, case in inputs.items():
            if name == "shared":
                continue
            rhs = case["right", "input"]
            pre, mul = case[method, "prepare"], case[method, "mul"]
            prepare = pre["insns"]
            if method == "stream" or method in panels:
                prepare += case["stream", "prepare-right"]["insns"]
            read_b = 0 if method in RAW_RIGHT else rhs["insns"]
            fresh = read_b + prepare + mul["insns"]
            yield dict(suite=suite, case=name, source=source, method=method, m=m, k=k, n=rhs["n"],
                       left_B=left_bytes, left_once_insns=base, right_insns=read_b,
                       prepare_insns=prepare, mul_insns=mul["insns"], fresh_insns=fresh,
                       plan_B=mul["retained_B"], work_B=mul["work_B"], out_B=8*m*rhs["n"],
                       **counts(mul))


def render(stream):
    data, rows = [], []
    for suite, cases in read(stream).items():
        items = list(price(suite, cases))
        data.extend(items)
        totals = []
        for method in sorted({x["method"] for x in items}):
            parts = [x for x in items if x["method"] == method]
            first = parts[0]
            left = first["left_once_insns"]
            fresh = sum(p["fresh_insns"] for p in parts)
            totals.append(dict(suite=suite, method=method, products=len(parts),
                               outputs=sum(p["out_B"]//8 for p in parts),
                               left_once_insns=left, fresh_insns=fresh, total_insns=left+fresh,
                               mul_insns=sum(p["mul_insns"] for p in parts),
                               left_B=first["left_B"], max_plan_B=max(p["plan_B"] for p in parts),
                               max_work_B=max(p["work_B"] for p in parts),
                               mul_cold_B=sum(p["cold_B"] for p in parts)))
        rows.extend(sorted(totals, key=lambda r: r["total_insns"]))

    def table(values):
        buf = io.StringIO()
        writer = csv.DictWriter(buf, list(values[0]), lineterminator="\n")
        writer.writeheader()
        writer.writerows(values)
        return buf.getvalue()
    return table(data), table(rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=DEFAULT)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    with (args.dir / "unified.csv").open(newline="") as f:
        data, series = render(f)
    for name, text in (("products.csv", data), ("summary.csv", series)):
        path = args.dir / name
        if args.check:
            require(path.read_text() == text, f"stale {path}")
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
