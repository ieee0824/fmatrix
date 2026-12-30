"""Check fixed eligibility cohorts and compute within-case controls."""
import argparse
import csv
from collections import defaultdict

from tern_groups import summarize
from tern_load import comparisons
from tern_product import ROOT, linear_profile, rescue_profile, routing_profile, patch_profile, require, save, shape_methods


def strata(folder=ROOT/"linear", suite="linear"):
    read = {"linear":linear_profile, "rescue":rescue_profile,"routing":routing_profile,"patch":patch_profile}[suite]
    profile = read(folder/"profile.csv")
    expected = set()
    for case, (_, row) in profile.items():
        m, k, n = (int(row[h]) for h in ("m","k","n"))
        roster = shape_methods(suite, m, k, n)
        for a, b, _ in comparisons(suite, n, k, roster):
            for phase in ("mul","pack"):
                expected.add((case, phase, a, b))
    data = defaultdict(list)
    with (folder/"stability.csv").open() as f:
        for q in csv.DictReader(f):
            case, phase, a, b = (q[h] for h in ("case","phase","method","reference"))
            ix = case, phase, a, b
            require(ix in expected, "duplicate or unexpected "+suite+" contrast")
            expected.remove(ix)
            _, row = profile[case]
            n = int(row["n"])
            require(int(q["n"]) == n, suite+" width")
            bands = ["all",row["band"]]
            if row["band"] in ("lin2","lin206"):
                bands.append("eligible")
            if row["band"] in ("linspread","lincluster"):
                bands.append("mixed")
            if row["band"] in ("iid05","iid10","iid20"):
                bands.append("sparse")
                if int(row["k"])>=2048:
                    bands.append("sparse-long")
            if row["band"] in ("few4","triple15"):
                bands.append("guaranteed")
            if row["band"] in ("clash5","triple16"):
                bands.append("blocked")
            if suite=="patch":
                if row["band"] in ("ptwo","pfour","pmix"):
                    bands.append("planted")
                else:
                    bands.append("natural")
                    if 10<=int(row["band"][1:])<=20:
                        bands.append("transition")
                    if row["band"] in ("p05","p10"):
                        bands.append("sparse")
                bands.append("fallback" if row["fallback"]=="true" else "fixed")
                bands.append("short" if int(row["k"])<=512 else "multi")
            if suite=="routing":
                if row["band"] in ("rspread","rhard"):
                    bands.append("alternating")
                if row["band"] in ("rspread","rcluster","rshuffle"):
                    bands.append("permuted")
                if row["band"].startswith("riid"):
                    bands.append("sparse")
                if row["eligible"]!=row["used"]:
                    bands.append("needs-cut")
                if 0<int(row["eligible"])<int(row["groups"]):
                    bands.append("mixed")
                bands.append("shares-more" if int(row["indexed_reads"])<int(row["original_reads"]) else "equal")
                bands.append("short" if int(row["k"])<=512 else "multi")
            if b in ("vec8","pinned","tile8"):
                b = "special8"
            for band in bands:
                for width in (0,n):
                    data[phase,band,width,a,b].append(q)
    require(not expected, "missing contrasts for "+suite)
    counts = {"patch":{"all":216,"planted":54,"natural":162,"transition":108,"sparse":36,"fixed":196,"fallback":20},
              "routing":{"all":264,"alternating":48,"permuted":72,"sparse":72,"needs-cut":58,
                         "shares-more":146,"equal":118,"mixed":182,"multi":110,"short":154},
              "linear":{"all":124,"eligible":40,"mixed":24},
              "rescue":{"all":162,"sparse":54,"sparse-long":36,"guaranteed":36,"blocked":36}}
    for band, count in counts[suite].items():
        require(len(data["mul",band,0,"pairfix" if suite=="patch" else "linear","look40"]) == count, suite+" group count")
    return list(summarize(data))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--suite", choices=("linear","rescue","routing","patch"), default="linear")
    args = parser.parse_args()
    items = strata(ROOT/args.suite, args.suite)
    save(ROOT/args.suite/"groups.csv", items, args.check)
    print(len(items), args.suite, "groups")
