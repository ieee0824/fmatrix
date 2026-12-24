"""Check the shared cost of the gather/scatter change across all formats."""
import argparse
import collections

if __package__:
    from . import product_delta as delta, product_report as report
    from .report import require
else:
    import product_delta as delta
    import product_report as report
    from report import require

BEFORE = "product-ends"
AFTER = "product-copy"
COMMON = ("insns", "loads", "stores", "read_B", "write_B", "stack_read_B", "stack_write_B",
          "bcc", "taken", "arena_read_B", "work_read_B")


def compare(a, b):
    require(a.keys() == b.keys(), "wrong inputs")
    out = []
    for key in sorted(a):
        report.summarize(a[key])
        report.summarize(b[key])
        expected = None
        for name in report.pc.NAMES:
            x, y = a[key][name], b[key][name]
            left = {k for k, v in x["left"].items() if y["left"][k] != v}
            require(left <= delta.CACHE, f"changed packing: {left}")
            p, q = x["fresh"], y["fresh"]
            diff = {k: p[k]-q[k] for k in COMMON}
            if expected is None:
                expected = diff
            require(expected == diff, f"nonuniform copy cost: {key} {name}")
            require(not diff["work_read_B"], "different amount of work read")
            if p["n"] == 4:
                # The changed caller frame can move stack lines relative to
                # the fixed data buffers, even along the four-column path.
                changed = {k for k, v in p.items() if q[k] != v}
                require(changed <= delta.CACHE, "changed no-copy work")
        meta = {k: p[k] for k in ("suite", "case", "m", "k", "n")}
        out.append(dict(meta, panels=(p["n"]+3)//4, remainder=p["n"] % 4, **expected))
    return report.panel_cost.csv_report(out)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    a, b = delta.load(BEFORE), delta.load(AFTER)
    require(collections.Counter(s for s, _ in a) == report.pc.TOTALS, "missing input")
    buf = compare(a, b)
    dest = report.DEFAULT.parent/AFTER/"savings.csv"
    if args.check:
        require(dest.read_text() == buf, "stale panel copy comparison")
    else:
        dest.write_text(buf)


if __name__ == "__main__":
    main()
