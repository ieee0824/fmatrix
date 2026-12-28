"""Replay the R22 M2 archives without building or timing anything.

python3 -B tools/trit_review_23.py
Uses only lanes, tails, repeat and streaming. Extra contrasts are exploratory.
"""
from collections import Counter, defaultdict
from datetime import datetime
from itertools import product
from pathlib import Path
from statistics import median
import csv
import gzip
import math

ROOT = Path(__file__).resolve().parents[1] / "results/row-order/ternary"
FILES = {"lanes": (96, 3, 5, 2, 4), "tails": (300, 2, 4, 0, 0),
         "repeat": (66, 2, 4, 1, 3), "streaming": (12, 2, 4, 0, 0)}
CLOCKS = ("wall_ns", "thread_ns", "cpu_ns")
LABELS = ("faster", "slower", "held", "insufficient")


def load(folder, name):
    with (folder / (name + ".csv")).open() as f:
        return list(csv.DictReader(f))


def verify(row, **fields):
    for name, v in fields.items():
        if row[name] != str(v):
            raise ValueError((name, row[name], v, row))


def values(seq):
    return tuple(map(median, zip(*seq)))


def runs(folder, phase, series, count, repeats, fingerprints, payload):
    name = f"{phase}{series}.csv.gz"
    with gzip.open(folder / name, "rt") as f:
        archive = list(csv.DictReader(f))
    controls = sorted(int(r[x]) / int(r["probe_reps"])
                      for r in archive for x in ("pre_ns", "post_ns"))
    p20 = controls[len(controls)//5]
    flags = Counter()
    data = defaultdict(lambda: defaultdict(dict))
    last = None
    for r in archive:
        verify(r, phase=phase, series=series, seed=2026122807,
               per_rep=4 if phase == "mul" else 1)
        when = datetime.fromisoformat(r["start"].replace("Z", "+00:00"))
        assert last is None or last < when
        last = when
        m, k, n = shape = tuple(int(r[q]) for q in ("m", "k", "n"))
        case, method = r["case"], r["method"]
        assert case == f"{r['band']}-{m}x{k}x{n}"
        digest = bytes.fromhex(r["sha256"])
        assert len(digest) == 32 and fingerprints.setdefault(shape, digest) == digest
        left, work = int(r["left_B"]), int(r["work_B"])
        assert payload.setdefault((shape, method), (left, work)) == (left, work)
        if method == "auto":
            assert 0 < left <= m * ((k+3)//4)
        if method == "dense":
            assert left == 64*((m+7)//8)*((k+7)//8)
        times = tuple(int(r[key]) / (int(r["reps"])*int(r["per_rep"])) for key in CLOCKS)
        assert min(times) > 0
        checks = (not .95 <= times[1]/times[0] <= 1.05,
                  not .95 <= times[2]/times[0] <= 1.05,
                  max(int(r["pre_ns"]), int(r["post_ns"]))/int(r["probe_reps"]) > 1.1*p20)
        flags.update(dict(zip(("thread", "process", "probe"), checks)))
        flags["flagged"] += any(checks)
        g = data[case][int(r["pair"]), int(r["pass"])]
        assert method not in g and int(r["position"]) == len(g)
        g[method] = (any(checks), times)
    assert len(data) == count
    for orders in data.values():
        assert len(orders) == 2*repeats
        for j in range(repeats):
            assert list(orders[j, 0]) == list(reversed(orders[j, 1]))
            assert orders[j, 0].keys() == orders[0, 0].keys()
    audit = next(r for r in load(folder, "audit") if r["phase"] == phase and int(r["series"]) == series)
    verify(audit, intervals=len(archive), cases=count, probe_p20_ns=f"{p20:.4f}", **flags)
    return data, len(archive), flags


def medians(g, a, b):
    pairs, keep = [], []
    for j in range(len(g)//2):
        x, y, z, t = (g[j, i][method] for i in (0, 1) for method in (a, b))
        ratio = tuple(math.sqrt(y[1][h]/x[1][h]*(t[1][h]/z[1][h])) for h in range(3))
        pairs.append(ratio)
        if not (x[0] or y[0] or z[0] or t[0]):
            keep.append(ratio)
    return values(pairs), values(keep), len(keep)


def rate(groups, a, b):
    series = [medians(g, a, b) for g in groups]
    ok = min(r[2] for r in series) >= 2
    extrema = [v for raw, clean, _ in series for v in raw+clean]
    low, high = min(extrema), max(extrema)
    decision = ("insufficient" if not ok else "faster" if low > 1.05 else
                "slower" if high < 1/1.05 else "held")
    out = dict(raw="%.6f" % median(s[0][0] for s in series),
               clean="%.6f" % median(s[1][0] for s in series) if ok else "",
               min_ratio="%.6f" % low if ok else "", max_ratio="%.6f" % high if ok else "",
               result=decision, min_pairs=min(s[2] for s in series), series=len(groups))
    for i, ((raw, _, good), g) in enumerate(zip(series, groups), 1):
        out["wall%d" % i] = "%.6f" % raw[0]
        out["pairs%d" % i] = good
        for name, method in (("a", a), ("b", b)):
            out[name+"_ns%d" % i] = "%.4f" % median(x[method][1][0] for x in g.values())
    return out


def audit():
    fingerprints, payload, archive = {}, {}, {}
    totals = Counter()
    for suite, (count, mul, mp, pack, pp) in FILES.items():
        folder = ROOT/suite
        groups = defaultdict(list)
        for phase, series, repeats in (("mul", mul, mp), ("pack", pack, pp)):
            for i in range(1, series+1):
                run, size, flags = runs(folder, phase, i, count, repeats, fingerprints, payload)
                totals.update(flags)
                totals["intervals"] += size
                for case, g in run.items():
                    groups[phase, case].append(g)
        contrasts = defaultdict(list)
        for row in load(folder, "paired"):
            phase, case, a, b = (row[h] for h in ("phase", "case", "method", "reference"))
            m, k, n = map(int, (row["m"], row["k"], row["n"]))
            assert case.endswith(f"-{m}x{k}x{n}")
            verify(row, **rate(groups[phase, case], a, b))
            contrasts[phase, n, a, b].append(row)
            totals["decisions"] += 1
        summaries = load(folder, "summary")
        assert len(summaries) == len(contrasts)
        for row in summaries:
            rows = contrasts[row["phase"], int(row["n"]), row["method"], row["reference"]]
            counts = Counter(r["result"] for r in rows)
            eligible = [float(r["clean"]) for r in rows if r["clean"]]
            verify(row, cases=len(rows), all_wall="%.6f" % median(float(r["raw"]) for r in rows),
                   clean_wall="%.6f" % median(eligible) if eligible else "",
                   **{label: counts[label] for label in LABELS})
        totals["summaries"] += len(summaries)
        archive[suite] = {(phase, *map(int, case.split("-")[-1].split("x"))): g
                          for (phase, case), g in groups.items()}
    assert totals["intervals"] == 49700 and len(fingerprints) == 433
    assert totals["decisions"] == 2466 and totals["summaries"] == 147
    print("Verified", dict(totals), "distinct shapes", len(fingerprints))
    return archive


def signed(x):
    return (x + 2**31) % 2**32 - 2**31


def prefix_check():
    # Any Q_j-c_j Q_{j-1}=x_j fixes Q_3, hence the signed stored byte.
    # Quantization error maxima over the symmetric ternary cube must
    # be strictly below half a step (both signs of a tie cannot pass).
    possible = []
    tried = 0
    for a in range(3, 128):
        for b in range(3, 128//a+1):
            for c in range(3, 128//a//b+1):
                h = b*(a+1)+1
                if c*h+1 > 127:
                    continue
                tried += 1
                for e, f, g in product(range(1, 8), repeat=3):
                    i, j, k = 1 << e, 1 << f, 1 << g
                    if (2*(abs(a*b*c-i)+b*c+c+1) < i and
                        2*(abs(b*c-j)*(a+1)+c+1) < j and
                        2*(abs(c-k)*h+1) < k):
                        possible.append(((a,b,c), (e,f,g)))
    assert tried == 69
    assert possible == [((4,4,4),(6,4,2)), ((6,4,4),(7,4,2))]
    for (a,b,c), shifts in possible:
        for x in product(range(-1, 2), repeat=4):
            p = ((x[0]*a+x[1])*b+x[2])*c+x[3]
            y = [(p+(1 << (s-1))) >> s for s in shifts] + [p]
            for v in range(-128, 128):
                q = [z*v for z in y]
                for j, d in ((3,c),(2,b),(1,a)):
                    q[j] -= d*q[j-1]
                assert q == [z*v for z in x]
            for length in (262144, 2**24-1):
                q = [signed(z*(-128)*length) for z in y]
                for j, d in ((3,c),(2,b),(1,a)):
                    q[j] = signed(q[j]-d*q[j-1])
                assert q == [z*(-128)*length for z in x]
    assert signed(64*128*262144) >> 6 == -33554432
    print("Unbiased adjacent products", tried, possible)


def summary(rows):
    raw = median(float(t["raw"]) for t in rows)
    fixed = [t for t in rows if t["clean"]]
    keep = median(float(t["raw"]) for t in fixed) if fixed else None
    clean = median(float(t["clean"]) for t in fixed) if fixed else None
    outcomes = Counter(t["result"] for t in rows)
    return " ".join(f"{v:.6f}" if v is not None else "-" for v in (raw, keep, clean)) + \
        "  " + " ".join(str(outcomes[l]) for l in LABELS)


def diagnose(archive):
    # Only the saved methods and a small number of matched negative controls.
    def scores(g, a="auto", b="dense"):
        return rate(g, a, b)

    shared, controls = [], []
    for suite, suite_rows in archive.items():
        for key, group in suite_rows.items():
            phase, m, k, n = key
            if phase == "mul" and suite != "repeat" and key in archive["repeat"]:
                d = scores(group)
                e = scores(archive["repeat"][key])
                ratio = float(d["raw"])/float(e["raw"])
                shared.append((max(ratio, 1/ratio)-1, suite, key, d["result"], e["result"]))
            if phase == "pack":
                for name, ref in (("auto","four"), ("body","wide"), ("lane","dup"), ("dense","pinned")):
                    if {name, ref} <= group[0][0,0].keys():
                        x = scores(group, name, ref)
                        controls.append(x)
                        if x["result"] in LABELS[:2]:
                            print("Same packing", suite, key, name, ref, x["raw"], x["result"])
    assert len(shared) == 41 and len(controls) == 167
    print("Negative controls", len(controls), Counter(t["result"] for t in controls))
    print("Repeated", Counter(t[1] for t in shared),
          Counter(tuple(sorted(t[-2:])) for t in shared),
          "difference", median(t[0] for t in shared), "largest", max(shared))
    print("raw all | raw same shapes | clean | faster slower held insufficient")
    for suite, (name, ref), heights in (
            ("tails", ("auto","dense"), 1), ("tails", ("direct","auto"), 1),
            ("lanes", ("auto","dense"), 64), ("lanes", ("rows","pinned"), 1),
            ("lanes", ("rows","dense"), 1), ("lanes", ("rows","lane"), 16),
            ("lanes", ("wide","body"), 12), ("streaming", ("auto","dense"), 1),
            ("streaming", ("auto","vec8"), 1), ("streaming", ("auto","tile8"), 1),
            ("streaming", ("tile8","dense"), 1)):
        for cols in range(1, 5):
            data = [(m, scores(g, name, ref)) for (ph, m, _, n), g in archive[suite].items()
                    if ph == "mul" and n == cols and m >= heights and {name,ref} <= g[0][0,0].keys()]
            if data:
                rows = [x for m, x in data]
                print(suite, name+"/"+ref, f"m>={heights}", cols, summary(rows))
                if suite == "streaming":
                    print(" ", *(f"{m}={x['raw']}{x['result'][0]}" for m,x in sorted(data)))
    for (ph,m,k,n), g in sorted(archive["repeat"].items()):
        if ph == "mul" and n > 4:
            print("m,k,n", m,k,n, "auto/dense auto/tile8",
                  *(scores(g,"auto",ref)["raw"] for ref in ("dense","tile8")))


def pressure(m, k, n):
    """Count array bytes for aligned nonzero panels. Stacks and metadata omitted."""
    if m <= 0 or m % 16 or k <= 0 or k % 128 or n < 1:
        raise ValueError("requires m multiple of 16 and k multiple of 128")
    # Full four-column groups use 8-row vectors. Each 1..3-column
    # group reads B once per 4096-row panel. A is read once per group.
    sections = k//128
    full, rest = divmod(n, 4)
    out = 4*m*n
    a = m*k//4*(full+(rest > 0))
    b = k*(4*full*(m//8)+rest*((m+4095)//4096))
    staging = 0 if n <= 4 else 2*k*n
    c = out*(4*sections-3 if n <= 4 else 4*sections-1)
    # Alternative 16-row pass: gather each complete 4-column group
    # into 4*k Bytes once and emit all partial sums from registers.
    span = None if rest else a + 2*k*n + k*n*(m//16) + out
    return a, b, staging, c, a+b+staging+c, span


def layout_check():
    """Byte index and bit weight of an isolated +1, k=128."""
    def core(m, row, j):
        base = (row//16)*16
        h = min(16, (m-base)//8*8)
        r = row-base
        # Duo loops over depth and an octet index within a row block.
        idx = 32*base+(j//8)*(2*h)+8*(2*(r//8)+r%2)+j%8
        code = 1 << (6-2*((r%8)//2))
        return idx, code

    for m in (8, 16, 24, 32, 40):
        slots = set()
        for pos in range(m*32):
            base = pos//512*16
            d, u = divmod(pos%512, 2*min(16,m-base))
            lane, j = divmod(u, 8)
            for slot in range(4):
                row = base + 8*(lane//2)+lane%2+2*slot
                key = (row, 8*d+j)
                assert core(m, *key) == (pos, 1 << (6-2*slot))
                slots.add(key)
        assert len(slots) == 128*m
    # One unpaired tail row, coefficient at offset 8.
    def tail(j, spacing):
        block, local = divmod(j, 4*spacing)
        digit, off = divmod(local,spacing)
        return block*spacing+off, 1 << (6-2*digit)

    assert tail(8,16) == (8,64) and tail(8,8) == (0,16)
    assert tail(8,16) == tail(32,8)


def traffic_bound():
    # Every positive rectangular output tile with at most 64 entries.
    for scaled, expected, target in [(4, (16,4), 8), (1, (8,8), 4)]:
        sharp = []
        for h,w in product(range(1,65),repeat=2):
            if h*w > 64:
                continue
            diff = target*(h+scaled*w) - scaled*h*w
            assert diff >= 0
            if diff == 0:
                sharp.append((h,w))
        assert sharp == [expected]
    # 8x8 versus two 16x4 groups, both producing 8 outputs per row.
    m, k, n = 512, 128, 8
    eight = m*k//4 + k*n*(m//8) + 2*k*n + 4*m*n
    assert eight == 100352 and pressure(m,k,n)[-1] == 83968
    # The two 8-row passes of the int8 register loops, excluding their
    # own right packing and common setup. Only k multiples of 32.
    for k in range(32, 4097, 32):
        delta = 41+98*(k//32) - (112+88*(k//32))
        assert (delta < 0) == (k <= 224)
        pair = (40+94*(k//32)) - (112+88*(k//32))
        assert (pair < 0) == (k < 384) and (pair == 0) == (k == 384)


def examples():
    # These imports expose the researchers' static counters, not assembly/build tools.
    from trit_duo import price as duo
    from trit_lane import row_price
    from trit_span import price as span
    from trit_tail_three import price as three
    for m in range(16, 4097):
        loss = duo(m, 1, True)["total"] - row_price(m)["total"]
        assert (loss > 0) == (m%16 in (4,5,7,13))
        if loss > 0:
            assert loss == {4:2, 5:28, 7:8, 13:8}[m%16]
    for k in (32, 128, 224, 256, 384, 416, 1024):
        p = span(16,k)
        assert p["core"] == 41 + 98*(k//32)
        assert p["pair"] == 11 + k//2 + 40 + 94*(k//32)
        if k % 128 == 0:
            assert pressure(16,k,4)[-1] == p["transfers_B"]
    for m,k in ((17,3),(509,96),(509,127)):
        for direct in (False,True):
            p = three(m,k,4096,direct)
            print("Mul3", m, k, direct, p["mode"], p["total"], p["read"], p["write"])
    # The last value for n=8 is conditional on strided output support.
    for k,n in ((128,1),(128,4),(128,5),(128,8),(1024,1),(1024,4),(1024,8)):
        print(f"m=512 k={k} n={n}  A,B,stage,C,total,span", pressure(512,k,n))
    assert pressure(512,1024,4) == (131072,262144,0,237568,630784,278528)
    def delta(m):
        q,r = divmod(m,4)
        return 86+6+7*(q>0)+583*q+165*r - (870+8+132*m)
    assert [i for i in range(1,60) if delta(i)>0] == [54,55,57,58,59]
    print("A32 denseone minus all-partial-28", [(i,delta(i)) for i in range(53,58)])


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("This replay requires assertions. Run python3 -B without -O.")
    prefix_check()
    layout_check()
    traffic_bound()
    examples()
    diagnose(audit())
