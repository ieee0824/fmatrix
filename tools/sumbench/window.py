"""Check matched controls and the prespecified independent reference windows."""
from collections import defaultdict
from . import report as pairs


def check(files, runs, phase, seeds, anchor):
    """Rebuild every 32-sample window, including the nonpassing ones."""
    windows = []
    validity = []
    for seed, path, data in zip(seeds, files, runs, strict=True):
        jobs = {}
        for key, methods in data.items():
            job = methods[anchor][0]["job"]
            pairs.require(job not in jobs, job)
            jobs[job] = key
            count = methods[anchor][0]["reps"]
            pairs.require(count == methods["duplicate"][0]["reps"], key)
        values = defaultdict(list)
        last = None
        for row in pairs.table(path):
            for col in ("series", "job", "n", "attempt", "index", "reps", "wall_ns"):
                row[col] = int(row[col])
            job, step, index = row["job"], row["attempt"], row["index"]
            tag = job, step, index
            pairs.require(last is None or last < tag, row)
            last = tag
            pairs.require((row["phase"], row["series"]) == (phase, seed) and
                          jobs[job] == (row["case"], row["n"]) and
                          0 <= step < 4 and 0 <= index < 32 and
                          min(row["reps"], row["wall_ns"]) > 0, row)
            values[job, step].append(row)
        ok = {}
        for job in sorted(jobs):
            case, n = jobs[job]
            for step in range(4):
                rows = values.pop((job, step), [])
                pairs.require(len(rows) == 32 and len({r["reps"] for r in rows}) == 1,
                              (phase, seed, job, step))
                reps = rows[0]["reps"]
                t = sorted(r["wall_ns"] for r in rows)
                passed = t[28] <= 1.10 * t[3]
                windows.append(dict(case=case, n=n, phase=phase, seed=seed, job=job, step=step,
                                    reps=reps, fourth_ns=t[3] / reps, twenty_ninth_ns=t[28] / reps,
                                    dispersion=t[28] / t[3], passed=int(passed)))
                if passed:
                    break
            ok[case, n] = passed
        pairs.require(not values, "extra attempts after passing")
        validity.append(ok)
    return windows, validity


def screen(rows, checks):
    """Preserve old decisions visibly, then apply the extra preregistered gate."""
    out = []
    for x in rows:
        r = dict(x)
        key = r["case"], int(r["n"])
        both = True
        for i, v in enumerate(checks, 1):
            r["window" + str(i)] = int(v[key])
            both &= v[key]
        if "result" in r:
            r["without_window"] = r["result"]
            if not both:
                r["result"] = "held"
        out.append(r)
    return out
