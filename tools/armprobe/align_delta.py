"""Check isolated changes to near-pair packing at arbitrary row addresses."""
import argparse
import collections

if __package__:
    from . import align_cases, patch_delta as pd
    from .report import require
else:
    import align_cases
    import patch_delta as pd
    from report import require

pr = pd.pr
NEAR = ("direct", "near1", "near2", "wide-near")
STAGES = ("product-skew", "product-skew-ends")


def load(stage):
    with (pr.DEFAULT.parent/stage/"unified.csv").open() as stream:
        return pr.read(stream, align_cases.TOTALS)


def compare(a, b, patch=False):
    require(a.keys() == b.keys(), "case list")
    methods = pd.pc.NAMES if patch else pr.pc.NAMES
    subsets = collections.defaultdict(set)
    lines = []
    for key in sorted(a):
        suite, label = key
        for table in (a, b):
            pr.summarize(table[key], methods)
        meta = a[key]["dense"]["fresh"]
        offset = 0
        if not patch:
            base, sep, suffix = label.rpartition("-at")
            require(sep and suffix in ("0", "1", "2", "3"), "address")
            offset = int(suffix)
            subsets[suite, base].add(suffix)
            original = a[suite, base+"-at0"]["dense"]["fresh"]
            require(all(meta[h] == original[h] for h in pr.META if h != "case"), "changed coefficients")
            if suite == "skew":
                group, width = base.rsplit("-", 1)
                source = a[suite, group+"-1-at0"]["dense"]["fresh"]
                require(meta["k"] == 1020+int(width) and meta["answer"] == source["answer"]
                        and meta["nnz"] == source["nnz"], "padding identity")
        for name in methods:
            x, y = a[key][name], b[key][name]
            require(pd.diff(x["fresh"], y["fresh"]) <= (pd.CACHE if patch else set()), "changed multiplication")
            left, right = x["left"], y["left"]
            require(left["arena_B"] == right["arena_B"], "changed allocation")
            if name not in NEAR:
                require(pd.diff(left, right) <= pd.CACHE, "changed control")
                continue
            lines.append(dict(suite=suite, case=label, method=name, m=meta["m"], k=meta["k"],
                              offset=offset, aligned=int(meta["k"] % 4 == 0 and offset == 0),
                              records=right["records"], old_left=left["insns"], new_left=right["insns"],
                              saved=left["insns"]-right["insns"], same_fresh=x["fresh"]["insns"]))
    require(all(t == set("0123") for t in subsets.values()), "missing address")
    return pr.panel_cost.csv_report(lines)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--patch", action="store_true")
    args = p.parse_args()
    if args.patch:
        stages, reader, cases = ("product-controls", "product-preflight"), pd.load, pd.pc
    else:
        stages, reader, cases = STAGES, load, align_cases
    a, b = map(reader, stages)
    require(collections.Counter(s for s, _ in a) == cases.TOTALS, "missing cases")
    result = compare(a, b, args.patch)
    path = pr.DEFAULT.parent/stages[1]/"preparation.csv"
    if args.check:
        require(path.read_text() == result, "stale comparison")
    else:
        path.write_text(result)


if __name__ == "__main__":
    main()
