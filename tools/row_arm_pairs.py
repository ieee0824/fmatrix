"""Fixed and per-input lower envelopes for guest counters, with exact integer reuse."""
from argparse import ArgumentParser
from statistics import median

from armprobe.report import require
from row_compact import read
from row_order import output
import row_colex
import row_mirror
import row_priced
import row_fence
import row_paint
import row_routes
import row_partial
import row_shelf
import row_overlay
import row_translate


FAMILIES = {"colex": row_colex, "mirror": row_mirror, "shelf": row_shelf, "overlay": row_overlay,
            "translate": row_translate, "priced": row_priced, "fence": row_fence, "paint": row_paint, "routes": row_routes, "partial": row_partial}


def cohorts(family, refs):
    if family is row_paint:
        yield "all", list(refs)
        yield "full-set", [n for n in refs if int(refs[n]["distinct"])==3840]
        for title in ("order","fraction","alternative"):
            yield title, [n for n in refs if refs[n]["suite"]==title]
    elif family is row_routes:
        yield "all", list(refs)
        for title in ("public","challenge","route"):
            yield title, [n for n in refs if refs[n]["suite"]==title]
        yield "bank", [n for n in refs if refs[n]["suite"]!="route"]
    elif family is row_partial:
        yield "all", list(refs)
        yield "scale", [n for n in refs if refs[n]["suite"]=="scale"]
    elif family in (row_priced, row_translate, row_fence):
        main = [n for n in refs if refs[n]["suite"] != "challenge"]
        yield "original", main
        yield "public", [n for n in main if refs[n]["suite"] == "public"]
        if family in (row_priced, row_fence):
            yield "challenge", [n for n in refs if n not in main]
    else:
        yield "all", list(refs)
        yield "full-weight", [n for n, r in refs.items() if 2*int(r["degree"]) == int(r["k"])]


def profiles(refs):
    for group, names in cohorts(row_priced, refs):
        for label in ("pair", "blend", "price1", "probe8", "probe64", "price2"):
            def col(v, field, a=label):
                return int(refs[v][a][field])

            def gap(v):
                return col(v, "left_B")-col(v, "left_B", "price2")

            ratio = [col(v, "left_B")/col(v, "left_B", "price2") for v in names]
            require(min(ratio) >= 1, "invalid optimum")
            known = label in row_priced.MODES
            cert = label.startswith("probe")
            yield dict(group=group, method=label, cases=len(names),
                       larger=sum(gap(v)>0 for v in names), saved_B=sum(gap(v) for v in names),
                       median_ratio=f"{median(ratio):.8f}", worst_ratio=f"{max(ratio):.8f}",
                       visits=sum(col(v, "inspected") for v in names) if known else "",
                       median_visits=median(col(v, "inspected") for v in names) if known else "",
                       certified_B=sum(col(v, "lower_B")==col(v, "left_B") for v in names) if cert else "",
                       certified_both=sum(col(v, "lower_B")==col(v, "left_B") and
                                          col(v, "lower_adds")==col(v, "adds") for v in names) if cert else "")


def summarize(family, refs):
    records = read(family.ROOT/"arm"/"counts.csv")
    raw = {(r["case"], r["method"], r["phase"]): r for r in records}
    cases = {r["case"] for r in records}
    require(len(raw) == len(records) == 2*len(cases)*len(family.NAMES) and cases <= refs.keys(),
            "duplicate or missing counters")
    require(set(family.NAMES) == {r["method"] for r in records}, "methods")

    for group, selected in cohorts(family, {n: r for n, r in refs.items() if n in cases}):
        require(selected, "empty group")
        for name in family.NAMES[len(family.CONTROLS):]:
            targets = {"best-control": family.CONTROLS}
            for method in family.NAMES:
                if method != name:
                    targets[method] = [method]
            for reference, tests in targets.items():
                size, times, prep, alloc, recovery = [], [], [], [], []
                for case in selected:
                    def val(k, phase="full", field="insns"):
                        return int(raw[case, k, phase][field])

                    def memory(k):
                        return val(k, field="left_B")+val(k, field="work_B")

                    def total(k, count):
                        return val(k, "setup")+count*val(k)

                    fast = min(val(k) for k in tests)
                    small = min(memory(k) for k in tests)
                    size.append(small/memory(name))
                    times.append(fast/val(name))
                    prep.append(min(val(k, "setup") for k in tests)/val(name, "setup"))
                    alloc.append(val(name, "setup", "allocated_B"))
                    if val(name) < fast:
                        # Only report recovery when strict superiority is permanent.
                        need = [(val(name, "setup")-val(k, "setup"))//(val(k)-val(name))+1 for k in tests]
                        r = max(1, *need)
                        require(all(total(name, r)<total(k, r) for k in tests), "recovery")
                        require(r==1 or any(total(name, r-1)>=total(k, r-1) for k in tests), "not minimal")
                        recovery.append(r)

                yield dict(group=group, method=name, reference=reference, cases=len(selected),
                           insn_ratio=f"{median(times):.8f}", fewer=len(recovery),
                           equal=sum(v==1 for v in times), more=sum(v<1 for v in times),
                           size_ratio=f"{median(size):.8f}", smaller=sum(v>1 for v in size),
                           both=sum(a>1 and b>1 for a,b in zip(times,size,strict=True)),
                           setup_ratio=f"{median(prep):.8f}", allocated_B=median(alloc),
                           reuse_if_fewer=median(recovery) if recovery else "")


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("study", choices=FAMILIES)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    module = FAMILIES[args.study]
    archive = module.archive()
    if module is row_priced:
        output(module.ROOT/"prices.csv", profiles(archive), args.check)
    output(module.ROOT/"arm"/"paired.csv", summarize(module, archive), args.check)
