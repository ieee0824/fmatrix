"""Column-wise SGEMV and pre-transposed SGEMM controls for thin products."""
import argparse
from pathlib import Path
import random

import paired_windows
from tile_windows import FIELDS, check


DENSE = ("blas", "gemm-at", "gemm-bt", "gemm-tt",
         "gemv-cols", "gemv-bt", "gemv-pack", "gemv-tpack",
         "gemm-64", "gemm-256", "gemm-512")
TEST = ("prefix", "bytes", "tile", "tilebytes", "tilescaled")
REFS = {name: DENSE for name in TEST}
REFS.update({name: ("blas",) for name in DENSE[1:]})
REFS["tile"] += ("tilescaled", "tilebytes", "prefix")
REFS["prefix"] += ("bytes",)


def schedule(study):
    if study not in ("layout", "layout-repeat"):
        raise ValueError("unknown study")
    cases = [(384,1280,n) for n in (1,2,3,4,8,16,32)]
    cases += [(384,4096,n) for n in (2,4,8,16,32)]
    cases += [(4096,4096,n) for n in (1,2,4,8,16,32,64)]
    cases.append((1024,1024,1024))
    seed = 20270120 if study == "layout" else 20270121
    shuffle = 20281120 if study == "layout" else 20282121
    for w in range(4):
        batch = list(cases)
        random.Random(shuffle+w).shuffle(batch)
        for pos, (m,k,n) in enumerate(batch):
            spec = f"{m}x{k}x{n}"
            yield dict(window=w, position=pos, case=spec+"-w4a8@2",
                       spec=spec, seed=seed, order=shuffle+(w+1)*100+pos,
                       methods=",".join(TEST+DENSE))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="layout")
    ap.add_argument("--run", type=Path)
    args = ap.parse_args()
    if args.run:
        paired_windows.run(args.directory, args.run, schedule(args.study),
                           lambda j: ["-cases", j["spec"]], rights=2)
    paired_windows.summaries(args.directory, args.study, schedule, check, REFS, FIELDS)
