"""Independent input geometry and byte/operation checks for Paired8."""
from collections import Counter
import csv
import io

if __package__:
    from . import base8_report as old, chain_cases as chains, rightmost as s
else:
    import base8_report as old
    import chain_cases as chains
    import rightmost as s

base, require = old.base, old.require
DEFAULT = old.DEFAULT.parent/"chain-rightmost"
FIELDS = s.BASE+("method", "phase")+s.INFO
HEADER = list(FIELDS)+base.cr.hr.COUNTERS
ENCODE = base.cr.hr.pr.panel_cost.csv_report


def extra_cases():
    tables = []
    for suite in ("redesign", "heldout"):
        for p in s.problems(suite):
            _, inputs, answer = s.pc.frame(p)
            total = Counter()
            for cells, step in chains.pieces(p, False):
                # Check the added inputs independently of Go's
                # prefix DP by the pre-existing suffix tiling oracle.
                _, size, h, d, e = chains.solve(cells, step)
                total.update(retained_B=4+size, records=e, dense_pairs=8*d,
                             dense_segments=int(h > 0), mixed=int(h > 0 and e > 0), extra=max(h-1, 0),
                             sections=int(e > 0), octets=e//8)
            tables.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=p.n,
                               nnz=len(p.a)-p.a.count(0), inputs=inputs, answer=answer,
                               **total, work_B=8*((p.k+15) & ~15)))
    return ENCODE(tables)


def references(verify=False, path=DEFAULT):
    refs = {}
    with (old.DEFAULT/"summary.csv").open() as f:
        for ref in csv.DictReader(f):
            if ref["method"] == "base-8":
                words = int(ref["retained_B"])+4*(int(ref["octets"])+int(ref["groups"]))
                refs[ref["suite"], ref["case"]] = dict(ref, retained_B=str(words))
    if verify:
        for suite in s.base8.SUITES:
            for meta in s.base8.series(suite)[1]:
                ref = refs[meta["suite"], meta["case"]]
                require(all(ref[k] == str(v) for k, v in meta.items()), "old input mismatch")
    geometry = (path/"controls.csv").read_text()
    if verify:
        require(geometry == extra_cases(), "new input or independent geometry mismatch")
    for ref in csv.DictReader(io.StringIO(geometry)):
        key = ref["suite"], ref["case"]
        require(key not in refs, "repeated new case")
        refs[key] = ref
    require(Counter(suite for suite, _ in refs) == s.SUITES, "wrong input count")
    return refs


def validate(r, ref):
    w, old_layout, _, _ = s.NAMES
    e, h, g, z, p, u = (r[k] for k in ("records", "octets", "groups", "sections", "prefix", "only"))
    require(h == int(ref["octets"]) and z == int(ref["sections"]) and
            0 <= e-8*h <= 7*z and 0 <= g <= h and r["checksum"] <= 0xffffffff, "counts")
    require(r["work_B"] == 8*((r["k"]+15) & ~15) and r["arena_B"] >= r["retained_B"], "allocation")
    plain = 4*(r["m"]*((r["k"]+8191)//8192)+e+r["extra"]+r["mixed"])+2*r["dense_pairs"]
    require(plain == int(ref["retained_B"]), "words geometry")
    if r["method"] == w:
        require(p == u == 0 and g == h and r["retained_B"] == plain, "ordinary words")
    else:
        require(0 <= u <= p <= min(g, z) and g <= 512*p and
                z-u <= e-8*g <= 116*(z-u) and r["retained_B"] == plain-4*(h+g), "short groups")
        if "checksum" in ref and r["method"] == old_layout:
            require(all(str(r[k]) == ref[k] for k in ("checksum", "groups", "prefix", "only")),
                    "changed baseline")


def predicted(r):
    h, c, z, u = (r[k] for k in ("octets", "groups", "sections", "only"))
    old_layout = r["method"] == "base-8"
    return dict(insns=4*z-6*u+23*h-(8 if old_layout else 24)*c, bcc=2*z-3*u,
                loads=10*h-(1 if old_layout else 6)*c, stores=0,
                read_B=5*h-(2 if old_layout else 6)*c, write_B=0,
                stack_read_B=4*c, arena_read_B=5*h-(6 if old_layout else 10)*c, work_read_B=0)


def read(stream, verify=False):
    data = base.read_rows(stream, references(verify), s, FIELDS, validate)
    for key, trials in data.items():
        for phase in ("fresh", "core"):
            w, b, a, r = (trials[t][phase] for t in s.NAMES)
            require(all(b[k] == a[k] for k in ("groups", "prefix", "only", "arena_B")), "layout geometry")
            require(r["prefix"] == a["prefix"] and r["only"] >= a["only"] and
                    a["groups"] <= r["groups"] <= a["groups"]+14*a["prefix"], "impossible regrouping")
            require(r["arena_B"] <= a["arena_B"], "extra allocation")
            if r["groups"] == a["groups"]:
                require(r["checksum"] == a["checksum"] and r["only"] == a["only"], "changed identical stream")
            if key[1].startswith("crossed"):
                require(b["groups"] == b["sections"] and r["groups"] == 2*r["sections"], "crossing count")
            if key[1] in ("unions-near", "unions-spread"):
                require(b["groups"] == r["groups"] == (992 if key[1] == "unions-near" else 0), "union groups")
            for x in (b, a, r):
                for field, delta in predicted(x).items():
                    require(x[field]-w[field] == delta,
                            f"{key} {phase} {x['method']} {field}: {x[field]-w[field]} != {delta}")
    return data


def reuse(prepare, saving):
    # Least positive t with prepare < t*saving. A temporary preparation
    # advantage that vanishes with reuse is not a sustainable payback.
    if saving < 0 or saving == 0 and prepare >= 0:
        return "never"
    return 1 if prepare < 0 else 1+prepare//saving


def summarize(data, study, fields, comparisons):
    def counts(x):
        c = 0 if x["method"] in ("words-8", "jump-words") else x["groups"]
        return dict(tails=x["records"]-8*x["octets"], residual=x["records"]-8*c)
    results = base.summarize(data, study, fields, comparisons, counts)
    ledger = []
    for (suite, case), trials in sorted(data.items()):
        for method, reference in comparisons:
            new, orig = trials[method], trials[reference]
            prep = new["left"]["insns"]-orig["left"]["insns"]
            saved = orig["fresh"]["insns"]-new["fresh"]["insns"]
            require(saved == orig["core"]["insns"]-new["core"]["insns"], "right preparation differs")
            ledger.append(dict(suite=suite, case=case, method=method, reference=reference,
                               retained_B_saved=orig["fresh"]["retained_B"]-new["fresh"]["retained_B"],
                               left_insns_extra=prep, fresh_insns_saved=saved, first_insns_saved=saved-prep,
                               sustained_after_products=reuse(prep, saved)))
    results["reuse.csv"] = ENCODE(ledger)
    return results


def render(stream, verify=False):
    w, b, a, r = s.NAMES
    return summarize(read(stream, verify), s, FIELDS, ((b, w), (a, b), (a, w), (r, a), (r, w)))


if __name__ == "__main__":
    base.main(DEFAULT, render)
