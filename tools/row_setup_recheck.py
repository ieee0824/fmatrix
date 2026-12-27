"""Recompute reuse sensitivity for a supplementary pair of preparation runs."""
from argparse import ArgumentParser
from collections import defaultdict
from statistics import median

from armprobe.report import require
from row_compact import read
from row_family_report import STUDIES, strata
from row_order import output
from row_recovery import recovery
import scan_common


def payback(row):
    v = [row["strict_from"+str(i)] for i in (1, 2)]
    if row["product"] != "faster" or not all(v):
        return None
    return max(map(int, v))


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("key", choices=("blockfix", "coltree", "recut", "livecut", "cartesian", "digits", "axis", "radix", "ragged", "tail", "inside", "biaxis", "colex", "translate", "mirror", "priced", "shelf", "overlay", "fence", "partial", "routes", "paint"))
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    module, requested = STUDIES[args.key]
    full = "row-"+args.key
    pack = full+"-pack"
    root = scan_common.folder(pack, True)
    clocks = [read(d/"clock.csv")[0] for d in (root, root/"repeat")]
    require(any(20*int(r["any_flag"]) >= 3*int(r["batches"]) for r in clocks), "no setup trigger")
    refs = module.archive()
    original = read(module.ROOT/"recovery.csv")
    revised = list(recovery(full, pack, refs, module.PAIRS, repeat_setup=True))
    agreement = {(r["case"], r["method"].removeprefix("setup-"), r["reference"].removeprefix("setup-")): r["overall"]
                 for r in read(root/"four.csv")}
    require(len(agreement) == len(original), "four-start scope")
    groups = defaultdict(list)
    primary = set(requested.split())
    for r, t in zip(original, revised, strict=True):
        fixed = ("case", "method", "reference", "product", "saved_ns1", "saved_ns2")
        require(all(r[x] == t[x] for x in fixed), "product changed")
        key = tuple(r[x] for x in fixed[:3])
        t["setup_four"] = agreement[key]
        if key[1]+"/"+key[2] not in primary:
            continue
        for axis, group in strata(args.key, refs[key[0]]):
            groups[key[1], key[2], axis, group].append((payback(r), payback(t), t["setup_four"]))
    output(module.ROOT/"recovery-sensitivity.csv", revised, args.check)
    summary = []
    for (method, ref, axis, group), items in sorted(groups.items()):
        a, b, d = zip(*items)
        def middle(v):
            valid = [n for n in v if n is not None]
            return median(valid) if valid else ""
        summary.append(dict(method=method, reference=ref, axis=axis, group=group, n=len(d),
                            setup_faster=d.count("faster"), setup_slower=d.count("slower"),
                            setup_unresolved=d.count("unresolved"), reuse_original=middle(a),
                            reuse_recheck=middle(b), changed=sum(x != y for x, y in zip(a, b)),
                            available=sum(v is not None for v in b)))
    output(module.ROOT/"setup-sensitivity.csv", summary, args.check)


if __name__ == "__main__":
    main()
