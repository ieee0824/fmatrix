"""Check fixed linear-eligibility cohorts and compute within-case controls."""
import argparse
import csv
from collections import defaultdict

from tern_groups import summarize
from tern_load import comparisons
from tern_product import ROOT, linear_profile, require, save, shape_methods


def strata(folder=ROOT/"linear"):
    profile = linear_profile(folder/"profile.csv")
    expected = set()
    for case, (_, row) in profile.items():
        m, k, n = (int(row[h]) for h in ("m","k","n"))
        roster = shape_methods("linear", m, k, n)
        for a, b, _ in comparisons("linear", n, k, roster):
            for phase in ("mul","pack"):
                expected.add((case, phase, a, b))
    data = defaultdict(list)
    with (folder/"stability.csv").open() as f:
        for q in csv.DictReader(f):
            case, phase, a, b = (q[h] for h in ("case","phase","method","reference"))
            ix = case, phase, a, b
            require(ix in expected, "duplicate or unexpected linear contrast")
            expected.remove(ix)
            _, row = profile[case]
            n = int(row["n"])
            require(int(q["n"]) == n, "linear width")
            bands = ["all",row["band"]]
            if row["band"] in ("lin2","lin206"):
                bands.append("eligible")
            if row["band"] in ("linspread","lincluster"):
                bands.append("mixed")
            if b in ("vec8","pinned","tile8"):
                b = "special8"
            for band in bands:
                for width in (0,n):
                    data[phase,band,width,a,b].append(q)
    require(not expected, "missing linear contrasts")
    for band, count in (("all",124),("eligible",40),("mixed",24)):
        require(len(data["mul",band,0,"linear","look40"]) == count, "linear group count")
    return list(summarize(data))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    items = strata()
    save(ROOT/"linear"/"groups.csv", items, args.check)
    print(len(items), "linear groups")
