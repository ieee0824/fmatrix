"""Compare two equivalent calculations on the same signed packed bytes."""
import argparse
from pathlib import Path
import random

import paired_windows
from part_windows import QUALITY, check


METHODS = ["std32", "best32", "std512", "best512", "fit"]
REFS = {}
for plan, ref in (("peak32","std32"), ("match32","std32"), ("tight32","best32"),
                  ("fit","best512"), ("match512","std512"), ("tight512","best512")):
    if plan not in METHODS:
        METHODS.append(plan)
    METHODS.extend([plan+"-low0", plan+"-low64", plan+"-low131072"])
    REFS[plan+"-low64"] = (plan, plan+"-low0", plan+"-low131072", ref)
    REFS[plan] = (ref,)
    REFS[plan+"-low0"] = (plan,)
    REFS[plan+"-low131072"] = (plan, ref)


def schedule(study):
    cases = [(s,1280) for s in ("q0","q11","q23","head")]
    cases += [(s,k) for s in ("down0","down11","down23") for k in (4096,4480)]
    cases.append(("mnist",784))
    if study not in ("short","short-repeat"):
        raise ValueError("unknown study")
    seed = 20270115 if study == "short" else 20270116
    shuffle = 20278115 if study == "short" else 20279116
    for w in range(4):
        copy = list(cases)
        random.Random(shuffle+w).shuffle(copy)
        for pos, (label,k) in enumerate(copy):
            m = 1024 if label == "mnist" else 384
            yield dict(window=w, position=pos, case=f"{label}-{m}x{k}@4",
                       spec=f"{label}:{k}", seed=seed, order=shuffle+(w+1)*100+pos,
                       methods=",".join(METHODS))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="short")
    ap.add_argument("--run", type=Path)
    args = ap.parse_args()
    if args.run:
        paired_windows.run(args.directory, args.run, schedule(args.study),
                           lambda j: ["-cases", j["spec"], "-chord"], rights=4)
    paired_windows.summaries(args.directory, args.study, schedule, check, REFS, QUALITY)
