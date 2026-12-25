"""Compare measured cursor phases, the extra frame and the fixed threshold rule."""
import argparse

from armprobe.report import require
from chain_native import csv_text
import contest_arm as arm
import cursor_common as cu
import price_common as pc


ROOT = cu.PATH.parent
FIELDS = ("insns", "read_B", "write_B", "stack_read_B", "stack_write_B")


def io(row):
    return row["read_B"]+row["write_B"]


def verify_adapter(baseline, original):
    for method in cu.cursor.NAMES:
        x, y = baseline[method]["fresh"], original[method]["fresh"]
        extra = (30, 56, 52, 52, 52) if method.startswith("cursor-reg") else (0,)*5
        require(tuple(y[k]-x[k] for k in FIELDS) == extra, "nonconstant calling cost "+method)
        for k in ("work_B", "retained_B", "dst_read_B", "dst_write_B", "work_read_B"):
            require(x[k] == y[k], "changed payload "+method)


def inspect(r, plans):
    out = {k: r[k] for k in ("suite", "case")}
    out["winner"] = pc.choice(r)
    for kind, ref, reg in (("raw", "share-direct", "cursor-reg-raw"),
                           ("selected", "prune-choice", "cursor-reg")):
        a, b = plans[ref]["fresh"], plans[reg]["fresh"]
        m = cu.counters(r, "cursor-merge") if kind == "selected" else None
        name = cu.resolve(r, ref)
        v, u = pc.detail(r, name)[5:7]
        h, large = int(r["slots"]), int(r[kind+"_large"])
        predicted = (7*large <= 1+h+2*u)
        require(a["retained_B"] == b["retained_B"] and a["work_B"] == b["work_B"],
                "different allocations")
        # Accumulate each independent source of the change, including
        # cases where both streams are needed in the same header.
        require(a["insns"]-b["insns"] == 5+2*v+h+2*u-7*large and
                io(a)-io(b) == 20+8*v+4*h-8*large, "unexpected A32 difference")
        out.update({kind+"_"+k: value for k, value in dict(
            headers=h, referenced=v, explicit=u, large=large, mixed=int(r[kind+"_mixed"]),
            reference_insns=a["insns"], register_insns=b["insns"],
            reference_B=io(a), register_B=io(b)).items()})
        if m is None:
            continue
        merged = plans["cursor-merge"]["fresh"]
        pc.check_counters(merged, m)
        require(predicted == (b["insns"] <= merged["insns"]), "unexpected threshold")
        selected = reg if predicted else "cursor-merge"
        best = plans[selected]["fresh"]
        require(best["insns"] < a["insns"] and io(best) <= io(merged) < io(a),
                "non-improving cursor choice")
        out.update(merge_insns=merged["insns"], merge_B=io(merged), select=selected,
                   selected_insns=best["insns"], selected_B=io(best),
                   saved_insns=a["insns"]-best["insns"], saved_B=io(a)-io(best))
    return out


def render():
    refs = cu.archive()
    with (ROOT/"unified.csv").open() as f:
        data = arm.read(f, refs, "cursor")
    with (ROOT/"adapter.csv").open() as f:
        first = arm.read(f, refs, "cursor", cursor_adapter=True)
    rows = []
    for name, r in sorted(refs.items()):
        verify_adapter(data[name], first[name])
        rows.append(inspect(r, data[name]))
    return csv_text(rows)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    result = render()
    path = ROOT/"selection.csv"
    if args.check:
        require(path.read_text() == result, "different cursor choices")
    else:
        path.write_text(result)


if __name__ == "__main__":
    main()
