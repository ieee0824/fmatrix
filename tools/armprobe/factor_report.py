"""Audit incidence dictionaries, retained plus working storage, and both product phases."""
import argparse
from collections import Counter, defaultdict
import csv
from statistics import median
from pathlib import Path

if __package__:
    from . import countdown_report as cd, factors as f, factor_oracle as oracle
else:
    import countdown_report as cd
    import factors as f
    import factor_oracle as oracle


old, base, require = cd.prior, cd.base, cd.require
DEFAULT = old.DEFAULT.parent/"chain-factors"
FIELDS = f.BASE+("method", "phase")+f.INFO
HEADER = list(FIELDS)+base.cr.hr.COUNTERS
COMPARISONS = ((1, 0), (2, 0), (3, 1), (3, 2), (3, 0))


def references(verify=False, folder=DEFAULT):
    text = (folder/"controls.csv").read_text()
    if verify:
        require(oracle.controls() == text, "independent class or checksum mismatch")
    rows = list(csv.DictReader(text.splitlines()))
    refs = {(r["suite"], r["case"]): r for r in rows}
    require(len(refs) == len(rows) and Counter(k[0] for k in refs) == f.SUITES, "case count")
    with (old.DEFAULT/"summary.csv").open() as stream:
        for row in csv.DictReader(stream):
            key = row["suite"], row["case"]
            if row["method"] in f.NAMES[:2] and key in refs:
                require(all(row[k] == refs[key][k] for k in f.BASE), "different operands or answer")
                refs[key][row["method"]] = row
    require(all(all(m in r for m in f.NAMES[:2]) for r in refs.values()), "incomplete controls")
    return refs


