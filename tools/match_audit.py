"""Compare the new layout to the original at identical dimensions and CPU.

The Python reference, Go wire images, and physical device measurements are
independent. The model and wire checks can be replayed without a board.
"""
import argparse
import csv
from pathlib import Path
from statistics import median
import sys
from controls import records


def key(row):
    return tuple(row[x] for x in ("kind", "m", "k", "n"))


def forecasts(folder):
    model = {key(r): r for r in records(folder / "image-work.csv")}
    planned = records(folder / "pair-plan.csv")
    if len(planned) != 9 or len(set(map(key, planned))) != 9:
        raise ValueError("missing or duplicate layouts")
    for r in planned:
        if (int(r["wire_k"]) < 1 or int(r["wire_k"]) > int(r["k"])
                or int(r["order_bytes"]) not in (0, 2*int(r["wire_k"]))
                or int(r["match_updates"]) > int(r["pair_updates"])
                or int(r["match_bytes"]) > int(r["pair_bytes"])):
            raise ValueError("unexpected cost or depth")
        if r["kind"] == "mnist-tail":
            if (r["m"],r["k"],r["n"],r["shared_stripes"]) != ("512","784","512","0"):
                raise ValueError("wrong holdout")
        elif any(r[x] != model[key(r)][x] for x in
                 ("dense_terms", "sparse_updates", "pair_full_updates", "pair_updates",
                  "shared_stripes", "pair_bytes")):
            raise ValueError(f"model disagreement for {key(r)}")
    return {key(r): r for r in planned}


def compare(plan, data):
    if {key(r) for r in data} != {key(plan)}:
        raise ValueError("unexpected shape")
    pairs = {}
    for r in data:
        if (float(r["max_error"]) != 0 or int(r["version"]) < 23
                or int(r["round"]) >= 0 and int(r["overflow"]) != 0):
            raise ValueError("bad result or counters")
        if r["method"] not in ("pair8", "pair8-match"):
            continue
        group = "pair" if r["method"] == "pair8" else "match"
        if r["crc"] != plan[group+"_crc"] or int(r["request_bytes"])-24 != int(plan[group+"_bytes"]):
            raise ValueError("firmware payload differs from plan")
        j = int(r["round"])
        if (j,group) in pairs:
            raise ValueError("repeated trial")
        pairs[j,group] = r
    if set(pairs) != {(j,group) for j in range(-1,6) for group in ("pair","match")}:
        raise ValueError("missing trial")
    if len({r["version"] for r in data}) != 1 or len({(r["midr"], r["cache_type"])
          for r in data if int(r["round"]) >= 0}) != 1:
        raise ValueError("mixed versions or CPUs")

    def seq(group, name):
        return [int(pairs[i,group][name])/int(pairs[i,group]["reps"]) for i in range(6)]
    def ratios(name):
        return [x/y for x,y in zip(seq("pair",name),seq("match",name))]
    times = ratios("device_us")
    return (*key(plan), plan["pair_bytes"], plan["match_bytes"], plan["order_bytes"],
            plan["pair_updates"], plan["match_updates"], plan["wire_k"],
            *(f'{median(seq(g,"device_us")):.1f}' for g in ("pair","match")),
            *(f'{v:.5f}' for v in (median(times),min(times),max(times),
                                   median(ratios("cycles")),median(ratios("l1d_miss")))))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--root", type=Path, default=Path("results"))
    p.add_argument("--prefix", default="pi-v24")
    p.add_argument("--plans-only", action="store_true")
    args = p.parse_args()
    table = forecasts(args.root)
    if not args.plans_only:
        writer = csv.writer(sys.stdout, lineterminator="\n")
        writer.writerow(("kind","m","k","n","pair_bytes","match_bytes","order_bytes",
                         "pair_updates","match_updates","wire_k","pair_us","match_us",
                         "time_ratio","min_ratio","max_ratio","cycle_ratio","miss_ratio"))
        for name, kind, n in (("mnist", "mnist", "1024"), ("cross", "mnist-cross", "1024"),
                              ("tail","mnist-tail","512")):
            rows = records(args.root / f"{args.prefix}-quad-{name}.csv")
            writer.writerow(compare(table[(kind,n,"784",n)],rows))
