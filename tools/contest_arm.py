"""Reconstruct the fixed ARMv6 studies from both phases of every input."""
import argparse
from collections import defaultdict
import csv
from pathlib import Path

from armprobe import contest as c, cursorauto, state
from armprobe.half_report import COUNTERS
from armprobe.report import counts, require
from chain_native import csv_text
import contest_common as cm
import scan_common as sc
import raw_common as rc
import contest_native as plans4
import lattice_common as lc
import screen_common as pruning
import cursor_common as cu

HEADER = list(c.BASE+("method", "phase")+c.INFO)+COUNTERS
TEXT = {"suite", "case", "method", "phase", "inputs", "answer"}


def predictions():
    partial = {r["case"]: r for r in cm.stored("partialdict")}
    refs = {r["case"]: r for r in cm.stored("refpack")}
    pal = {r["case"]: r for r in cm.stored("palette4")}
    route = {(r["case"], r["method"]): r for r in cm.stored("rowroute")}
    return partial, refs, pal, route


def check_traffic(r, aux):
    c.traffic(r, r)
    w, read = r["work_B"], r["work_read_B"]
    if r["phase"] == "left":
        require(read == 0, "left read right scratch")
        return
    name, method = r["case"], r["method"]
    k, m = r["k"], r["m"]
    tab = 8*((k+15) & ~15)
    partial, refs, pal, route = aux
    p = partial[name]
    out = r["dst_read_B"], r["dst_write_B"]
    if method in ("right-paired-8", "words-8"):
        expect = tab, 16*int(p["local_visits"])
    elif method == "partial":
        expect = tab+16*int(p["classes"]), 16*(int(p["visits"])+int(p["references"]))
        extra = 16*m if p["plan"] == "mixed" else 0
        require(out == (extra, 16*m+extra), "wrong correction traffic")
    elif method in ("gather-paired", "refpack"):
        nr = int(p["full_reads"])
        if method == "refpack":
            if name in refs:
                nr = int(refs[name]["partial_reads"])
            else:
                # The three new controls were outside the standalone
                # reference study. Bound the partial reads separately.
                require(read % 16 == 0 and 0 <= read//16-int(p["full_visits"]) <= nr,
                        "reference count on new case")
                require(w == tab+16*int(p["full_classes"]), "reference storage")
                return
        expect = tab+16*int(p["full_classes"]), 16*(int(p["full_visits"])+nr)
    elif method in ("spacing-min", "spacing-control"):
        expect = 4*k, 8*int(p["local_visits"])
    elif method == "palette":
        if name not in pal:
            require(0 <= w <= 2048 and read % 8 == 0, "palette scratch")
            return
        expect = int(pal[name]["work_B"]), int(pal[name]["table_read_B"])
    elif method in ("csr", "palette-direct"):
        expect = 0, 0
    elif method == "dense":
        expect = tab, m*tab
    else:
        require(method.startswith("route-"), "unknown method")
        key = name, method[6:]
        slabs = (k+8191)//8192
        if slabs == 1:
            require(w == read == 0, "single-slab scratch")
        if key in route:
            links = int(route[key]["links"])
            compact = "compact" in method
            # In the compact variant restoration touches both the
            # child and its parent. Later slabs can be in scratch.
            reads = (2 if compact else 1)*links + (slabs-1)*m
            if compact and w:
                reads += (slabs-1)*m
            require(read+out[0] == 16*reads, "row restoration traffic")
            if compact:
                require(out[1]-16*m*slabs == (out[0]-16*m*(slabs-1))//2, "row stores")
            else:
                require(out[1] == 16*m*slabs, "row stores")
        return
    require((w, read) == expect, f"scratch {(w, read)} != {expect}")


def extra_traffic(r, oracle):
    c.traffic(r, r)
    work, read = r["work_B"], r["work_read_B"]
    if r["phase"] == "left":
        require(read == 0, "left read scratch")
        return
    method, name, m, k = (r[k] for k in ("method", "case", "m", "k"))
    table = 8*((k+15) & ~15)
    if method == "dense":
        require((work, read) == (table, m*table), "dense traffic")
    elif method == "csr":
        require(work == read == 0, "CSR scratch")
    elif method.startswith("route-"):
        slabs = (k+8191)//8192
        base = m*16*(slabs-1)
        require(r["dst_read_B"] >= base and r["dst_write_B"] >= base+m*16, "slab sums")
        if method == "route-rebase":
            require(work == read == 0, "rebase scratch")
            # Each tree add or subtract loads a parent and a child
            # and writes one child. Every slab also writes m rows.
            require(r["dst_read_B"]-base == 2*(r["dst_write_B"]-base-m*16), "tree transforms")
        else:
            require(work in (0, m*16), "slab scratch")
    elif method == "right-paired-8":
        require(work == table and read % 16 == 0, "right table")
    elif method.startswith(("spacing-", "inline-")):
        require(work == 4*k and read % 4 == 0, "spacing table")
    elif method == "partial":
        require(work >= table and read % 16 == 0, "correction scratch")
    else:
        q = oracle[name]
        require(work == table+16*int(q["classes"]), "partial array")
        if method == "refpack":
            require(read % 16 == 0 and 0 <= read//16-int(q["records"]) <= int(q["references"]),
                    "packed reference reads")
            return
        key = {"gather-paired": "references", "scan-forward": "forward_reads",
               "scan-both": "both_reads", "scan-go": "both_reads"}[method]
        require(read == 16*(int(q["records"])+int(q[key])), "independent scan read count")


def check_extra(mode, trials, plans, ref, oracle):
    name = ref["case"]
    sc.check_plan(mode, name, plans, ref, oracle)
    if mode == "rebase":
        return
    require(all(str(oracle[name][k]) == str(ref[k]) for k in c.BASE), "different scan operands")
    spacing = ("spacing-control", "spacing-min", "inline-262", "inline-1030")
    require(len({trials[m]["fresh"]["work_read_B"] for m in spacing}) == 1,
            "right visits differ across widths")
    for method in ("scan-both", "scan-forward"):
        require(trials[method]["fresh"]["dst_read_B"] == 0, "scan read previous output")
    require(trials["scan-both"]["fresh"]["work_read_B"] == trials["scan-go"]["fresh"]["work_read_B"],
            "Go control reads")


def validate(r, ref, aux, names, oracle, mode="contest", *, cursor_adapter=False):
    require(all(str(r[k]) == str(ref[k]) for k in c.BASE), "wrong operand")
    require(r["phase"] in c.PHASES and r["method"] in names, "unknown trial")
    # Dense can borrow the existing input when no right padding is needed.
    borrowed = r["method"] == "dense" and r["k"] % 16 == 0
    empty = mode in plans4.DIRECT and not r["nnz"] and r["method"] in rc.BLANK
    require(r["arena_B"] > 0 and (empty or r["retained_B"] > 0) and r["work_B"] % 4 == 0
            and (borrowed or r["arena_B"] >= r["retained_B"]), "byte count")
    require(max(r[k] for k in ("taken", "flips", "model_mispredict")) <= r["bcc"] <= r["insns"]
            and r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"]+r["dst_read_B"] <= r["read_B"]
            and r["arena_rmiss"]+r["work_rmiss"] <= r["l1_rmiss"], "counter consistency")
    if mode == "cursorauto":
        method = cu.automatic(ref) if r["method"] == "cursor-auto" else r["method"]
        cu.check_traffic(r | {"method": method}, ref)
    elif mode == "screen":
        pruning.check_traffic(r, ref)
    elif mode == "lattice":
        lc.check_traffic(r, ref)
    elif mode in ("cut", "share", "price", "offers") and r["method"].startswith("cut-"):
        plans4.DIRECT["cut"].check_traffic(r, ref)
    elif mode == "cursor" and r["method"] in plans4.DIRECT[mode].MATCHED:
        plans4.DIRECT[mode].check_traffic(r, ref, adapter=cursor_adapter)
    elif mode == "guard" and r["method"].startswith(("share-", "prune-", "guard-")):
        plans4.DIRECT[mode].check_traffic(r, ref)
    elif mode == "mixbag" and r["method"].startswith(("bag-", "mix-")):
        plans4.DIRECT[mode].check_traffic(r, ref)
    elif mode == "bag" and r["method"].startswith("bag-"):
        plans4.DIRECT[mode].check_traffic(r, ref)
    elif mode == "offers" and r["method"].startswith(("share-", "prune-", "row-", "cap-")):
        plans4.DIRECT[mode].check_traffic(r, ref)
    elif mode in ("share", "price") and r["method"].startswith("share-"):
        plans4.DIRECT[mode].check_traffic(r, ref)
    elif mode in plans4.DIRECT or mode == "state":
        rc.check_traffic(r)
        if r["method"] in c.NAMES and r["suite"] in c.SUITES:
            check_traffic(r, aux)
    elif r["method"] in c.NAMES and r["suite"] not in ("scanedge", "rebase"):
        check_traffic(r, aux)
    else:
        extra_traffic(r, oracle)
    r.update(counts(r))


def read(stream, refs, mode="contest", *, cursor_adapter=False):
    require(not cursor_adapter or mode == "cursor", "unexpected adapter")
    if mode == "cursorauto":
        names = cursorauto.NAMES
    elif mode == "screen":
        names = pruning.screen.NAMES
    elif mode == "lattice":
        names = lc.lat.NAMES
    else:
        names = state.NAMES if mode == "state" else plans4.names(mode, False)
    oracle = sc.read_controls() if mode == "scans" else None
    reader = csv.DictReader(stream)
    require(reader.fieldnames == HEADER, "unexpected columns")
    data = defaultdict(lambda: defaultdict(dict))
    expected = cm.expected(refs) if mode == "contest" else None
    aux = predictions() if mode not in ("state", "lattice", "screen", "cursorauto") else None
    for i, r in enumerate(reader, 2):
        try:
            require(None not in r and all(r.values()), "fields")
            for k in r.keys()-TEXT:
                require(r[k].isascii() and r[k].isdecimal(), "invalid "+k)
                r[k] = int(r[k])
            name, method, phase = r["case"], r["method"], r["phase"]
            require(name in refs, "unexpected case")
            validate(r, refs[name], aux, names, oracle, mode, cursor_adapter=cursor_adapter)
            item = data[name][method]
            require(phase not in item, "duplicate phase")
            if item:
                previous = next(iter(item.values()))
                require(all(previous[k] == r[k] for k in c.INFO), "plan changed")
            item[phase] = r
        except ValueError as e:
            raise ValueError(f"line {i}, {r.get('case')}, {r.get('method')}: {e}") from e
    require(data.keys() == refs.keys(), "incomplete cases")
    for name, trials in data.items():
        require(set(trials) == set(names) and all(set(t) == set(c.PHASES)
                                                    for t in trials.values()), "incomplete trials")
        plans = {k: (t["fresh"]["retained_B"], t["fresh"]["work_B"]) for k, t in trials.items()}
        if mode == "contest":
            cm.check_sizes(plans, expected[name], name)
        elif mode in ("lattice", "screen", "cursorauto"):
            if mode == "cursorauto":
                pairs = cu.auto_pairs(refs[name], plans, trials)
            else:
                study = lc if mode == "lattice" else pruning
                study.check_plan(plans, refs[name])
                pairs = (lc.lat if mode == "lattice" else pruning.screen).PAIRS
            # Different scratch allocations can shift the final arrays.
            # Keep the memory reference counts fixed, allowing cache events to vary.
            for a, b in pairs:
                for field in COUNTERS:
                    if field.startswith("l1_") or field.endswith("_rmiss"):
                        continue
                    require(trials[a]["fresh"][field] == trials[b]["fresh"][field],
                            "different product "+name+" "+a+" "+field)
        elif mode == "state":
            require(set(plans.values()) == {(int(refs[name]["exact_B"]), 0)}, "changed state layout")
            require(len({t["left"]["arena_B"] for t in trials.values()}) == 1, "changed arena")
            for key in COUNTERS:
                require(len({t["fresh"][key] for t in trials.values()}) == 1,
                        "different products "+name+" "+key)
        elif mode in plans4.DIRECT:
            plans4.DIRECT[mode].check_plan(plans, refs[name])
            if "words-8" in names:
                require(trials["words-8"]["fresh"]["work_read_B"] ==
                        trials["right-paired-8"]["fresh"]["work_read_B"], "octet read count")
        else:
            check_extra(mode, trials, plans, refs[name], oracle)
    return data


def payback(extra, gain):
    """First positive N with candidate <= reference for all n >= N."""
    if gain < 0 or gain == 0 and extra > 0:
        return "never"
    if extra <= 0:
        return 1
    return (extra+gain-1)//gain


def summarize(data, pairs, names=c.NAMES):
    rows, costs, by = [], [], defaultdict(list)
    for name, trials in sorted(data.items()):
        values = {}
        for method in names:
            left, r = (trials[method][p] for p in c.PHASES)
            row = {k: r[k] for k in c.BASE+("method",)+c.INFO}
            row.update(left_work_B=r["retained_B"]+r["work_B"], left_insns=left["insns"],
                       fresh_insns=r["insns"], first_insns=left["insns"]+r["insns"])
            for k in ("read_B", "write_B", "work_read_B", "dst_read_B", "dst_write_B", "bcc",
                      "model_mispredict", "fills", "cold_B"):
                row[k] = r[k]
            values[method] = row
            rows.append(row)
        for method, ref in pairs:
            x, y = values[method], values[ref]
            extra = x["left_insns"]-y["left_insns"]
            gain = y["fresh_insns"]-x["fresh_insns"]
            costs.append(dict(suite=x["suite"], case=name, method=method, reference=ref,
                              retained_B_saved=y["retained_B"]-x["retained_B"],
                              left_work_B_saved=y["left_work_B"]-x["left_work_B"],
                              left_insns_extra=extra, fresh_insns_saved=gain,
                              first_insns_saved=gain-extra, sustained_from=payback(extra, gain)))
            for group in sorted({x["suite"], sc.cohort(x["suite"])}):
                by[group, method, ref].append((x, y))
    totals = []
    for (group, method, ref), cases in sorted(by.items()):
        r = dict(suite=group, method=method, reference=ref, cases=len(cases))
        for k in ("retained_B", "left_work_B", "arena_B", "left_insns",
                  "fresh_insns", "first_insns", "read_B", "cold_B"):
            r[k+"_wins"] = sum(x[k] < y[k] for x, y in cases)
            r[k+"_ties"] = sum(x[k] == y[k] for x, y in cases)
            r[k+"_ratio"] = cm.median_ratio((x[k], y[k]) for x, y in cases)
        totals.append(r)
    return {"summary.csv": csv_text(rows), "reuse.csv": csv_text(costs), "totals.csv": csv_text(totals)}


def render(stream, mode="contest"):
    return summarize(read(stream, plans4.archive(mode), mode), plans4.comparisons(mode, False),
                     plans4.names(mode, False))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    # Row order uses separate restore/full products, not the unified left/fresh format.
    p.add_argument("--mode", choices=[s for s in plans4.SEEDS if s != "row-order"], default="contest")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    folder = args.dir or sc.folder(args.mode)
    with (folder/"unified.csv").open() as f:
        files = render(f, args.mode)
    for key, text in files.items():
        path = folder/key
        if args.check:
            require(path.read_text() == text, "differs: "+str(path))
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