def validate(r, ref):
    require(all(str(r[k]) == ref[k] for k in f.BASE), "changed input")
    name = r["method"]
    d, s, z = (r[k] for k in ("classes", "references", "end_words"))
    table = 8*((r["k"]+15) & ~15)
    if name in f.NAMES[:2]:
        require(not (d or s or z) and all(str(r[k]) == ref[name][k] for k in f.INFO
            if k not in ("classes", "references", "end_words", "arena_B")), "changed row-local plan")
    else:
        require(not any(r[k] for k in ("dense_pairs", "dense_segments", "mixed", "extra")),
                "unexpected dense interval")
        require(all(str(r[k]) == ref[k] for k in
                    ("records", "sections", "octets", "classes", "references", "end_words")), "classes")
        compact = name in ("factor-paired", "gather-paired")
        h, g = r["octets"], int(ref["groups"])
        v = r["records"]
        require(0 < d <= v <= int(ref["original_pairs"]) <= r["nnz"] and
                d <= s <= int(ref["original_pairs"]) and z in (0, r["m"]) and
                0 <= g <= h <= v//8 and 0 <= int(ref["only"]) <= int(ref["prefix"]) <= g and
                r["groups"] == (g if compact else h) and
                all(r[k] == (int(ref[k]) if compact else 0) for k in ("prefix", "only")), "groups")
        size = 4*(v+d*((r["k"]+8191)//8192)+z)+2*s
        require(r["retained_B"] == size-(4*(h+g) if compact else 0), "retained size")
        require(r["checksum"] == int(ref["paired_checksum" if compact else "words_checksum"]), "stream")
    require(r["arena_B"] >= r["retained_B"] and r["work_B"] == table+16*d, "allocation")
    left = r["phase"] == "left"
    require(r["dst_read_B"] == 0 and r["dst_write_B"] == (0 if left else 16*r["m"]) and
            r["work_read_B"] == (0 if left else 16*(r["records"]+r["dense_pairs"]+s)), "traffic")
    require(max(r[k] for k in ("taken", "flips", "model_mispredict")) <= r["bcc"] <= r["insns"] and
            r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"] <= r["read_B"] and
            r["arena_rmiss"]+r["work_rmiss"] <= r["l1_rmiss"], "counter consistency")
    r.update(f.o.h.counts(r))


def read(stream, verify=False, folder=DEFAULT, study=f):
    data = defaultdict(lambda: defaultdict(dict))
    refs = references(verify, folder)
    reader = csv.DictReader(stream)
    require(reader.fieldnames == HEADER, "columns")
    for line, row in enumerate(reader, 2):
        try:
            require(None not in row and all(row.values()), "fields")
            for k in row.keys()-base.cr.hr.pr.STR:
                require(row[k].isascii() and row[k].isdecimal(), "invalid "+k)
                row[k] = int(row[k])
            key = row["suite"], row["case"]
            name, phase = row["method"], row["phase"]
            require(key in refs and name in study.NAMES and phase in f.PHASES, "unknown trial")
            validate(row, refs[key])
            phases = data[key][name]
            require(phase not in phases, "duplicate trial")
            require(not phases or all(row[k] == next(iter(phases.values()))[k] for k in f.INFO),
                    "plan differs between phases")
            phases[phase] = row
        except ValueError as err:
            raise ValueError(f"line {line}: {err}") from err
    require(data.keys() == refs.keys() and all(set(trials) == set(study.NAMES) and
            all(set(p) == set(f.PHASES) for p in trials.values()) for trials in data.values()), "incomplete")
    for key, trials in data.items():
        for phase in ("fresh", "core"):
            for i in range(0, len(study.NAMES), 2):
                raw, paired = (trials[name][phase] for name in study.NAMES[i:i+2])
                cd.difference(key, phase, paired, raw, old.predicted(paired))
            for a, b in zip(study.NAMES[2:4], study.NAMES[4:]):
                x, y = trials[a][phase], trials[b][phase]
                require(all(x[k] == y[k] for k in f.INFO+("work_read_B",)), "gather operands changed")
    return data


def render(stream, verify=False, folder=DEFAULT, study=f, comparisons=COMPARISONS):
    data = read(stream, verify, folder, study)
    pairs = [(study.NAMES[a], study.NAMES[b]) for a, b in comparisons]
    files = base.summarize(data, study, FIELDS, pairs, lambda r: {
        "left_work_B": r["retained_B"]+r["work_B"],
        "pair_visits": r["records"]+r["dense_pairs"],
        "partial_reads": r["references"]})
    reuse, cohorts = [], defaultdict(list)
    for (suite, case), trials in sorted(data.items()):
        for name, ref in pairs:
            a, b = trials[name], trials[ref]
            prep = a["left"]["insns"]-b["left"]["insns"]
            gain = b["fresh"]["insns"]-a["fresh"]["insns"]
            require(gain == b["core"]["insns"]-a["core"]["insns"], "right table mismatch")
            x, y = a["fresh"], b["fresh"]
            total_x, total_y = (r["retained_B"]+r["work_B"] for r in (x, y))
            reuse.append(dict(suite=suite, case=case, method=name, reference=ref,
                              retained_B_saved=y["retained_B"]-x["retained_B"],
                              left_work_B_saved=total_y-total_x,
                              left_insns_extra=prep, fresh_insns_saved=gain,
                              first_insns_saved=gain-prep, sustained_after_products=old.reuse(prep, gain)))
            entry = dict(left_work_B=total_x/total_y, retained_B=x["retained_B"]/y["retained_B"],
                         work_B=x["work_B"]/y["work_B"], arena_B=x["arena_B"]/y["arena_B"],
                         fresh_insns=x["insns"]/y["insns"], core_insns=a["core"]["insns"]/b["core"]["insns"],
                         first_insns=(a["left"]["insns"]+x["insns"])/(b["left"]["insns"]+y["insns"]))
            for cohort in (suite, "known66" if suite not in ("redesign", "heldout") else None):
                if cohort:
                    cohorts[cohort, name, ref].append(entry)
    totals = []
    for (suite, name, ref), rows in sorted(cohorts.items()):
        t = dict(suite=suite, method=name, reference=ref, cases=len(rows))
        for k in rows[0]:
            t[k+"_wins"] = sum(x[k] < 1 for x in rows)
            t[k+"_ratio"] = f"{median(x[k] for x in rows):.6f}"
        totals.append(t)
    files["reuse.csv"] = old.ENCODE(reuse)
    files["totals.csv"] = old.ENCODE(totals)
    return files


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir", type=Path, default=DEFAULT)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--verify-inputs", action="store_true")
    args = ap.parse_args()
    with (args.dir/"unified.csv").open() as stream:
        for name, text in render(stream, args.verify_inputs, args.dir).items():
            if args.check:
                require((args.dir/name).read_text() == text, "stale "+name)
            else:
                (args.dir/name).write_text(text)


if __name__ == "__main__":
    main()
