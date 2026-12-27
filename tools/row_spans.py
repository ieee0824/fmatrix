"""Independent size, permutation and exact small ordering checks for the same 88 matrices."""
from argparse import ArgumentParser
from collections import Counter
from functools import lru_cache

from armprobe.report import require
import row_compact
import row_mobility
from row_order import output
import row_recovery
import row_transfer_cases as cases

ROOT = row_mobility.ROOT.parent/"spans"
NAMES = ("dense", "direct16", "slimdense", "degree3", "degree4", "degree5", "vecbits",
         "observed", "grouped", "trimmed", "transfer", "ordruns", "runs",
         "seenruns", "groupruns", "trimruns", "ordorbit", "orbit")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]
VIEWS = {"runs": "transfer", "seenruns": "observed", "groupruns": "grouped", "trimruns": "trimmed"}


def run_count(order):
    # A run starts at an index where the previous index was absent.
    return sum((curr & ~prev).bit_count() for prev, curr in zip([0]+order, order))


@lru_cache(maxsize=256)
def minimum(patterns):
    # Distinct masks accepting identical high neighbors can be contiguous.
    # Use a suffix recursion on run starts, independent of the Go tour DP.
    if len(patterns) > 8:
        return run_count(list(patterns))

    @lru_cache(None)
    def after(last, left):
        return min(((x & ~last).bit_count()+after(x, left-{x}) for x in left), default=0)
    return after(0, frozenset(patterns))


def price(n, support):
    split = 1 << (n//2)
    temporary = split+(1 << ((n+1)//2))
    neighbors = [0]*split
    for mask in support:
        h, low = divmod(mask, split)
        neighbors[low] |= 1 << h
    low = sum(x != 0 for x in neighbors)
    natural = run_count([x for x in neighbors if x])
    classes = tuple(sorted(set(neighbors)-{0}))
    runs = minimum(classes)
    accept = 4*runs <= len(support) and 4*runs+9*low < 2*len(support)
    return dict(masks=len(support), low=low, types=len(classes), raw=natural, runs=runs, accept=int(accept),
                meta=low+4*runs if accept else 2*len(support), temp=temporary+low if accept else temporary)


def profiles(refs):
    for case, r in refs.items():
        views = {}
        profile = cases.describe(r, views)
        require(all(str(v) == r[k] for k, v in profile.items()), "changed pilot: "+case)
        for name, key in VIEWS.items():
            for part, (n, support) in enumerate(views.get(key, ())):
                yield dict(case=case, method=name, part=part, columns=n, **price(n, support))


def archive(write=False):
    refs = row_mobility.archive(write)
    groups = Counter()
    for rec in row_compact.read(ROOT/"spans.csv"):
        case, method = rec["case"], rec["method"]
        key = case, method
        require(case in refs and method in VIEWS and int(rec["part"]) == groups[key], "run profile")
        groups[key] += 1
        refs[case].setdefault(method+"_list", []).append(rec)
    for r in refs.values():
        for name in VIEWS:
            require(groups[r["case"], name] == (0 if r["route"] == "decline" and name != "seenruns" else 3),
                    "missing part")
    return refs


def costs(r):
    old = row_mobility.costs(r)
    result = {k: old[k] for k in NAMES if k in old}
    result.update(ordruns=old["transfer"], ordorbit=old["transfer"])
    fallback = r["route"] == "decline" or int(r["transfer_full"]) > int(r["m"])//4
    if fallback:
        result["orbit"] = old["degree3"]
    else:
        slots = sum(int(r["transfer_n"+str(i)]) for i in range(3))
        result["orbit"] = (old["transfer"][0]-2*slots+1, 8*slots)
    for name, base in VIEWS.items():
        if fallback and base in ("transfer", "trimmed") or r["route"] == "decline" and base == "grouped":
            result[name] = old["degree3"]
            continue
        parts = r[name+"_list"]
        slots = sum(int(p["masks"]) for p in parts)
        require(slots == sum(int(r[base+"_n"+str(i)]) for i in range(3)), "changed occupancy")
        left = old[base][0]-2*slots+sum(int(p["meta"]) for p in parts)
        work = 8*(slots+max(int(p["temp"]) for p in parts))
        require(left+work <= sum(old[base]), "increased storage")
        result[name] = left, work
    return result


def cap(method, r):
    if method in ("setup-"+name for name in VIEWS) or method == "setup-ordruns":
        return max(1, min(2048, (24 << 20)//(64*int(r["m"])+(2 << 20))))
    return row_mobility.cap(method, r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(refs) == 88, "run roster")
    for name, r in refs.items():
        expected = costs(r)
        if setup:
            expected = {"setup-"+m: expected[m] for m in SETUP}
        require(expected == actual[name], f"{name} costs: {actual[name]} vs {expected}")


class Pack:
    NAMES = tuple("setup-"+m for m in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"spans.csv", profiles(row_mobility.archive(True)), args.check)
        print("verified", len(archive()), "candidate groups")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-spans", "row-spans-pack",
                                                         archive(), [p for p in PAIRS if p[1] in SETUP]), args.check)
