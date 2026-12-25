"""Validate the signed suffix counts and their instruction budgets."""
import csv

if __package__:
    from . import right_report as prior, countdown as s
else:
    import right_report as prior
    import countdown as s

require, base = prior.require, prior.base
DEFAULT = prior.DEFAULT.parent/"chain-countdown"
FIELDS = s.BASE+("method", "phase")+s.INFO
HEADER = list(FIELDS)+base.cr.hr.COUNTERS


def references(verify=False):
    refs = {}
    with (prior.DEFAULT/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            key = r["suite"], r["case"]
            if r["method"] == "words-8":
                refs[key] = r
            elif r["method"] == "paired-8":
                refs[key]["compact"] = r
    if verify:
        for name in s.previous.SUITES:
            for case in s.series(name)[1]:
                old = refs[name, case["case"]]
                require(all(str(v) == old[k] for k, v in case.items()), "input mismatch")
    for n, meta in enumerate(s.series("countedge")[1]):
        cells = meta["m"]
        size = 16+2*n
        z = 1+2*int(n > 0)
        h = 2+2*(n//8)
        counts = dict(retained_B=4*(cells+size), records=size, dense_pairs=0, dense_segments=0,
                      mixed=0, extra=0, sections=z, octets=h, work_B=meta["k"]*8,
                      tail4=2*((n//4) % 2))
        refs["countedge", meta["case"]] = {k: str(v) for k, v in (meta | counts).items()}
    require(len(refs) == sum(s.SUITES.values()), "reference count")
    return refs


def validate(row, ref):
    name = row["method"]
    h, c, z, p, u, t, j = (row[k] for k in
                             ("octets", "groups", "sections", "prefix", "only", "records", "tail4"))
    require(h == int(ref["octets"]) and z == int(ref["sections"]) and
            0 <= j <= z and 0 <= t-8*h-4*j <= 3*z, "tail geometry")
    if "tail4" in ref:
        require(j == int(ref["tail4"]), "wrong partial quartet")
        if name != "words-8":
            require((c, p, u) == (2, 1, 1), "wrong boundary groups")
    if name == "words-8":
        require(c == h and p == u == 0, "ordinary groups")
        expected = int(ref["retained_B"])
    else:
        require(0 <= u <= p <= min(z, c) and c <= min(h, 512*p) and
                z-u <= t-8*c <= 116*(z-u), "wrong short count")
        expected = int(ref["retained_B"])-(4*(h+c) if name == "paired-8" else 8*c)
    require(row["retained_B"] == expected and row["arena_B"] >= expected and
            0 <= row["checksum"] <= 0xffffffff, "storage")
    if "compact" in ref:
        ref_plan = ref if name == "words-8" else ref["compact"]
        require(all(str(row[k]) == ref_plan[k] for k in ("groups", "prefix", "only")), "changed grouping")
        if name in ("words-8", "paired-8"):
            require(str(row["checksum"]) == ref_plan["checksum"], "changed control")


def predicted(r):
    if r["method"] == "paired-8":
        return prior.predicted(r)
    h, c, p, u, j = (r[k] for k in ("octets", "groups", "prefix", "only", "tail4"))
    saved = c-p if r["method"] == "walk-8" else 0
    return dict(insns=-c+p-4*u+2*(h-c)+j-saved, bcc=p-2*u+(h-c)+j,
                loads=4*c-saved, stores=0, read_B=-c-4*saved, write_B=0,
                stack_read_B=4*(c-saved), arena_read_B=-5*c, work_read_B=0)


def difference(key, phase, current, reference, delta):
    for field, d in delta.items():
        v = current[field]-reference[field]
        require(v == d, f"{key} {phase} {current['method']} {field}: {v} != {d}")


def read(stream, verify=False):
    data = base.read_rows(stream, references(verify), s, FIELDS, validate)
    for key, trials in data.items():
        for phase in ("fresh", "core"):
            w, b, r, a = (trials[t][phase] for t in s.NAMES)
            require(w["tail4"] == b["tail4"] == r["tail4"] == a["tail4"], "different tails")
            require(r["arena_B"] == a["arena_B"], "different allocations")
            if a["groups"] == a["prefix"]:
                require(a["checksum"] == r["checksum"], "unchanged anchors expected")
            for x in (b, r, a):
                difference(key, phase, x, w, predicted(x))
    return data


def render(stream, verify=False):
    w, b, r, a = s.NAMES
    return prior.summarize(read(stream, verify), s, FIELDS, ((r, w), (r, b), (a, w), (a, r), (a, b)))


if __name__ == "__main__":
    base.main(DEFAULT, render)
