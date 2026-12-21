"""Check the MNIST operation counts against USB payloads and paired trials."""
import argparse
from collections import defaultdict
import csv
from pathlib import Path
from statistics import median
import sys

from controls import at, control, records


def audit(root, prefix):
    def read(name):
        return records(root / f"{prefix}-{name}.csv")

    before, after = read("image-before"), read("image-after")
    a, x = control(before)
    b, y = control(after)
    if a != b:
        raise ValueError("control mismatch")
    print("reference " + " ".join(f"{name}={i:.3f}->{j:.3f} ({100*(j/i-1):+.4f}%)"
          for name, i, j in zip(("us", "cycles", "misses", "mhz"), x, y)), file=sys.stderr)
    counts = {(r["kind"], r["m"], r["k"], r["n"]): r for r in records(root/"image-work.csv")}
    staged, timed, retries, seen = 0, 0, 0, {}
    prev = at(before[-1])
    for name in ("mnist", "cross", "tiles", "tiles-cross", "digits", "offsets",
                 *(f"u8-{p}" for p in (1, 5, 15, 25, 40, 55, 75, 100))):
        log = (root / f"{prefix}-{name}.log").read_text()
        retries += log.count("retry after serial timeout")
        groups = defaultdict(lambda: defaultdict(dict))
        for r in read(name):
            if not prev < at(r) < at(after[0]):
                raise ValueError(f"{name}: time window")
            prev = at(r)
            key = r["kind"], r["m"], r["k"], r["n"]
            method = r["method"]
            rd = int(r["round"])
            if r["version"] != before[0]["version"] or float(r["max_error"]) != 0:
                raise ValueError(f"{name}: incorrect output or version")
            if rd == -1:
                staged += 1
            else:
                if ((r["midr"], r["cache_type"]) not in a[1] or int(r["overflow"]) != 0
                        or int(r["cycles"]) <= 0 or not 0 <= int(r["l1d_miss"]) <= int(r["l1d_access"])):
                    raise ValueError(f"{name}: invalid PMU")
                timed += 1
            meta = r["crc"], r["request_bytes"], r["left_bytes"]
            family = {"pair8-full": "pair8", "affine8": "affine8-slab",
                      "stripe": "packed"}.get(method, method)
            if seen.setdefault((*key, family), meta) != meta:
                raise ValueError(f"{name}: mismatched bytes for {family}")
            group = groups[key][rd]
            if method in group or int(r["order"]) != len(group):
                raise ValueError(f"{name}: reversed order or duplicate")
            group[method] = r
        if not groups:
            raise ValueError(f"{name}: no groups")
        for key, group in groups.items():
            if set(group) != set(range(-1, 6)):
                raise ValueError(f"{name}: missing rounds")
            for rd in range(6):
                if set(group[rd]) != set(group[-1]):
                    raise ValueError(f"{name}: missing methods")
                if rd%2 and list(group[rd]) != list(group[rd-1])[::-1]:
                    raise ValueError(f"{name}: order not reversed")
            if "pair8" not in group[-1] or key[0] not in ("mnist", "mnist-cross"):
                continue
            model = counts[key]
            pair = group[-1]["pair8"]
            if int(pair["request_bytes"])-24 != int(model["pair_bytes"]):
                raise ValueError(f"{name}: model size mismatch")
            if name.startswith("tiles") and "pair8-full" not in group[-1]:
                raise ValueError(f"{name}: missing full control")
            def values(method, metric):
                return [int(group[rd][method][metric])/int(group[rd][method]["reps"]) for rd in range(6)]
            def ratio(other, metric):
                if other not in group[-1]:
                    return ""
                return f"{median(x/y for x,y in zip(values(other,metric), values('pair8',metric))):.5f}"
            yield (name, *key, model["shared_stripes"], model["sparse_updates"],
                   model["pair_full_updates"], model["pair_updates"], model["pair_bytes"],
                   pair["crc"], f"{median(values('pair8','device_us')):.1f}",
                   ratio("packed", "device_us"), ratio("tile8", "device_us"),
                   ratio("pair8-full", "device_us"), ratio("pair8-full", "cycles"))
    print(f"verified_inputs={staged} measured={timed} retries={retries}", file=sys.stderr)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--root", type=Path, default=Path("results"))
    p.add_argument("--prefix", default="pi-v23")
    args = p.parse_args()
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(("case", "kind", "m", "k", "n", "shared_stripes", "sparse_updates",
                     "pair_full_updates", "pair_updates", "pair_bytes", "pair_crc", "pair_us",
                     "vs_packed", "vs_tile8", "vs_full", "vs_full_cycles"))
    writer.writerows(audit(args.root, args.prefix))
