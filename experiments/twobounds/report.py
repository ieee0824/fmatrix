"""Project two-range B,T on the pinned 107 inputs and check every old total."""
import argparse
import csv
import hashlib
import sys
from collections import Counter, defaultdict
from functools import lru_cache
from pathlib import Path

if __package__:
    from .bounds import solve
else:
    from bounds import solve

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
from tools.armprobe import patch_cases as pc, shared_cases as sc


@lru_cache(maxsize=4096)
def check(slots, width, step, small):
    return solve(slots, width, step, small)


def classify(p):
    q = sc.lc.Problem(p.case, p.m, p.k, p.a, p.b[::p.n])
    rows = sc.support(q)
    pairs = sc.pairing(rows, "refine")
    shared = {j: i for i, pair in enumerate(pairs) for j in pair if j >= 0}
    for source, width, step in (("local", 2*((p.k+3)//4), 2), ("shared", len(pairs), 1)):
        count = (width+4095)//4096
        totals = [Counter(segments=p.m*count, retained=4*p.m*count+(8*width if step == 1 else 0))
                  for _ in range(2)]
        for row in rows:
            groups = [set() for _ in range(count)]
            for j in row:
                slot = shared[j] if step == 1 else 2*(j//4)+j % 2
                groups[slot//4096].add(slot % 4096)
            for small, acc in enumerate(totals):
                before = acc.copy()
                for segment, group in enumerate(groups):
                    if not group:
                        continue
                    cap = min(4096, width-4096*segment)
                    old, best, cover, search, relaxed = check(tuple(sorted(group)), cap, step, small)
                    acc["occupied"] += 1
                    acc["search"] += int(search)
                    acc["relaxed"] += int(relaxed)
                    acc["two"] += int(best.ranges == 2)
                    acc["pure"] += int(best.ranges == 2 and not best.exceptions)
                    acc["changed"] += int(best != cover)
                    for key, choice in (("old", old), ("new", best), ("cover", cover)):
                        b, t = choice[:2] if small else choice[:2][::-1]
                        acc[key+"_B"] += b
                        acc[key+"_T"] += t
                        acc[key+"_E"] += choice.exceptions
                        acc[key+"_D"] += choice.blocks
                        acc[key+"_J"] += int(choice.blocks > 0 and choice.exceptions > 0)
                        acc[key+"_dense"] += int(choice.blocks > 0)
                for key in ("search", "two", "changed"):
                    acc[key+"_rows"] += int(acc[key] != before[key])
        for small, acc in enumerate(totals):
            for key in ("old", "new", "cover"):
                acc[key+"_B"] += acc["retained"]
            yield source+"-patch"+("-bytes" if small else ""), acc


def first_win(left, fresh, baseline):
    """First positive integer r beating every L_i + r*F_i (zero if none)."""
    # Solve lower bounds from the positive slopes, then check the other
    # inequalities at the first feasible integer. Those only get harder.
    r = max([1]+[(left-l)//(f-fresh)+1 for l, f in baseline if f > fresh])
    return r if all(left+r*fresh < l+r*f for l, f in baseline) else 0


def rows():
    controls = defaultdict(dict)
    with (ROOT/"results/product-preflight/summary.csv").open() as stream:
        for row in csv.DictReader(stream):
            group = controls[row["suite"], row["case"]]
            if row["method"] in group:
                raise ValueError("duplicate measurement")
            group[row["method"]] = row
    for suite in pc.TOTALS:
        for p in pc.problems(suite):
            digest = hashlib.sha256(bytes(x & 255 for x in p.a+p.b)).hexdigest()
            group = controls.pop((suite, p.case))
            if set(group) != set(pc.NAMES) or any(row["inputs"] != digest for row in group.values()):
                raise ValueError(("changed input or method", suite, p.case))
            baseline = [(int(row["left_insns"]), int(row["fresh_insns"])) for row in group.values()]
            for method, acc in classify(p):
                ref = group[method]
                old = (acc["old_B"], acc["old_T"], acc["old_E"], acc["old_D"]*8,
                       acc["old_J"], acc["old_dense"])
                expected = tuple(int(ref[k]) for k in ("retained_B", "loop_insns", "records",
                                                       "dense_pairs", "mixed", "dense_segments"))
                if old != expected:
                    raise ValueError((suite, p.case, method, old, expected))
                panels = (p.n+3)//4
                delta = panels*(acc["old_T"]-acc["new_T"])
                data = dict(suite=suite, case=p.case, method=method, rows=p.m, panels=panels)
                data.update((k, acc[k]) for k in (
                    "segments occupied relaxed search search_rows two two_rows pure changed changed_rows "
                    "old_B cover_B new_B old_T cover_T new_T old_E new_E old_D new_D old_J new_J"
                ).split())
                data.update(old_left=int(ref["left_insns"]), old_fresh=int(ref["fresh_insns"]),
                            est_delta_F=delta, est_cap_10=10*delta, est_cap_100=100*delta)
                estimate = data["old_fresh"]-delta
                for reuse in (1, 2, 10, 100, 1000):
                    limit = min(l+reuse*f for l, f in baseline)
                    data[f"est_vs17_{reuse}"] = limit-data["old_left"]-reuse*estimate
                data["est_vs17_fresh"] = min(f for _, f in baseline)-estimate
                data["est_first_vs17"] = first_win(data["old_left"], estimate, baseline)
                yield data
    if controls:
        raise ValueError("missing pinned measurements")


def summary():
    totals = defaultdict(Counter)
    for row in rows():
        acc = totals[row["method"]]
        acc.update({k: v for k, v in row.items() if isinstance(v, int) and k != "est_first_vs17"})
        db, dt = row["old_B"]-row["new_B"], row["old_T"]-row["new_T"]
        acc.update(cases=1, adopted=int(row["two"] > 0), both=int(db > 0 and dt > 0),
                   bigger=int(db < 0), slower_T=int(dt < 0), wins_any=int(row["est_first_vs17"] > 0))
        for r in (1, 2, 10, 100, 1000, "fresh"):
            acc[f"wins_{r}"] += int(row[f"est_vs17_{r}"] > 0)
    for name, counter in totals.items():
        if counter["cases"] != 107:
            raise ValueError("expected 107 cases")
        yield dict(method=name, **counter)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--summary", action="store_true", help="sum counts and report case wins")
    args = parser.parse_args()
    out = None
    for row in (summary() if args.summary else rows()):
        if out is None:
            out = csv.DictWriter(sys.stdout, fieldnames=list(row), lineterminator="\n")
            out.writeheader()
        out.writerow(row)


if __name__ == "__main__":
    main()
