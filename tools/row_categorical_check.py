"""Verify stored public decisions and QEMU figures without data downloads."""
from collections import Counter
import gzip
import json

from armprobe.report import require
import row_categorical as study
import row_categories as source
from row_frontier import read
from row_order import NAMES, output


def audit():
    plans = read(study.REPORT/"plans.csv")
    guest = read(study.REPORT/"qemu.csv", ("case", "method", "phase"))
    panels = read(study.REPORT/"panels.csv")
    with gzip.open(study.REPORT/"orders.jsonl.gz", "rt") as f:
        orders = list(map(json.loads, f))
    require(len(plans) == len(orders) == 24 and plans.keys() == panels.keys()
            and len(guest) == 384, "unexpected public count")
    output(study.REPORT/"comparison.csv", study.compare(list(plans.values()), guest.values()), True)
    cases, proofs = set(), Counter()
    for rec in orders:
        name = rec["Name"]
        p, panel = plans[name,], panels[name,]
        m, k, z = (int(p[a]) for a in ("m", "k", "nnz"))
        key = (p["dataset"], p["layout"], m)
        require(key not in cases and p["inputs"] == rec["Inputs"] and p["case"] == panel["case"],
                name+": metadata")
        cases.add(key)
        other = plans[f"{key[0]}-{m}-sorted",]
        require(p["sorted_answer"] == other["answer"] and
                all(p[x] == other[x] for x in ("k", "nnz", "classes", "refs", "unique", "edges", "mutual")),
                name+": permutation")
        require(0 < int(p["mutual"]) <= int(p["edges"]) <= m*(m-1)//2
                and z == m*int(p["features"]) and 1 <= int(p["trees"]) <= 97,
                name+": graph or feature count")
        ratio = True
        for label, num, den in (("reads", 9, 8), ("loop", 9, 8), ("ref_B", 21, 20)):
            cost, low = int(p[label]), int(p["lb_"+label])
            require(0 < low <= cost and p[label+"_bound"] == f"{cost/low:.8f}", name+": ratio")
            ratio &= cost*den <= num*low
        require(ratio == bool(int(p["certified"])), name+": selection")
        for tag in ("guided", "random"):
            t, a, v = (int(p[tag+"_"+k]) for k in ("attempts", "accepted", "certified"))
            if p["priced"] == "unresolved":
                require(0 <= a <= t <= study.LIMIT and (v or t == study.LIMIT), name+": search stop")
            else:
                require(t == a == v == 0, name+": unexpected search")
        choice = p["priced"] if p["priced"] != "unresolved" else (
            "guided" if p["guided_certified"] == "1" else "tuned")
        require(choice == p["method"], name+": fallback")
        proofs[(p["plain"], p["priced"], p["method"])] += 1

        for method, schedule in zip(("natural", "tuned", "selected"), rec["Plans"], strict=True):
            s = schedule["Steps"]
            require(len(s) == m and s[0] >= 65536 and all(0 <= v < 131072 for v in s)
                    and sorted(v & 65535 for v in s) == list(range(m)), name+": schedule")
            r = guest[name, method, "restore"]
            require((schedule["Reads"], schedule["Starts"], schedule["Cost"]+72, schedule["Bytes"])
                    == tuple(int(r[j]) for j in ("reads", "starts", "insns", "ref_B")),
                    name+": measured schedule")
        selected = guest[name, "selected", "restore"]
        require(int(selected["insns"]) == int(p["loop"])+72 and
                all(selected[x] == p[x] for x in ("reads", "ref_B", "starts")), name+": frozen costs")
        shared = int(guest[name, "selected", "full"]["insns"])-int(selected["insns"])
        for key in NAMES:
            method = "selected" if key == "fixed" else key
            full = guest[name, method, "full"]
            for phase in (("full",) if key in NAMES[:2] else ("full", "restore")):
                r = guest[name, method, phase]
                require(r["dst_read_B"] == "0" and int(r["dst_write_B"]) == 16*m and
                        int(r["total_B"]) == int(r["bytes"])+int(r["work_B"]) and
                        all(r[x] == full[x] for x in ("suite", "reads", "starts", "ref_B", "total_B")),
                        name+": memory and output")
            if key in NAMES[5:]:
                require(int(full["insns"])-int(guest[name, method, "restore"]["insns"]) == shared,
                        name+": inconsistent setup")

        unit = 16*((m+31)//32)
        require(int(panel["m"]) == m and int(panel["k"]) == k
                and int(panel["slots"]) == int(panel["features"]) == int(p["features"])
                and int(panel["groups"]) >= int(panel["long_groups"])
                and int(panel["bytes"]) <= int(panel["long_bytes"]), name+": panel counts")
        for field, prefix, factor in (("bytes", "", 1), ("long_bytes", "long_", 1), ("byte_bytes", "", 2)):
            require(int(panel[field]) == 66*int(panel[prefix+"groups"])+factor*unit*int(panel[prefix+"slots"]),
                    name+": panel bytes")
    require(cases == {(ds.name, layout, m) for ds in source.DATA for layout in ("sorted", "shuffle")
                      for m in (128, 256, 512)}, "missing sample groups")
    print("categorical decisions", proofs)


if __name__ == "__main__":
    audit()
