"""Verify the observed nine-way dispatch, instruction limit and storage optimum."""
import csv
from collections import Counter

if __package__:
    from . import direct_entry as s, entry_report as er
else:
    import direct_entry as s
    import entry_report as er

require, base, prior = er.require, er.base, er.cd.prior
DEFAULT = er.DEFAULT.parent/"chain-direct-entry"
FIELDS = s.BASE+("method", "phase")+s.INFO
TARGETS = er.TARGETS+("jump8",)
HEADER = list(FIELDS)+base.cr.hr.COUNTERS+list(TARGETS)


def references(verify=False):
    with (er.DEFAULT/"summary.csv").open() as f:
        refs = {(r["suite"], r["case"]): r for r in csv.DictReader(f) if r["method"] == "jump-words"}
    require(Counter(a for a, _ in refs) == s.SUITES, "missing inputs")
    with (prior.DEFAULT/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            if r["method"] != "right-paired-8":
                continue
            old = refs[r["suite"], r["case"]]
            require(all(old[k] == r[k] for k in s.BASE), "unmatched rightmost reference")
            old["opt"] = tuple(int(r[k]) for k in ("groups", "prefix", "only"))
    for (suite, _), r in refs.items():
        if suite == "countedge":
            r["opt"] = (2, 1, 1)
        require("opt" in r, "missing rightmost counts")
    if verify:
        for suite in s.SUITES:
            for case in s.series(suite)[1]:
                old = refs[suite, case["case"]]
                require(all(str(v) == old[k] for k, v in case.items()), "input mismatch")
    return refs


def validate(row, ref):
    raw = row["method"] == "jump-words"
    require(all(str(row[k]) == ref[k] for k in ("sections", "octets")+s.REMAINDERS), "changed geometry")
    c, p, u = (row[k] for k in ("groups", "prefix", "only"))
    if raw:
        require(c == row["octets"] and p == u == 0 and str(row["checksum"]) == ref["checksum"],
                "raw stream changed")
        c = 0
    else:
        require(0 <= u <= p <= min(c, row["sections"]) and c <= min(512*p, row["octets"]) and
                u == ref["opt"][2], "invalid short count")
        if row["method"] == "direct-all":
            require((c, p, u) == ref["opt"], "did not attain maximum")
        if not c:
            require(str(row["checksum"]) == ref["checksum"], "raw words changed")
    require(row["retained_B"] == int(ref["retained_B"])-8*c and row["arena_B"] >= row["retained_B"]
            and row["checksum"] < 2**32, "wrong size or checksum")
    h = [row[k] for k in s.REMAINDERS]
    require(sum(h) == row["sections"] and
            sum(i*n for i, n in enumerate(h)) == row["records"]-8*row["octets"], "inconsistent tails")
    targets = [0]*9
    if row["phase"] != "left":
        targets = [h[-i % 8] for i in range(8)]+[p]
        targets[0] -= u
    require(targets == [row[k] for k in TARGETS], "wrong A32 target histogram")


def predicted(row):
    c, p, u = (row[k] for k in ("groups", "prefix", "only"))
    return dict(insns=-2*c+2*p+3*(p-u), bcc=p, loads=3*c+p, stores=0,
                read_B=-5*c+4*p, write_B=0, stack_read_B=4*p, arena_read_B=-5*c, work_read_B=0)


def allowance(w, a, local, budget):
    # Reconstruct both deferred classes from two independent aggregate differences.
    skipped = a["prefix"]-local["prefix"]
    twos = a["groups"]-local["groups"]-skipped
    ones = skipped-twos
    available = w["insns"]-local["insns"]
    require(min(twos, ones, available) >= 0, "negative allowance or class count")
    buy2 = min(twos, available)
    buy1 = min(ones, (available-buy2)//3)
    require(budget["groups"] == local["groups"]+2*buy2+buy1 and
            budget["prefix"] == local["prefix"]+buy2+buy1 and
            budget["insns"] == local["insns"]+buy2+3*buy1 <= w["insns"], "incorrect budget")
    for x in (a, local):
        if x["groups"] == budget["groups"]:
            require(x["checksum"] == budget["checksum"], "same plan, different stream")
    return dict(available=available, twos=twos, ones=ones, buy2=buy2, buy1=buy1,
                remaining=available-buy2-3*buy1, extra_B_saved=8*(2*buy2+buy1))


def read(stream, verify=False):
    data = base.read_rows(stream, references(verify), s, FIELDS, validate, TARGETS)
    for key, trials in data.items():
        for phase in ("fresh", "core"):
            w, a, local, budget = (trials[n][phase] for n in s.NAMES)
            for x in (a, local, budget):
                er.cd.difference(key, phase, x, w, predicted(x))
            allowance(w, a, local, budget)
    return data


def render(stream, verify=False):
    w, a, local, budget = s.NAMES
    data = read(stream, verify)
    results = prior.summarize(data, s, FIELDS, ((a, w), (local, w), (budget, w), (budget, local)))
    rows, plans = [], []
    for (suite, name), trials in sorted(data.items()):
        for method in s.NAMES:
            r = trials[method]["fresh"]
            rows.append(dict(suite=suite, case=name, method=method,
                             target_count=sum(r[t] for t in TARGETS),
                             **{t: r[t] for t in TARGETS}))
        plans.append(dict(suite=suite, case=name, **allowance(*(trials[m]["fresh"] for m in s.NAMES))))
    results["targets.csv"] = prior.ENCODE(rows)
    results["budget.csv"] = prior.ENCODE(plans)
    return results


if __name__ == "__main__":
    base.main(DEFAULT, render)
