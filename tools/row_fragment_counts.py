"""Count the guest instructions, additions and bytes before timing any new inputs."""
import argparse

from armprobe.report import require
import row_bands
import row_compact
import row_fragments
import row_grid
from row_order import output


def count(r, name):
    m, last = int(r["m"]), int(r["last"])
    base = 44*m
    if name == "local6":
        return 47*m+12141, 9*m+1575
    if name == "circle":
        return base+55458, 7*m+7232
    if name == "radius":
        bands = int(r["bands"])-last
        return base+902+968*bands+487*last, 7*m+128*bands+64*last
    step, cells = int(name.removeprefix("part")), int(r[name])
    return base+906+(8+30*step//4)*cells+484*last, 7*m+step*cells+64*last


def predictions(rows):
    for key, r in rows.items():
        for name in ("local6", "circle", "radius", *row_fragments.PLANS):
            insns, adds = count(r, name)
            yield dict(case=key, method=name, m=r["m"], insns=insns, adds_per_lane=adds,
                       direct_adds_per_lane=15*int(r["m"]))


def splits(rows):
    for key, r in rows.items():
        sizes = row_fragments.sizes(r, r)
        for step in (16, 8):
            a, b = f"part{step}", f"part{step//2}"
            parents, children = int(r[a]), int(r[b])
            single = 2*parents-children
            memory = (4*step+2)*single-2*parents
            saved = (8+30*step//8)*single-8*parents
            require(0 <= single <= parents and sum(sizes[a])-sum(sizes[b]) == memory, "split bytes")
            require(count(r, a)[0]-count(r, b)[0] == saved, "split instructions")
            yield dict(case=key, parent_width=step, parents=parents, children=children,
                       single=single, saved_B=memory, saved_insns=saved)


def audit(folder, rows, check, predict):
    data = list(predictions(rows))
    output(folder/"predicted.csv", data, check)
    output(folder/"splits.csv", splits(rows), check)
    if predict:
        return
    actual = [r for r in row_compact.read(folder/"armv6.csv") if r["phase"] == "full"]
    observed = {(r["case"], r["method"]): int(r["insns"]) for r in actual}
    require(len(observed) == len(actual) == len(data), "coverage")
    for r in data:
        require(observed[r["case"], r["method"]] == r["insns"], "instruction mismatch: "+str(r))
    print(folder.name, len(data), "matched guest counts")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--predict", action="store_true", help="only require guest counts for the original 19")
    args = parser.parse_args()
    refs = row_bands.references(False)
    old = {k: {**refs[k], **r} for k, r in row_fragments.ledger().items() if int(r["m"]) <= 16384}
    new = row_grid.archive()
    require(len(old) == 19 and len(new) == 24 and old.keys().isdisjoint(new), "unexpected overlap")
    audit(row_fragments.ROOT, old, args.check, False)
    audit(row_grid.ROOT, new, args.check, args.predict)
