"""Reproduce shuffled comparisons of short-column dots and 8x8 tiles."""
import argparse
from pathlib import Path
import random

from bit_report import check as check_bit
import paired_windows


METHODS = "prefix,bytes,scaled,tile,tilebytes,tilescaled,tile-fresh,tilebytes-fresh,tilescaled-fresh,blas"
REFS = {
    "tile": ("prefix", "scaled", "bytes", "tilescaled", "tilebytes", "blas"),
    "tile-fresh": ("tile", "tilescaled-fresh", "tilebytes-fresh", "blas", "prefix"),
    "tilescaled": ("scaled", "prefix", "tilebytes", "blas"),
    "tilebytes": ("bytes", "blas"),
    "tilebytes-fresh": ("tilebytes", "blas"),
    "tilescaled-fresh": ("tilescaled", "blas"),
    "prefix": ("bytes", "scaled", "blas"),
    "scaled": ("bytes", "blas"),
    "bytes": ("blas",),
    "fresh": ("tile-fresh", "prefix", "tile", "blas"),
}
FIELDS = ("rights", "left_width", "right_width", "dot_available", "i8mm_available")


def schedule(study):
    cases = [(384,1280,n) for n in (1,2,3,4,5,6,7,8,9,12,16,32,64)]
    cases += [(384,4096,n) for n in (1,2,4,8,16,32,64)]
    cases += [(n,n,n) for n in (32,128,256,512,768,1024)]
    cases += [(4096,4096,n) for n in (2,8,16,64)]
    cases += [(383,1279,7),(257,1025,9),(103,1899,31)]
    if study not in ("tiles","tiles-repeat"):
        raise ValueError("unknown study")
    seed = 20270112 if study == "tiles" else 20270113
    shuffle = 20275112 if study == "tiles" else 20276113
    for w in range(4):
        batch = list(cases)
        random.Random(shuffle+w).shuffle(batch)
        for pos, (m,k,n) in enumerate(batch):
            names = METHODS.split(",")
            if m%8:
                names.remove("scaled")
            if n == 1:
                names.append("fresh")
            spec = f"{m}x{k}x{n}"
            yield dict(window=w, position=pos, case=spec+"-w4a8@2",
                       spec=spec, seed=seed, order=shuffle+(w+1)*100+pos,
                       methods=",".join(names))


def check(key, group):
    first = group[0, 0]["tile"]
    check_bit(key, group, first["dot_available"])
    if any(r["i8mm_available"] != first["i8mm_available"] for batch in group.values()
           for r in batch.values()):
        raise ValueError("I8MM flag changed")
    return int(first["macs"])//int(key[0].split("x")[2].split("-")[0])


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="tiles")
    ap.add_argument("--run", type=Path)
    args = ap.parse_args()
    if args.run:
        paired_windows.run(args.directory, args.run, schedule(args.study),
                           lambda j: ["-cases", j["spec"]], rights=2)
    paired_windows.summaries(args.directory, args.study, schedule, check, REFS, FIELDS)
