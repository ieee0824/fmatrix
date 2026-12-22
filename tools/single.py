"""Audit single-thread CSVs. Every forward/reverse pair is preserved."""
import argparse
import csv
import math
import sys
from collections import defaultdict
from statistics import median


def ns(sample):
    return int(sample["wall_ns"]) / int(sample["reps"])


def probes(sample):
    return [int(sample[key]) / int(sample["probe_reps"])
            for key in ("pre_ns", "post_ns")]


def flags(sample):
    pre, post = probes(sample)
    cpu = int(sample["cpu_ns"]) / int(sample["wall_ns"])
    return not 0.90 <= cpu <= 1.10, max(pre, post) > 1.10 * min(pre, post)


def collect(rows):
    groups = defaultdict(lambda: defaultdict(dict))
    for r in rows:
        if not all(int(r[k]) > 0 for k in ("pre_ns", "post_ns", "wall_ns",
                                           "reps", "probe_reps")):
            raise ValueError("invalid duration or repetition count")
        key = tuple(r.get(k, "") for k in ("case", "seed", "order_seed", "span", "radius"))
        key2 = int(r["pair"]), int(r["pass"])
        if r["method"] in groups[key][key2]:
            raise ValueError("duplicate observation")
        groups[key][key2][r["method"]] = r
    if not groups:
        raise ValueError("missing samples")
    for key, group in groups.items():
        pairs = len(group) // 2
        if set(group) != {(p, d) for p in range(pairs) for d in (0, 1)}:
            raise ValueError("missing pair or pass: " + str(key))
        first = group[0, 0]
        for pos, v in group.items():
            if set(v) != set(first):
                raise ValueError("different set of methods: " + str(pos))
            if sorted(int(r["position"]) for r in v.values()) != list(range(len(first))):
                raise ValueError("positions missing")
            for name, r in v.items():
                rev = group[pos[0], 1-pos[1]].get(name)
                if rev is None or int(r["position"]) + int(rev["position"]) != len(first)-1:
                    raise ValueError("timing order was not reversed")
                if r["reps"] != first[name]["reps"]:
                    raise ValueError("rep count changed")
                for k in ("input_bytes", "products", "max_abs", "max_scaled",
                          "stride_bytes", "offset_bytes", "macs", "route"):
                    if r.get(k) != first[name].get(k):
                        raise ValueError("method metadata changed: " + name)
    return groups


def pair_time(group, pair, name):
    return math.sqrt(ns(group[pair, 0][name]) * ns(group[pair, 1][name]))


def ratio_stats(group, name, ref):
    pairs = len(group) // 2
    if ref not in group[0, 0]:
        raise ValueError("missing reference " + ref)
    probes_all = [x for v in group.values() for r in v.values() for x in probes(r)]
    center = median(probes_all)
    ratios, times, base_times, clean, stable = [], [], [], [], []
    cpus, jumps, thread_flags = 0, 0, 0
    for i in range(pairs):
        t = pair_time(group, i, name)
        b = pair_time(group, i, ref)
        times.append(t)
        base_times.append(b)
        ratios.append(b/t)
        records = [group[i, d][k] for d in (0, 1) for k in {name, ref}]
        bad_cpu = any(flags(r)[0] for r in records)
        bad_jump = any(flags(r)[1] for r in records)
        bad_thread = any(int(r.get("thread_ns", 0)) > 0 and
                         not 0.90 <= int(r["thread_ns"])/int(r["wall_ns"]) <= 1.10
                         for r in records)
        thread_flags += int(bad_thread)
        cpus += int(bad_cpu)
        jumps += int(bad_jump)
        if not (bad_cpu or bad_jump):
            clean.append(b/t)
            if not bad_thread and all(center/1.10 <= v <= center*1.10 for r in records for v in probes(r)):
                stable.append(b/t)
    # The stricter check against the case-wide reference median is an
    # additional sensitivity analysis, beyond the pre/post criterion.
    verdict = "uncertain"
    if len(clean) >= max(4, (pairs+1)//2):
        if median(ratios) >= 1.05 and min(ratios) > 1 and median(clean) >= 1.05:
            verdict = "faster"
        elif median(ratios) <= 1/1.05 and max(ratios) < 1 and median(clean) <= 1/1.05:
            verdict = "slower"
        else:
            verdict = "mixed"
    if name == ref:
        verdict = "reference"
    setup = name in ("prepare", "search", "scan", "sort", "left-scan", "setup", "prepare-one", "prepare-state")
    if setup:
        verdict = "preparation"
    r = group[0, 0][name]
    return {
        "method": name, "reference": ref, "pairs": pairs,
        "time_ms": median(times)/1e6, "base_ms": median(base_times)/1e6,
        "speed": "" if setup else median(ratios),
        "min": "" if setup else min(ratios), "max": "" if setup else max(ratios),
        "cpu_flagged": cpus, "drift_flagged": jumps, "clean": len(clean),
        "speed_clean": median(clean) if clean and not setup else "",
        "stable": len(stable), "speed_stable": median(stable) if stable and not setup else "",
        "thread_flagged": thread_flags if "thread_ns" in group[0, 0][name] else "",
        "probe_us": center/1000, "verdict": verdict,
        "ns_per_mac": median(times)/int(r["macs"]) if "macs" in r else "",
        **{k: r.get(k, "") for k in ("input_bytes", "scratch_bytes", "products",
                                     "restore_adds", "max_abs", "max_scaled",
                                     "retained_bytes", "route", "fp_exact")},
    }


def summarize(groups, base):
    for key, group in groups.items():
        for name in sorted(group[0, 0]):
            ref = name.rsplit("-p", 1)[0]+"-p0" if base == "padding" else base
            result = ratio_stats(group, name, ref)
            yield {"case": key[0], "seed": key[1], "order_seed": key[2],
                   "span": key[3], "radius": key[4], **result}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("csvs", nargs="+")
    parser.add_argument("--base", default="blas",
                        help="reference method, or padding for matched zero padding")
    args = parser.parse_args()
    out = None
    for path in args.csvs:
        with open(path, newline="", encoding="utf8") as f:
            groups = collect(csv.DictReader(f))
        for row in summarize(groups, args.base):
            if out is None:
                out = csv.DictWriter(sys.stdout, list(row), lineterminator="\n")
                out.writeheader()
            out.writerow({k: format(v, ".9g") if isinstance(v, float) else v
                          for k, v in row.items()})


if __name__ == "__main__":
    main()
