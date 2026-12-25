"""Frozen row menus and byte-budget plans on repeated and previously unused matrices."""
import argparse
from collections import Counter
import csv

from armprobe import offers
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import price_common as pc
import raw_common as rc
import row_costs as rp
import share_common as sh


PATH = cm.RESULTS/"chain-offers"/"controls.csv"
TRIALS = offers.EXTRA
LAYOUT = ("cap-min", "cap-near", "prune-choice", "row-choice")
RECEIPT = ("sets", "terms", "refs", "direct", "steps")
FIELDS = ["distance", "extra"]+[x+"_"+k for x in LAYOUT for k in RECEIPT]
BUDGETS = {"budget-six": (72, 148, 74, 146), "budget-twenty-one": (164, 304, 174, 282),
           "budget-25": (15080, 43200, 15700, 31900), "budget-96": (117300, 364680, 120870, 225570)}


def controls(native=False):
    return offers.NAMES[:-len(TRIALS)]+(rc.EXTRA if native else ())


def comparisons(native=False):
    return ([(a, b) for a in TRIALS for b in controls(native)]
            + [("row-choice", b) for b in TRIALS[:3]]+[("cap-near", "cap-min")])


def fixtures():
    return cc.add_fixtures({}, offers.series, offers.SUITES)


def detail(r, method):
    if method in LAYOUT:
        return tuple(int(r[method+"_"+k]) for k in RECEIPT)
    return rp.detail(r, method)


def memory(r, method):
    return rp.storage(*detail(r, method)[:4], int(r["slots"]))


def bill(r, method):
    d, t, v, u, _ = detail(r, method)
    return sum(memory(r, method)), 10*(d+v)+6*(t+u)


