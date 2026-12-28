"""Audit the A-only estimator against complete development streams and products."""
from collections import Counter
from hashlib import sha256
from itertools import product
from struct import pack

from armprobe.report import require
from trit_bytebook import catalog, list_cost, panel_prices


ORDER = ("byte2", "byte4", "bytedual2", "bytedual4")
EXPECTED = "b54d36752785cd9db2818a3a9f73ecfea4f6f6679c7d943093bb42ed2282233d"
PAIR = ("book-corpus-uci-connect", "book-middle-509")


def joint_budget(records):
    """Compare the eight pair layouts only, with 4 KiB of reusable workspace."""
    def options(name, prune):
        m, choices = records[name]
        for key, v in choices.items():
            yield v["old_total"], v["old_left"], "half_"+key
            if not prune or v["old_left"] > 32*m:
                yield v["total"], v["left"], key

    limit = sum(32*records[name][0] for name in PAIR)
    for prune, expected in ((False, (82481, 32509)), (True, (102488, 20296))):
        joint = product(*(options(name, prune) for name in PAIR))
        best = min((s+t, a+b, u, v) for (s, a, u), (t, b, v) in joint if a+b <= limit)
        require(best[:2] == expected, "global budget counterexample")
        print("joint budget", limit, "local prune", prune, best)


def audit():
    for t in range(129):
        require(list_cost(t) == 5+5*t-3*max(t//4-2, 0), "list charge")
    panels, _ = catalog()
    digest = sha256()
    sums = {key: Counter() for key in ORDER}
    coverage = Counter()
    records = {}
    for name, row in panels.items():
        m = int(row["m"])
        # This encoder replays a stored program for all rows, produces the
        # byte stream, and checks the decoded product against the raw oracle.
        choices = panel_prices(name, verify=True)
        if name in PAIR:
            records[name] = m, choices
        for key in ORDER:
            v = choices[key]
            left, peak, total = v["left"], v["peak"], v["total"]
            digest.update(pack("<III", left, peak, total))
            dual, wide = int("dual" in key), int(v["table"] > 2048)
            terms = v["terms"]
            headers = (1+wide)*(2-dual)
            require(left == v["old_left"]-terms+wide*(2-dual)*m, "left bytes")
            require(peak >= headers+(terms+m-1)//m, "maximum row")
            lower = 8+(4+7*wide if dual else 8+12*wide)*m+(19*terms+63)//64
            require(total-v["old_total"] >= lower, "instruction dominance")
            sums[key].update(left=left, total=total,
                             old_left=v["old_left"], old_total=v["old_total"],
                             total_fit=int(left <= 32*m), row_fit=int(peak <= 32),
                             both=int(left <= 32*m and peak <= 32),
                             rescued=int(left <= 32*m < v["old_left"]))
        # Filter only by left size. This does not compare unrelated methods or
        # claim that every additional feasible option is an instruction winner.
        for cap in (2048, 4096):
            choices_at_cap = [v for v in choices.values() if v["table"] <= cap]
            half = [v["old_total"] for v in choices_at_cap if v["old_left"] <= 32*m]
            byte = [v["total"] for v in choices_at_cap if v["left"] <= 32*m]
            if half:
                coverage[cap, "half"] += 1
            if byte and not half:
                coverage[cap, "new"] += 1
                for key, v in choices.items():
                    if v["table"] <= cap and v["left"] <= 32*m:
                        print("new", cap, name, key, "old", v["old_left"],
                              "new", v["left"], "limit", 32*m, "max", v["peak"],
                              "oversize rows", m-v["row_fit"])
            if byte and half and min(byte) < min(half):
                coverage[cap, "fewer"] += 1
    require(digest.hexdigest() == EXPECTED, "Go/Python price records")
    print("104 prices", digest.hexdigest())
    for key, values in sums.items():
        print(key, dict(values))
    print("cumulative candidate bytes", sum(v["left"] for v in sums.values()))
    for cap in (2048, 4096):
        print("right", cap, "half feasible", coverage[cap, "half"],
              "newly feasible", coverage[cap, "new"],
              "fewer than feasible half", coverage[cap, "fewer"])
    joint_budget(records)


if __name__ == "__main__":
    audit()
