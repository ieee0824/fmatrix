"""Compare preparation for two address encodings and solve all reuse intervals."""
import argparse
import collections
import csv
import io

if __package__:
    from . import panel4_report as pr
else:
    import panel4_report as pr

FUSED = pr.DEFAULT.parent/"panel4-fused"
SCALED = ("four-index", "four-offset1", "four-offset2", "four-offsetshared")
CONTROLS = ("four-csr", "four-index", "four-dense", "four-tight")
PAIRS = tuple(x for x in pr.cases.OFFSETS if x.startswith("four-") and x not in CONTROLS)


def intervals(prices):
    """Exact integer lower envelope of L + n*F, resolving ties by F then name."""
    start = 1
    while True:
        def score(name):
            left, fresh = prices[name]
            return (left+fresh*start, fresh, name)
        pick = min(prices, key=score)
        left, fresh = prices[pick]
        # Only a strictly lower slope can ever displace this winner.
        steps = [-((left-x)//(fresh-y)) for x, y in prices.values() if y < fresh]
        stop = min(steps) if steps else 0
        pr.require(stop == 0 or stop > start, "nonincreasing reuse breakpoint")
        yield start, stop-1 if stop else 0, pick
        if stop == 0:
            break
        start = stop


def read(directory):
    with (directory/"unified.csv").open() as stream:
        return pr.read(stream, pr.cases.OFFSETS)


def csv_report(lines):
    buf = io.StringIO()
    writer = csv.DictWriter(buf, list(lines[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(lines)
    return buf.getvalue()


def compare(before, after):
    pr.require(before.keys() == after.keys(), "changed case list")
    deltas, costs = [], []
    for suite, case in sorted(before):
        a, b = (side[suite, case] for side in (before, after))
        prices = {}
        for mode in pr.cases.OFFSETS:
            prev, curr = a[mode], b[mode]
            pr.require(prev.keys() == curr.keys(), "changed phases")
            for phase, col in prev:
                if phase != "left":
                    pr.require(prev[phase, col] == curr[phase, col], f"changed execution {case} {mode}")
            x, y = prev["left", 0], curr["left", 0]
            for k in pr.META + list(pr.cases.EXTRAS) + ["retained_B", "arena_B", "records", "work_B"]:
                pr.require(x[k] == y[k], "changed identity/space")
            reads = x["arena_read_B"]-y["arena_read_B"]
            pr.require(reads == (8+12*x["records"] if mode in SCALED else 0), "incorrect arena delta")
            if mode in SCALED:
                deltas.append(dict(suite=suite, case=case, method=mode, records=x["records"],
                                   old_left=x["insns"], new_left=y["insns"],
                                   saved=x["insns"]-y["insns"], arena_read_saved=reads,
                                   fresh=curr["fresh", 0]["insns"]))
            prices[mode] = (y["insns"], curr["fresh", 0]["insns"])
        for kind, names in [("control", CONTROLS), ("paired", PAIRS), ("all", pr.cases.OFFSETS)]:
            by = {name: prices[name] for name in names}
            for lo, hi, name in intervals(by):
                left, fresh = by[name]
                costs.append(dict(suite=suite, case=case, subset=kind, first=lo, last=hi,
                                  method=name, left=left, fresh=fresh))
    return {"preparation.csv": csv_report(deltas), "reuse.csv": csv_report(costs)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    a, b = read(pr.OFFSETS), read(FUSED)
    pr.require(collections.Counter(s for s, _ in a) == pr.cases.TOTALS, "wrong case totals")
    for name, text in compare(a, b).items():
        dest = FUSED/name
        if args.check:
            pr.require(dest.read_text() == text, f"stale {name}")
        else:
            dest.write_text(text)


if __name__ == "__main__":
    main()
