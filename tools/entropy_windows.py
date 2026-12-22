"""Split each problem across four shuffled passes, retaining every raw batch."""
import argparse
from pathlib import Path
import random

from entropy_report import check, REFS, FIELDS, INDEX_FIELDS
import paired_windows


def experiment(study):
    if study in ("rank", "rank-repeat"):
        seed = 20270118 if study == "rank" else 20270119
        _, cases, _ = experiment("index")
        return seed, cases, "idx,idxearly,idxword,idxshared,idxlocal,idxlocal5,idxlocal6,idxlocal7,ans4sixteen,prefix,bytes"
    if study in ("lanes", "index", "index-check"):
        cases = [(d, s) for d in ("uniform", "bell", "narrow", "coupled", "adjacent")
                 for s in ("384x1280x1", "384x4096x1")]
        cases += [("bell", s) for s in ("64x256x1", "1024x1024x3",
                                        "1024x1024x16", "4096x4096x1")]
        if study in ("index", "index-check"):
            methods = "idx,idxrows,idx3,idx4,idx5,idx6,idx7,idxgo,ans4sixteen,ans8sixteen,prefix,bytes"
            if study == "index-check":
                cases = [("uniform", "384x1280x1"), ("bell", "384x1280x1"),
                         ("narrow", "384x4096x1"), ("bell", "4096x4096x1"),
                         ("bell", "64x256x1"), ("adjacent", "384x4096x1"),
                         ("bell", "384x4096x1"), ("bell", "1024x1024x16")]
                return 20270107, cases, methods
            return 20270106, cases, methods
        methods = "ans4,ans8,ans4wide,ans8wide,ans4sixteen,ans8sixteen,prefix,bytes"
        return 20270105, cases, methods
    raise ValueError("unknown study")


def name(dist, shape):
    return shape+"-w4a8@2"+("-"+dist if dist != "uniform" else "")


def schedule(study):
    seed, cases, methods = experiment(study)
    for window in range(4):
        order = list(cases)
        random.Random(seed+window).shuffle(order)
        for pos, (dist, shape) in enumerate(order):
            yield dict(window=window, position=pos, case=name(dist, shape), dist=dist,
                       shape=shape, seed=seed, order=seed+100*(window+1)+pos, methods=methods)


def run(folder, program, study):
    paired_windows.run(folder, program, schedule(study),
                       lambda j: ["-dist", j["dist"], "-cases", j["shape"]])


def summaries(folder, study):
    paired_windows.summaries(folder, study, schedule, check, REFS, FIELDS+INDEX_FIELDS+("local_slots",))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="lanes")
    ap.add_argument("--run", type=Path, help="bitbench executable (omit to audit existing files)")
    args = ap.parse_args()
    if args.run:
        run(args.directory, args.run, args.study)
    summaries(args.directory, args.study)
