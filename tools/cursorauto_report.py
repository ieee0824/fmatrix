"""Replay the A32 header decision and charge its actual preparation cost."""
import argparse
from pathlib import Path

from armprobe import cursorauto as ca
from armprobe.report import require
from chain_native import csv_text
import contest_arm as arm
import cursor_common as cu


ROOT = cu.PATH.parent.parent/"chain-cursorauto"
PAIRS = tuple(("cursor-auto", name) for name in ca.NAMES[:-1])+(
    ("cursor-merge", "prune-choice"), ("cursor-reg", "prune-choice"))


def render(stream, refs):
    cases = arm.read(stream, refs, "cursorauto")
    rows = []
    for name, plans in sorted(cases.items()):
        selected = cu.automatic(refs[name])
        auto, fixed, old = (plans[m] for m in ("cursor-auto", selected, "prune-choice"))
        prep = auto["left"]["insns"]
        extra = prep-old["left"]["insns"]
        gain = old["fresh"]["insns"]-auto["fresh"]["insns"]
        require(0 < gain and auto["fresh"]["insns"] == min(
            plans[m]["fresh"]["insns"] for m in ("cursor-merge", "cursor-reg")),
            "did not pick the smaller product")
        before = old["fresh"]["read_B"]+old["fresh"]["write_B"]
        after = auto["fresh"]["read_B"]+auto["fresh"]["write_B"]
        require(after < before, "expected lower traffic")
        rows.append(dict(suite=refs[name]["suite"], case=name, select=selected,
                         headers=refs[name]["slots"], selected_large=refs[name]["selected_large"],
                         selector_insns=prep-fixed["left"]["insns"], left_insns_extra=extra,
                         arena_B_extra=auto["left"]["arena_B"]-old["left"]["arena_B"],
                         saved_insns=gain, saved_B=before-after,
                         sustained_from=arm.payback(extra, gain)))
    return arm.summarize(cases, PAIRS, ca.NAMES) | {"decision.csv": csv_text(rows)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=ROOT)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as f:
        files = render(f, cu.archive())
    for name, text in files.items():
        path = args.dir/name
        if args.check:
            require(path.read_text() == text, "changed automatic cursor results "+name)
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
