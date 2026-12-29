"""Certify scan addresses within full QEMU traces, then replay cache variants."""
from array import array
from types import SimpleNamespace

from armprobe.report import require
from row_compact import read
from row_order import output
import row_gap_cache as cache
import row_shade_arm as shade
from row_states_arm import trace_digest


METHODS = ("top2", "rank", "auto", "cycle", "raw2", "wide-dag")
PAIRS = ("top2/rank top2/auto rank/auto raw2/auto cycle/auto top2/raw2 top2/cycle"
         " top2/wide-dag auto/wide-dag rank/wide-dag").split()
WORK = 0x0e000000//32
LIMIT = 0x10000000//32


def run(args, *, suite=shade, experiment="shade", methods=METHODS, pairs=PAIRS, reference="wide-dag"):
    jobs = suite.jobs_for(SimpleNamespace(smoke=False, offline=True, saved=False, check=True))
    predicted = {(r["case"], r["method"]): r for r in read(suite.ROOT/"lines.csv")}
    path = suite.ROOT/"cache/verified.csv"
    actual = read(path) if args.offline else []

    def certificate(case, label, record, raw):
        if (case, label) not in predicted:
            return
        forecast = predicted[case, label]
        # The scan and the residual reader use an eight-byte LDRD
        # per term. No writes to the work area follow table creation.
        start = 1+max(i for i, x in enumerate(raw) if WORK+(1 << 31) <= x < LIMIT+(1 << 31))
        loads = array("I", (x-WORK for x in raw[start:] if WORK <= x < LIMIT))
        n = int(forecast["reads"])
        corrections = int(jobs[case][2][label]["positive"])
        require(len(loads) == n+corrections, f"{case} {label} work reads {len(loads)}, want {n}+{corrections}")
        require(record["dst_read_B"] == 16*corrections, "residual output reads")
        digest = trace_digest(loads[:n])
        require(digest == forecast["sha256"], f"{case} {label} scan address mismatch")
        actual.append(dict(case=case, method=label, lookups=n, corrections=corrections, sha256=digest))

    cache.run(args, experiment=experiment, suite=suite, inputs=jobs, methods=methods, pairs=pairs,
              on_trace=certificate)
    keys = [(c, name) for name in methods if name != reference for c in jobs]
    require([(x["case"], x["method"]) for x in actual] == keys, "certificate roster")
    for r, (case, label) in zip(actual, keys, strict=True):
        ref = predicted[case, label]
        require(str(r["lookups"]) == ref["reads"] and r["sha256"] == ref["sha256"]
                and int(r["corrections"]) == int(jobs[case][2][label]["positive"]), "certificate drift")
    output(path, actual, args.check)
    print(len(actual), "line sequences,", sum(int(r["lookups"]) for r in actual), "verified lookups")


if __name__ == "__main__":
    run(cache.options(__doc__))
