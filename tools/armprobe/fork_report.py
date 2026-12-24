"""Audit right-table reuse, storage-optimal and group-cost-optimal forks."""
import argparse
import collections
import csv
import io
from pathlib import Path

if __package__:
    from . import fork_cases as fc, band_report as br, layout
    from .report import require, counts
else:
    import fork_cases as fc
    import band_report as br
    import layout
    from report import require, counts

sc = fc.sc
DEFAULT = br.DEFAULT.parent/"fork"
EXTRA = {fc.config_name(c): c for c in fc.CODES}


def price(group, oracle=None):
    controls = {k: rows for k, rows in group.items() if k not in EXTRA}
    require(all(not r["replace_slot"] and not r["repeated"] for rows in controls.values()
                for r in rows.values()), "control with repeated column")
    base = {r["layout"]: r for r in br.price(controls, oracle)}
    first = base["natural"]
    meta = {key: first[key] for key in br.META+sc.bc.CSR_META+sc.EXTRA}
    active = meta["active"]
    require(set(group) == set(base) | set(EXTRA) and meta["k"] <= 32768, "incomplete methods")
    for name, c in EXTRA.items():
        orig = base["shared-"+name.split("-")[1]]
        require(set(group[name]) == set(layout.PHASES), "missing fork phase")
        left, right, mul = (group[name][p] for p in layout.PHASES)
        slot, repeat = (mul[z] for z in fc.FIELDS)
        pc = sc.bc.PairCounts(*(mul[z] for z in br.PAIR))
        change = fc.Choice(pc, slot, repeat)
        key = meta["case"], c
        if oracle is not None:
            require(change == oracle[key], f"wrong selected triple {key}")
        conf, size = fc.configuration(c, meta, {key: change}, left["arena_B"])
        for r in (left, right, mul):
            require(all(r[z] == v for z, v in {**meta, **conf}.items()), "phase mismatch")
            require((r["retained_B"], r["work_B"]) == size[:2], "incorrect fork memory")
            require(r["arena_B"] == (size[5] if r is left else 0), "allocation")
        require(size[1] == orig["work_B"] and meta["row_bound"] <= pc.records <= orig["records"],
                "fork exceeded table or record budget")
        require(pc.occupied_pieces == orig["occupied_pieces"], "changed row emptiness")
        if slot:
            require(active % 2 == 1 and slot <= active//2 and 1 <= repeat <= meta["k"],
                    "invalid replacement")
        else:
            require(not repeat and all(mul[z] == orig[z] for z in br.PAIR), "unmarked change")
        br.paired(meta, c, pc, mul)
        saved = orig["records"]-pc.records
        delta = orig["mul_insns"]-mul["insns"]
        require(delta == (orig["full_eights"]-pc.full_eights)*35+
                (orig["leftovers"]-pc.leftovers)*7, "unexplained dispatch change")
        if name.startswith("charge-"):
            paired = group[name.replace("charge-", "count-")]["mul"]
            require(mul["insns"] <= min(orig["mul_insns"], paired["insns"]) and
                    pc.records >= paired["records"], "objective disagreement")
        fresh = right["insns"]+mul["insns"]
        yield dict(meta, layout=name, **{z: mul[z] for z in fc.FIELDS}, base_records=orig["records"],
                   records=pc.records, saved=saved, retained_B=size[0], work_B=size[1], arena_B=size[5],
                   left_insns=left["insns"], right_insns=right["insns"], mul_insns=mul["insns"],
                   fresh_insns=fresh, first_insns=fresh+left["insns"], base_fresh=orig["fresh_insns"],
                   saved_mul=delta, saved_fresh=orig["fresh_insns"]-fresh,
                   armcsr=base["armcsr"]["fresh_insns"], natural=base["natural"]["fresh_insns"],
                   best_control=min(x["fresh_insns"] for x in base.values()),
                   bcc=mul["bcc"], **counts(mul))


def render(source, complete=False, verify_inputs=False):
    groups = br.read(source, shared=True, extension=(fc.TOTALS, fc.FIELDS))
    if complete:
        require(collections.Counter(s for s, _ in groups) == fc.TOTALS, "missing input")
    out = io.StringIO()
    writer = None
    for suite in fc.SUITES:
        shapes = None
        if verify_inputs:
            _, tests, shapes = fc.series(suite)
            for meta, _ in tests:
                key = suite, meta["case"]
                require(key in groups and all(groups[key]["natural"]["mul"][z] == v
                        for z, v in meta.items()), f"input replay {key}")
        for s, case in sorted(groups):
            if s != suite:
                continue
            if complete and s in ("fork_crossing", "fork_public"):
                other = case.removesuffix("-shuffle") if case.endswith("-shuffle") else case+"-shuffle"
                require((s, other) in groups, "missing permutation")
                a, b = (groups[s, label]["natural"]["mul"] for label in (case, other))
                require(all(a[z] == b[z] for z in ("m", "k", "active", "nnz", "row_bound", "answer")),
                        "permutation changed the task")
            for row in price(groups[s, case], shapes):
                if not writer:
                    writer = csv.DictWriter(out, list(row), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(row)
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=DEFAULT)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as source:
        result = render(source, True, args.verify_inputs)
    dest = args.dir/"summary.csv"
    if args.check:
        require(result == dest.read_text(), "stale fork summary")
    else:
        dest.write_text(result)


if __name__ == "__main__":
    main()
