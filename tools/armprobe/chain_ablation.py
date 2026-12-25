"""Separate the cost correction from lifting the two-interval cap.

The capped counterfactual uses the host suffix oracle and measured fixed
work outside the changing stream. It is not an additional timed method.
"""
import argparse
import csv
from pathlib import Path

if __package__:
    from . import chain_report as cr
else:
    import chain_report as cr


def render(raw):
    groups = cr.pr.read(raw, cr.inputs.TOTALS, cr.inputs.NAMES)
    out = []
    for suite in cr.inputs.TOTALS:
        for p in cr.inputs.problems(suite):
            rows = cr.pr.summarize(groups[suite, p.case], cr.inputs.NAMES)
            _, meta, _ = cr.inputs.pc.encode(p)
            cr.require(all(rows["dense"][k] == value for k, value in meta.items()), "input mismatch")
            panels = (p.n+3)//4
            for small in (False, True):
                suffix = "-bytes" if small else ""
                old, new = rows["local-two"+suffix], rows["local-chain"+suffix]
                # The same table, segment count and nonempty rows make
                # the non-stream costs, and all segment overhead, common.
                original, final = cr.tr.predict(old)[0], cr.tr.predict(new)[0]
                capped, size = 0, 0
                for cells, step in cr.inputs.pieces(p, False):
                    f, b, _, _, _ = cr.inputs.solve(cells, step, small, cap=2)
                    capped += panels*(f-(27 if any(cells) else 16))
                    size += 4+b
                cr.require(old["fresh_insns"]-new["fresh_insns"] == original-final, "fixed overhead changed")
                if small:
                    cr.require(old["retained_B"] == size >= new["retained_B"], "wrong capped size")
                else:
                    cr.require(original >= capped >= final, "wrong capped instruction optimum")
                out.append(dict(suite=suite, case=p.case, method=new["method"],
                                measured_two=old["fresh_insns"],
                                modeled_two=old["fresh_insns"]+capped-original,
                                measured_chain=new["fresh_insns"],
                                saved_by_price=original-capped, saved_by_ranges=capped-final,
                                two_B=old["retained_B"], modeled_two_B=size, chain_B=new["retained_B"]))
    cr.require(len(out) == 2*len(groups), "incomplete ablation")
    return cr.pr.panel_cost.csv_report(out)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, required=True)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as raw:
        text = render(raw)
    path = args.dir/"ablation.csv"
    if args.check:
        cr.require(path.read_text() == text, "stale attribution")
    else:
        path.write_text(text)


if __name__ == "__main__":
    main()