def validate(r):
    pc.validate(r)
    rp.check(r)
    name = r["case"]
    distance, extra = int(r["distance"]), int(r["extra"])
    k, z = int(r["k"]), int(r["nnz"])
    c0, a0 = bill(r, "cap-min")
    c1, a1 = bill(r, "cap-near")
    cmem, amin = bill(r, "share-traffic")
    require(0 <= 2*distance <= cmem-c0 and extra == max(0, min(distance-1, 196608//(k+2)-1)),
            "wrong allowance")
    require(c0 == bill(r, "share-256")[0] <= c1 <= c0+2*extra and amin <= a1 <= a0 <= bill(r, "share-256")[1]
            and (distance > 0) == (amin < a1) and (c1 > c0) == (a1 < a0), "bad frontier")
    for label in LAYOUT:
        d, t, v, u, steps = detail(r, label)
        require(0 <= d <= 65536 and 2*d <= v and 2*d <= t <= 256*d and bool(d) == bool(v) and
                0 <= u <= z and max(2*v, 2*t) <= z-u <= 256*v and steps >= 16*int(r["slots"])+9*v+5*t+4*d,
                "invalid mixed layout")
        cost, io = bill(r, label)
        require(cost >= c0 and io >= amin and (cost > c0+2*extra or io >= a1), "inconsistent budget")
    for label, menu in (("prune-choice", rp.ORIGINAL), ("row-choice", rp.SHORT)):
        require(detail(r, label) == detail(r, rp.choose(r, menu)), "different menu "+label)
    if name in BUDGETS:
        require((c0, a0, c1, a1) == BUDGETS[name], "missed breakpoint")


def index(rows):
    prev = rp.archive()
    refs = {x["case"]: x for x in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == offers.SUITES, "wrong case set")
    for name, r in refs.items():
        validate(r)
        if r["suite"] not in ("offerhb", "frontier"):
            require(name in prev and all(str(r[k]) == v for k, v in prev[name].items()), "different old plan")
    hb = [r for r in rows if r["suite"] == "offerhb"]
    for x, (m, z, _) in offers.cut_sources.OFFERS.items():
        prefix = x.replace("_", "-")+"-"
        for suffix in ("sign", "binary"):
            r = refs[prefix+suffix]
            require(r in hb and (int(r["m"]), int(r["k"]), int(r["nnz"])) == (m, (m+3) & ~3, z),
                    "different new problem")
    require(len({r["inputs"] for r in hb}) == 9 and
            refs["bcsstm11-binary"]["inputs"] == refs["bcsstm11-sign"]["inputs"], "unexpected duplicate")
    return refs


def archive(write=False):
    with PATH.open() as stream:
        refs = index(list(csv.DictReader(stream)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        for name, r in fixtures().items():
            require(all(str(r[k]) == refs[name][k] for k in pc.META), "different fixture")
    return refs


def check_plan(plan, r):
    m, k, z = (int(r[f]) for f in ("m", "k", "nnz"))
    work = (4 if "csr3" in plan else 8)*((k+15) & ~15)
    require(plan["dense"] == (m*((k+15) & ~15), work) and plan["csr"] == (4*(m+z), 0)
            and plan["ones-or-csr"] == (int(r["unit_B"]), 0) and plan["scale-pos"] == (int(r["pos_B"]), 0)
            and plan["words-8"][1] == plan["right-paired-8"][1] == work, "base storage")
    if "csr3" in plan:
        require(plan["csr3"] == (4*m+3*z, 0), "packed CSR storage")
    require(plan["cut-dp256"] == cc.memory(r, "cut-dp256"), "block storage")
    for m in offers.SHARED+TRIALS:
        require(plan[m] == memory(r, m), "mixed storage "+m)


def check_traffic(r, ref):
    if r["method"] in offers.SHARED:
        method = pc.choice(ref) if r["method"] == "prune-choice" else r["method"]
        pc.check_traffic(r | {"method": method}, ref)
        return
    d, t, v, u, steps = detail(ref, r["method"])
    sh.check_arrays(r, ref, d, t, v, u)
    if r["phase"] == "fresh":
        require(r["insns"] == pc.FIXED+steps, "different mixed-instruction prediction")


def merge(refs, text):
    data = {k: {f: v[f] for f in pc.META} for k, v in refs.items()}
    for line in text.splitlines():
        if line.startswith(("price,", "group,", "offers,")):
            kind, name, *values = line.split(",")
            fields = {"price": pc.FIELDS, "group": rp.FIELDS, "offers": FIELDS}[kind]
            extra = dict(zip(fields, values, strict=True))
            require(not data[name].keys() & extra.keys(), "duplicate offer")
            data[name].update(extra)
    result = sorted(data.values(), key=lambda r: r["case"])
    index(result)
    for r in result:
        rp.check(r, (cm.FIXTURES/(r["case"]+".pmm1")).read_bytes())
    return result


def budgets(refs):
    for name, r in sorted(refs.items()):
        c0, a0 = bill(r, "cap-min")
        c1, a1 = bill(r, "cap-near")
        first = c0+2*int(r["distance"])
        allowed = c0+2*int(r["extra"])
        out = dict(suite=r["suite"], case=name, minimum_B=c0, allowance_B=allowed,
                   min_io_at_B=first, chosen_B=c1, old_io_B=a0, chosen_io_B=a1, saved_io_B=a0-a1)
        for key, menu in (("old", rp.ORIGINAL), ("new", rp.SHORT)):
            m = rp.choose(r, menu)
            out.update({key: m, key+"_B": sum(memory(r, m)), key+"_steps": detail(r, m)[-1]+pc.FIXED})
        yield out


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.verify_inputs:
        refs = fixtures()
        text = csv_text(merge(refs, rp.run_go(refs, "TestOffersArchive", "FMATRIX_OFFER_MANIFEST")))
        if args.check:
            require(PATH.read_text() == text, "different offers")
        else:
            PATH.parent.mkdir(parents=True, exist_ok=True)
            PATH.write_text(text)
    path = PATH.with_name("limits.csv")
    text = csv_text(list(budgets(archive())))
    if args.check:
        require(text == path.read_text(), "different budgets")
    else:
        path.write_text(text)


if __name__ == "__main__":
    main()
