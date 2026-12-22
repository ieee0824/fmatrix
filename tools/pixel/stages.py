"""Per-token W2 stage medians, and optional paired timer perturbation."""
import argparse
import contextlib
import csv
import io
import sys
from statistics import median

from wm_trial import EXPERIMENTS, PHASE_FIELDS, need


def timed(trial):
    with contextlib.redirect_stdout(io.StringIO()):
        trial.audit()
    return [r for r in trial.records("samples") if int(r["round"]) >= 0]


def report(trial, control, out):
    need(trial.phases, "profiled run required")
    rows = timed(trial)
    refs = None
    if control:
        need(not control.phases and all(getattr(control, k) == getattr(trial, k)
             for k in ("split", "start", "docs", "steps", "rounds", "seed",
                       "version", "methods", "status")), "different experiments")
        refs = timed(control)
        need(len(rows) == len(refs), "different trial counts")
        for r, c in zip(rows, refs):
            need(all(r[k] == c[k] for k in ("doc", "steps", "profile", "round",
                     "order", "weight_bytes", "logits_sha256")), "unpaired samples")
    w = csv.writer(out, lineterminator="\n")
    w.writerow(["doc", "steps", "profile", "measured_ms", "ordinary_ms",
                "delta_pct"] + [k + "_ms" for k in PHASE_FIELDS])
    for d in range(trial.start, trial.start + trial.docs):
        for name in trial.methods:
            idx = [i for i, r in enumerate(rows)
                   if int(r["doc"]) == d and r["profile"] == name]
            need(len(idx) == trial.rounds, "incomplete group")
            def ms(records, key="device_us"):
                v = median(int(records[i][key]) for i in idx) / (1000 * trial.steps)
                return f"{v:.6f}"
            delta = ordinary = ""
            if refs:
                ordinary = ms(refs)
                ratio = median(int(rows[i]["device_us"]) / int(refs[i]["device_us"]) for i in idx)
                delta = f"{100*(ratio-1):.6f}"
            w.writerow([d, trial.steps, name, ms(rows), ordinary, delta] +
                       [ms(rows, k) for k in PHASE_FIELDS])


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("trial", choices=EXPERIMENTS)
    p.add_argument("--control", choices=EXPERIMENTS)
    args = p.parse_args()
    report(EXPERIMENTS[args.trial], EXPERIMENTS.get(args.control), sys.stdout)
