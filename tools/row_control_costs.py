"""Compare ARM guest counts and paired read-miss deltas, without converting to time."""
from argparse import ArgumentParser
from fractions import Fraction

from armprobe.report import require
import row_cache_policy as cache
import row_compact
import row_fragments
import row_grid
from row_order import output


def interval(saved, extra):
    """Strict improvement over direct16 iff saved > lambda*extra, for lambda >= 0."""
    if extra == 0:
        return "all" if saved > 0 else "none"
    if extra > 0:
        return "<"+str(Fraction(saved, extra)) if saved > 0 else "none"
    return ">"+str(Fraction(saved, extra)) if saved <= 0 else "all"


def reuse(setup, saved):
    """Smallest positive count covering setup strictly, vs an already ready control."""
    return setup//saved+1 if saved > 0 else "never"


def names(best):
    value = min(best.values())
    return " ".join(k for k, v in best.items() if v == value)


def keyed(path, *keys):
    rows = row_compact.read(path)
    data = {tuple(r[k] for k in keys):r for r in rows}
    require(len(rows) == len(data), "duplicate "+str(path))
    return data


def calculate(root, size):
    folder = root/"controls"
    records = keyed(folder/"armv6.csv", "case", "method", "phase")
    diff = keyed(folder/"differences.csv", "case", "method", "reference", "policy")
    misses = keyed(folder/"summary.csv", "case", "method", "policy")
    predicted = keyed(root/"predicted.csv", "case", "method")
    methods = cache.CONTROLS
    cases = [case for case, method, phase in records if method == "local6" and phase == "full"]
    require(len(cases) == size and len(records) == size*len(methods)*2
            and len(predicted) == size*len(cache.PARTS), "control inventory")
    summary, costs = [], []
    for case in cases:
        full = {method:records[case, method, "full"] for method in methods}
        m = int(full["direct16"]["m"])
        insns = {method:int(r["insns"]) for method, r in full.items()}
        mem = {method:int(r["left_B"])+int(r["work_B"]) for method, r in full.items()}
        require(insns["direct16"] == 71*m+72 and mem["direct16"] == 16*m, "direct control")
        for method in cache.PARTS:
            require(int(predicted[case, method]["insns"]) == insns[method],
                    "different reduction in extended guest")
        med = {method:Fraction(misses[case, method, "random"]["read_med"]) for method in methods}
        both, smaller = [], []
        for method in methods:
            if method == "direct16":
                continue
            saved = insns["direct16"]-insns[method]
            prep = int(records[case, method, "setup"]["insns"])
            uses = reuse(prep, saved)
            if saved > 0:
                require((uses-1)*saved <= prep < uses*saved, "reuse boundary")
            for policy, seeds in cache.MODES.items():
                row = diff[case, method, "direct16", policy]
                require(int(row["scenarios"]) == 128*seeds, "paired cache roster")
                best, mid, worst = [-Fraction(row["read_"+key]) for key in ("max", "med", "min")]
                require(best <= mid <= worst, "paired differences")
                if saved >= 0 and worst <= 0 and policy == "random":
                    both.append(method)
                    if mem[method] <= mem["direct16"]:
                        smaller.append(method)
                costs.append(dict(case=case, m=m, method=method, policy=policy,
                                  insns=insns[method], saved_insns=saved, setup_insns=prep, uses=uses,
                                  total_B=mem[method], saved_B=mem["direct16"]-mem[method],
                                  min_extra=best, median_extra=mid, max_extra=worst,
                                  lambda_median=interval(saved, mid), lambda_all=interval(saved, worst)))
        summary.append(dict(case=case, m=m, min_insns=names(insns), min_total_B=names(mem),
                            min_median_read=names(med), direct_insns=insns["direct16"],
                            fewest_insns=min(insns.values()), direct_read=med["direct16"],
                            no_more_insns_or_reads=" ".join(both), also_no_more_bytes=" ".join(smaller)))
    return summary, costs


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    for root, size in ((row_grid.ROOT, 24), (row_fragments.ROOT, 19)):
        summary, costs = calculate(root, size)
        output(root/"controls"/"choices.csv", summary, args.check)
        output(root/"controls"/"costs.csv", costs, args.check)
        print(root.name, len(summary), "cases,", len(costs), "method and cache comparisons")
