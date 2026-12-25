"""Shared identities and controls for the 85 fixed four-column products."""
from collections import Counter
import csv
from pathlib import Path

from armprobe import contest
from armprobe.report import require
import factor_inputs
import partialdict


ROOT = Path(__file__).resolve().parents[1]
RESULTS = ROOT/"results"
ARM, HOST = RESULTS/"chain-contest", RESULTS/"chain-contest-native"
FIXTURES = factor_inputs.DIRECTORY
NAMES = contest.NAMES + ("local-chain", "base-8", "paired-8", "walk-8", "factor-paired",
                         "gather-words", "spacing-390", "spacing-1030", "csr3")


def archive(write_extra=False):
    refs = partialdict.cases(FIXTURES if write_extra else None)
    for r in refs.values():
        if r["suite"] == "partial":
            r["suite"] = "mixed"
    require(Counter(r["suite"] for r in refs.values()) == contest.SUITES, "case count")
    return refs


def cohort(s):
    return s if s in {"heldout", "redesign", "mixed", "freshgraph", "revalue", "bursts", "rawedge",
                      "blends", "jointedge", "prior6", "occupancy", "scaleedge",
                      "newhb", "variable", "cutedge", "cutwide", "shareedge", "conflict", "loopedge",
                      "offerhb", "frontier", "bagmix", "bagedge", "ucifeat", "mixedges",
                      "guardedge", "guardblocks", "cursoredge"} else "known66"


def median_ratio(pairs):
    """An empty reference payload has no ratio. Never drop the case."""
    from statistics import median
    data = list(pairs)
    if any(not y for _, y in data):
        return "NA"
    return f"{median(x/y for x, y in data):.8f}"


def comparisons(native=False):
    families = ("partial", "refpack", "route-compact", "palette", "palette-direct",
                "spacing-min", "gather-paired", "right-paired-8")
    controls = ("right-paired-8", "dense", "csr") + (("csr3", "local-chain") if native else ())
    out = [(a, b) for a in families for b in controls if a != b]
    out.extend([("partial", "gather-paired"), ("refpack", "gather-paired"),
                ("refpack", "partial"), ("route-bytes", "route-star"),
                ("route-hamming", "route-star"), ("route-bytes", "route-hamming"),
                ("route-compact-hamming", "route-hamming"), ("route-compact", "route-bytes"),
                ("route-compact", "route-compact-hamming"), ("route-compact", "route-star"),
                ("palette", "palette-direct"), ("spacing-min", "spacing-control"),
                ("right-paired-8", "words-8")])
    if native:
        out.extend([("factor-paired", "right-paired-8"), ("refpack", "factor-paired"),
                    ("partial", "factor-paired"), ("gather-paired", "factor-paired"),
                    ("gather-paired", "gather-words"), ("spacing-390", "spacing-control"),
                    ("spacing-1030", "spacing-control"), ("base-8", "words-8"),
                    ("paired-8", "base-8"), ("right-paired-8", "paired-8"),
                    ("walk-8", "right-paired-8"), ("right-paired-8", "base-8")])
    require(len(set(out)) == len(out), "duplicate control")
    return out


def stored(path, field="summary.csv"):
    with (RESULTS/path/field).open() as f:
        yield from csv.DictReader(f)


def expected(refs):
    """Cross-check operand bytes against each standalone experiment.

    The right-table layout of the assembly kernels differs between
    ARMv6 and arm64. Use the actual word counts in those comparisons.
    """
    data = {name: {} for name in refs}

    def add(r, method, left, work=None):
        case = r["case"]
        if case not in data:
            return
        require(all(str(refs[case][k]) == r[k] for k in ("m", "k")), "wrong dimensions")
        key = int(r[left]), (int(r[work]) if work else None)
        old = data[case].get(method)
        if old:
            require(old[0] == key[0], "retained bytes disagree")
        data[case][method] = key

    for r in stored("chain-gather"):
        add(r, r["method"], "retained_B")
    for r in stored("partialdict"):
        add(r, "right-paired-8", "local_left_B")
        add(r, "gather-paired", "full_left_B")
        add(r, "factor-paired", "full_left_B")
        add(r, "partial", "retained_B")
    for r in stored("rowroute"):
        if r["method"] != "local":
            add(r, "route-"+r["method"], "retained_B", "work_B")
    for r in stored("refpack"):
        add(r, "refpack", "packed_left_B")
    for r in stored("palette4"):
        for key in ("csr", "csr3"):
            add(r, key, key+"_B")
        add(r, "palette", "palette_B", "work_B")
        add(r, "palette-direct", "palette_B")
    for r in stored("spacingcode", "sizes.csv"):
        add(r, "spacing-control", "control_B")
        add(r, "spacing-min", "retained_B")
        add(r, "spacing-390", "span390_retained_B")
        if r["overflow"] == "false":
            add(r, "spacing-1030", "span1030_retained_B")
    return data


def check_sizes(plans, expected, label):
    def total(method):
        return sum(plans[method])

    for name, (left, work) in expected.items():
        if name in plans:
            a, b = plans[name]
            require(a == left and (work is None or b == work), f"{label} {name} archive bytes")
    for name in ("csr", "palette-direct"):
        require(plans[name][1] == 0, f"{label} {name} scratch")
    require(plans["palette"][0] == plans["palette-direct"][0], f"{label} palette encoding")
    require(plans["refpack"][1] == plans["gather-paired"][1] and
            plans["refpack"][0] <= plans["gather-paired"][0], f"{label} reference cap")
    require(total("partial") <= total("right-paired-8"), f"{label} dictionary cap")
    require(plans["spacing-min"][0] <= plans["spacing-control"][0], f"{label} gap cap")
    require(plans["route-compact"][0] <= plans["route-compact-hamming"][0], f"{label} tree cap")
