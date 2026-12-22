"""Recompute scale-search comparisons and validate loss and shape metadata."""
import argparse
import csv
import math
from pathlib import Path
import re

from residual_report import audit, save
from single import collect, ratio_stats


def check(key, blocks):
    spec = re.fullmatch(r"([a-z0-9]+)-(\d+)x(\d+)-(\w+)", key[0])
    _, m, k, query = spec.groups()
    m, k = int(m), int(k)
    stripped = query.removeprefix("tree")
    width = k if query == "row" else int(stripped)
    budget = ((m+7)//8)*((k+width-1)//width)
    if "sweep" not in blocks[0, 0] or "chord" not in blocks[0, 0]:
        raise ValueError("incomplete comparison")
    for batch in blocks.values():
        for name, r in batch.items():
            if any(v != blocks[0, 0][name][f] for f,v in r.items()
                   if f in ("weights", "alloc_once", "segments", "relative_w",
                            "reconstructed_diff", "normalized_loss_diff", "max_abs")):
                raise ValueError("metadata changed")
            if int(r["weights"]) != m*k or int(r["input_bytes"]) != 4*m*k:
                raise ValueError("shape mismatch")
            if not ((m+7)//8 <= int(r["segments"]) <= budget):
                raise ValueError("storage mismatch")
            if not query.startswith("tree") and int(r["segments"]) != budget:
                raise ValueError("missing uniform interval")
            if int(r["alloc_once"]) < m*k or not 0 <= float(r["relative_w"]) <= 1.000000000001:
                raise ValueError("invalid loss or allocation")
            if not 0 <= int(r["reconstructed_diff"]) <= m*k:
                raise ValueError("reconstruction count")
            if (int(r["reconstructed_diff"]) == 0) != (float(r["max_abs"]) == 0):
                raise ValueError("reconstruction deviation")
            diff = abs(float(r["relative_w"])**2 - float(batch["sweep"]["relative_w"])**2)
            if not diff <= 1.001e-12 or not math.isclose(diff, float(r["normalized_loss_diff"]), abs_tol=1e-15):
                raise ValueError("inconsistent solver results")


def summarize(folder):
    with (folder/"raw.csv").open(newline="",encoding="utf8") as f:
        groups = collect(csv.DictReader(f))
    health, ratios = [], []
    for key, group in groups.items():
        check(key, group)
        health.append(audit("fit", key, group))
        comparisons = [("chord","sweep")]
        if "separate" in group[0, 0]:
            comparisons.extend([("chord","separate"),("separate","sweep")])
        for name, ref in comparisons:
            r = group[0, 0][name]
            z = ratio_stats(group, name, ref)
            ratios.append(dict(case=key[0], seed=key[1], order_seed=key[2], **z,
                               weights=r["weights"], segments=r["segments"], relative_w=r["relative_w"],
                               alloc_once=r["alloc_once"], base_alloc_once=group[0, 0][ref]["alloc_once"],
                               reconstructed_diff=r["reconstructed_diff"], normalized_loss_diff=r["normalized_loss_diff"]))
    save(folder/"audit.csv", health)
    save(folder/"paired.csv", ratios)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    summarize(ap.parse_args().directory)
