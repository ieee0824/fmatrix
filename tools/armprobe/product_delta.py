"""Check the two left-only changes against the original product traces."""
import argparse
import collections

if __package__:
    from . import product_report as pr
    from .report import require
else:
    import product_report as pr
    from report import require

STAGES = ("product", "product-scan", "product-ends")
CACHE = {"arena_rmiss", "work_rmiss", "l1_rmiss", "l1_wmiss", "l1_dirty_evictions", "l1_dirty_end"}
LOCAL = ("local-ops", "local-bytes")


def load(stage):
    with (pr.DEFAULT.parent/stage/"unified.csv").open() as stream:
        return pr.read(stream)


def compare(stages):
    require(len(stages) == len(STAGES), "wrong number of stages")
    first = stages[0]
    require(all(first.keys() == x.keys() for x in stages), "different input list")
    out = []
    for key in sorted(first):
        groups = [s[key] for s in stages]
        for g in groups:
            pr.summarize(g)
        for method in pr.pc.NAMES:
            fresh = groups[0][method]["fresh"]
            require(all(fresh == g[method]["fresh"] for g in groups), "changed execution or geometry")
            left = [g[method]["left"] for g in groups]
            for other in left[1:]:
                changed = {k for k, v in left[0].items() if other[k] != v}
                if method not in LOCAL:
                    require(changed <= CACHE, "changed other preparation")
                else:
                    require(not changed & {"arena_B", "arena_read_B"}, "changed local allocations")
            if method in LOCAL:
                a, b, c = (row["insns"] for row in left)
                out.append(dict(suite=key[0], case=key[1], method=method, m=fresh["m"], k=fresh["k"],
                                n=fresh["n"], retained_B=fresh["retained_B"], fresh=fresh["insns"],
                                go_left=a, scan_left=b, ends_left=c, saved_scan=a-b, saved_final=a-c))
    return pr.panel_cost.csv_report(out)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    stages = [load(stage) for stage in STAGES]
    require(collections.Counter(s for s, _ in stages[0]) == pr.pc.TOTALS, "missing inputs")
    result = compare(stages)
    path = pr.DEFAULT.parent/STAGES[-1]/"preparation.csv"
    if args.check:
        require(path.read_text() == result, "stale preparation comparison")
    else:
        path.write_text(result)


if __name__ == "__main__":
    main()
