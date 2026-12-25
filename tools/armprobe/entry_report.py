"""Reconcile every computed branch destination with the original record counts."""
import csv
from collections import Counter

if __package__:
    from . import countdown_report as cd, entry as s
else:
    import countdown_report as cd
    import entry as s

require, base = cd.require, cd.base
DEFAULT = cd.DEFAULT.parent/"chain-entry"
FIELDS = s.BASE+("method", "phase")+s.INFO
TARGETS = s.o.probe.ENTRIES
HEADER = list(FIELDS)+base.cr.hr.COUNTERS+list(TARGETS)


def references(verify=False):
    refs = {}
    with (cd.DEFAULT/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            key = r["suite"], r["case"]
            if r["method"] == "words-8":
                refs[key] = r
            elif r["method"] == "walk-8":
                refs[key]["walk"] = r
    require(Counter(a for a, _ in refs) == s.SUITES, "not enough references")
    if verify:
        for suite in s.SUITES:
            for case in s.series(suite)[1]:
                old = refs[suite, case["case"]]
                require(all(str(v) == old[k] for k, v in case.items()), "input mismatch")
    return refs


def validate(row, ref):
    compact = row["method"] in ("walk-8", "jump-walk")
    control = ref["walk"] if compact else ref
    require(all(str(row[k]) == control[k] for k in
                ("checksum", "groups", "sections", "octets", "prefix", "only", "retained_B")),
            "changed payload or counts")
    require(row["arena_B"] >= row["retained_B"], "allocation smaller than retained")
    h = [row[k] for k in s.REMAINDERS]
    require(sum(h) == row["sections"] and sum(h[4:]) == int(ref["tail4"]) and
            sum(i*n for i, n in enumerate(h)) == row["records"]-8*row["octets"], "tail counts")
    targets = [0]*8
    if row["phase"] != "left" and row["method"] in ("jump-words", "jump-walk"):
        # The suffix contains E-8C positions. The skip is -E modulo
        # eight. Sections entirely covered by the prefix never jump.
        targets = [h[-i % 8] for i in range(8)]
        targets[0] -= row["only"]
    require(targets == [row[k] for k in TARGETS], "unexpected indirect targets")


def predicted(r):
    z, c, p, u = (r[k] for k in ("sections", "groups", "prefix", "only"))
    j = sum(r[k] for k in s.REMAINDERS[4:])
    n = z-r["rem0"]
    t = r["records"]-8*r["octets"]-4*j
    if r["method"] == "jump-words":
        return dict(insns=-4*z+2*n-j-2*t, bcc=-3*z+n-t, read_B=0, write_B=0, loads=0,
                    stores=0, work_read_B=0, stack_read_B=0, arena_read_B=0)
    ds = cd.predicted(dict(r, method="walk-8", tail4=j))
    if r["method"] == "jump-walk":
        ds.update(insns=-2*z-2*u-2*c+2*p+2*n-j-2*t, bcc=-2*z+p+n-t)
    return ds


def read(stream, verify=False):
    data = base.read_rows(stream, references(verify), s, FIELDS, validate, TARGETS)
    for key, trials in data.items():
        for phase in ("fresh", "core"):
            w, a, j, k = (trials[name][phase] for name in s.NAMES)
            require(w["arena_B"] == j["arena_B"] and a["arena_B"] == k["arena_B"], "extra allocation")
            for x in (a, j, k):
                require(all(w[col] == x[col] for col in s.REMAINDERS), "different slot counts")
                cd.difference(key, phase, x, w, predicted(x))
            require(w["insns"]-k["insns"] >= k["sections"], "prefix saving bound")
            delta = 2*(k["sections"]-k["only"]-k["groups"]+k["prefix"])
            require(k["insns"]-j["insns"] == delta, "matched threshold")
    return data


def render(stream, verify=False):
    w, a, j, k = s.NAMES
    data = read(stream, verify)
    comparisons = ((j, w), (k, a), (k, w), (k, j))
    results = cd.prior.summarize(data, s, FIELDS, comparisons)
    rows = []
    for (suite, name), trials in sorted(data.items()):
        for method in (j, k):
            r = trials[method]["fresh"]
            gap = r["groups"]-r["prefix"]-(r["sections"]-r["only"]) if method == k else ""
            rows.append(dict(suite=suite, case=name, method=method,
                             target_count=sum(r[t] for t in TARGETS),
                             **{t: r[t] for t in TARGETS}, margin=gap,
                             insns_saved=trials[j]["fresh"]["insns"]-r["insns"]))
    results["targets.csv"] = cd.prior.ENCODE(rows)
    return results


if __name__ == "__main__":
    base.main(DEFAULT, render)
