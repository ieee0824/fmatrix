"""Compare plans restricted to local starts to the column-union plans on the same inputs."""
from argparse import ArgumentParser

from armprobe.report import require
from exploration.rivals.fourth.table import eight
import row_compact
import row_match
from row_order import output
import row_phases
import row_recovery
import row_union
import row_used

ROOT = row_union.ROOT.parent/"few"
NEW = ("few1", "few4")
PREVIOUS = ("win6", "rank6", "rank5", "used5", "active6")
NAMES = (*row_union.NAMES, *PREVIOUS, *NEW)
SETUP = NAMES[2:]
ARM = (*SETUP, "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in (*row_union.NEW, *NEW) for b in NAMES[:i]]
PAIRS += [(a, b) for a in row_union.NEW for b in PREVIOUS]


def inventory():
    for name, r in row_union.archive(True).items():
        if r["suite"] != "local28":
            continue
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        xs = row_phases.anchors(raw, int(r["m"]))
        require(xs == set(range(5)), "different active starts")
        info = {**r, **row_used.properties(raw, int(r["m"])), **row_phases.profile(xs)}
        for q in (1, 4):
            (ops, tags, centers, bins), rot = eight.choose(xs, q)
            require(ops == 909 and bins == 1 and centers == 2 and tags == (4+q)//q, "eight-way layout")
            info.update({f"few{q}_ops": ops, f"few{q}_tags": tags, f"few{q}_rot": rot,
                         f"few{q}_init": 6*(128-2)*(centers+len(xs))+16*bins})
        yield info


def archive(write=False):
    parents = row_union.archive(write)
    rows = row_compact.read(ROOT/"inputs.csv")
    require([r["case"] for r in rows] == [n for n, r in parents.items() if r["suite"] == "local28"], "few roster")
    for r in rows:
        require(all(r[k] == v for k, v in parents[r["case"]].items()), "changed column control")
    return {r["case"]: r for r in rows}


def costs(r):
    m = int(r["m"])
    old = row_phases.costs(r)
    return {**row_union.costs(r), **{a: old[a] for a in PREVIOUS},
            "few1": (4*m+17, 2304), "few4": (4*m+17, 4608)}


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 6, "few plans")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, f"{name}: {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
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
        output(ROOT/"inputs.csv", inventory(), args.check)
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-few", "row-few-pack", archive(), pairs), args.check)
