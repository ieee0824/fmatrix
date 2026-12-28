"""Independent local checks and counterfactual scans for ribbon.

No timing or hardware access. The optional frame reader is from ribbon_oracle;
the prefix recurrence, variants and layouts below are separate.
"""
import argparse
import csv
from collections import Counter, defaultdict
from fractions import Fraction
from itertools import product
from pathlib import Path
from statistics import median


BASE = Path(__file__).resolve().parents[1] / "results/row-order/sprout"


def e(n):
    return 5*n - 3*(n//4)


P = tuple(13 + 5*t - t//4 for t in range(129))


def line(n, w, mode="cross"):
    if mode == "partial" or (mode != "local" and (n*w) % 4 == 0):
        return 8 + 6*n + e(n*w)
    return 8 + n*(6 + e(w))


def mixed_shapes(sizes):
    return {ts for n in sizes for ts in product((1, 2, 3), repeat=n)
            if len(set(ts)) > 1}


FOUR = mixed_shapes([4])
TWO = mixed_shapes([2])
SHORT = mixed_shapes([2, 3])
ALL = SHORT | FOUR
TABLE = {(mode, n, w): line(n, w, mode) for mode in ("local", "cross", "partial")
         for n in range(1, 5) for w in range(1, 9)}


def predict(rows, upper=None, *, mode="cross", cap=255, max_t=8, mixed=(),
            extra=0, separate=False, exhaustive=False, check=False):
    """Return scan, number of bytes after the recipe and selected mixed packets.

    Direct plain/copy comparison is stable, then widths are tried in ascending
    order. The original regular/fixed-width packets win ties over new shapes.
    The exhaustive path also tries all feasible widths and all repetition counts.
    """
    lengths = tuple(map(len, rows))
    if 128 in lengths:
        return sum(P[t] for t in lengths), len(rows)+sum(lengths), Counter()
    if upper is None:
        upper = lengths
    k = max(map(len, mixed), default=1)
    mixed_cost = {ts: 8+6*len(ts)+(e(sum(ts[:2]))+e(sum(ts[2:])) if separate else e(sum(ts)))+extra
                  for ts in mixed}
    by_n = sorted(set(map(len, mixed)))
    m = len(rows)
    d, sizes, prev = [0]*(m+1), [0]*(m+1), [None]*(m+1)
    run = 0
    for j, t in enumerate(lengths, 1):
        best, size, back, chosen = d[j-1]+P[t], sizes[j-1]+t+1, j-1, ()
        if 1 <= t <= 8:
            a, b = t, 8
            for i in range(j-1, max(-1, j-5), -1):
                a, b = max(a, lengths[i]), min(b, upper[i])
                if a > b:
                    break
                n = j-i
                for w in range(a, b+1 if exhaustive else a+1):
                    fee = d[i]+TABLE[mode, n, w]
                    if fee < best:
                        best, size, back = fee, sizes[i]+n*w+1, i
        if 0 <= t <= 3:
            for n in by_n:
                if n <= j:
                    shape = lengths[j-n:j]
                    if shape in mixed_cost and d[j-n]+mixed_cost[shape] < best:
                        best = d[j-n]+mixed_cost[shape]
                        size, back, chosen = sizes[j-n]+1+sum(shape), j-n, shape
        run = run+1 if j > 1 and rows[j-1] == rows[j-2] else 1
        if t <= max_t and run > 1:
            lo = max(j-run, j-cap)
            hi = j-1 if exhaustive else min(j-1, lo+k)
            for i in range(lo, hi):
                fee = d[i]+14+e(t)+3*(j-i)
                if fee < best:
                    best, size, back, chosen = fee, sizes[i]+t+2, i, ()
        if check and run >= k:
            assert best >= d[j-1]+3, (j, t, best, d[j-1])
        d[j], sizes[j], prev[j] = best, size, (back, chosen)
    freq, j = Counter(), m
    while j:
        j, key = prev[j]
        if key:
            freq[key] += 1
    return d[-1], sizes[-1], freq


def layout(ts):
    """ID-read schedule of a mixed packet. Letters A..D select lanes, S a byte."""
    total = sum(ts)
    tape = "ABCD"*(total//4) + "S"*(total % 4)
    start, blocks = 0, []
    for width in ts:
        blocks.append(tape[start:start+width])
        start += width
    return tuple(blocks)


def words(blocks):
    # A includes a word load, S the shift of a byte. Charge FINISH+LOAD.
    return sum(4*len(row) + row.count("A") + row.count("S") + 6 for row in blocks)


def footprint(shapes, split, separate=False):
    """Additional A32 code in bytes. All 128 dispatch slots already exist.

    split=0 emits every handler independently. Otherwise MOV #i in its slot
    and an ADD PC,PC,i,LSL #shift after the left handler choose the right one.
    Align both PC+8 and all suffix entries on the same power of two.
    """
    schedules = {(layout(ts[:split])+layout(ts[split:]) if separate else layout(ts))
                 for ts in shapes}
    if split == 0:
        return 0, len(shapes), 0, 4*sum(words(s)+2 for s in schedules), 0
    pre = sorted({s[:split] for s in schedules})
    post = sorted({s[split:] for s in schedules})
    for step in (1, 2, 4, 8, 16, 32, 64):
        # Offsets in ARM instructions. Put the jump at -2 mod step.
        pc, target, cursor = {}, {}, 0
        for p in pre:
            pc[p] = (cursor+words(p)+2+step-1)//step*step
            cursor = pc[p]-1
        for s in post:
            target[s] = (cursor+step-1)//step*step
            cursor = target[s]+words(s)+2
        offsets = [target[s[split:]]-pc[s[:split]] for s in schedules]
        if min(offsets) >= 0 and max(offsets) <= 255*step:
            assert all(x % step == 0 for x in offsets)
            return len(pre), len(post), step*4, cursor*4, max(offsets)//step
    raise AssertionError("increase alignment for this layout")


def read_stream(ts):
    """Check exact word/byte consumption, including an output reset inside R4."""
    ids = bytes((254+19*j) % 255 for j in range(sum(ts)))
    stop = len(ids)//4*4
    buf = ids[:stop] + ids[stop:][::-1]
    lo, hi, reg, index = 0, len(buf), 0, 0
    for row in layout(ts):
        current = []
        for token in row:
            if token == "S":
                hi -= 1
                current.append(buf[hi])
            else:
                if token == "A":
                    assert lo % 4 == 0 and lo+4 <= hi
                    reg = int.from_bytes(buf[lo:lo+4], "little")
                    lo += 4
                current.append((reg >> (8*"ABCD".index(token))) & 255)
        assert bytes(current) == ids[index:index+len(row)]
        index += len(row)
    assert lo == hi and index == len(ids)


def check_small():
    assert len(FOUR) == 78 == 128-1-32-9-8
    for k in range(1, 5):
        assert min(line(k, w+1)-line(k, w) for w in range(1, 8)) == (2, 4, 6, 17)[k-1]
        if k > 1:
            assert min(line(k, w)-line(k-1, w) for w in range(1, 9)) == (11, 11, 8)[k-2]
    assert all(20+e(t)-P[t] >= 3 for t in range(12))
    for shape in sorted(ALL | {(w,)*n for n in range(1, 5) for w in range(1, 9)}):
        read_stream(shape)
    for s in FOUR:
        assert fallback(s) >= 0
    for n in range(1, 6):
        ts = (2, 3)*n
        assert pair_limits(ts) == [9*n, 9*n]
        assert predict([bytes(t) for t in ts], mixed=TWO)[0] == 42*n
    checked = 0
    for n in range(1, 6):
        for rows in product((b"", b"a", b"b", b"ab", b"abc", b"abcdefgh"), repeat=n):
            upper = [0 if not r else min(8, 2*len(r)) for r in rows]
            for kwargs in (dict(), dict(upper=upper), dict(mixed=FOUR)):
                exhaustive = predict(rows, exhaustive=True, check=True, **kwargs)
                assert exhaustive == predict(rows, **kwargs)
            checked += 1
    for n in (2, 3, 253, 254, 255, 256, 257, 510, 511, 512):
        for t in range(12):
            rows = [bytes(t)]*n
            for cap in (255, 256):
                fast = predict(rows, cap=cap, max_t=11, check=True)
                assert fast == predict(rows, cap=cap, max_t=11, exhaustive=True)
    rows = [bytes(12)]*256
    assert predict(rows, max_t=12)[0] == 900
    assert predict(rows, max_t=12, exhaustive=True)[0] == 898
    assert predict([b""]*256)[0] == 792 and predict([b""]*256, cap=256)[0] == 782
    assert predict([b"12345678"]+[b"abcdefgh"]*4)[0] == 108
    assert predict([bytes(128)]*10+[b""]*990)[0] == 10*P[128]+990*P[0]
    seq = [b"a", b"bc", b"d", b"e"]
    assert [predict(seq[:n], mixed=FOUR)[0] for n in (3, 4)] == [59, 54]
    print("checked", checked, "short inputs and repetition boundaries")
    for s in range(4):
        print("split", s, "prefix suffix stride_B code_B max_imm", *footprint(FOUR, s))

    print("split independently", *footprint(FOUR, 2, separate=True))


def csvrows(path):
    with path.open() as f:
        return list(csv.DictReader(f))


def band(name):
    return name if name in ("public", "columns") else "piece" if name.startswith("piece") else "other"



def host():
    """Cross-check the six old M2 runs. No access to a timer."""
    where = BASE/"host"
    audit = csvrows(where/"audit.csv")
    per_series, raw = [], defaultdict(list)
    for series in range(1, 7):
        records = csvrows(where/f"run{series}.csv")
        controls = sorted(int(r[f"control_{when}_ns"]) for r in records
                          for when in ("before", "after"))
        control = controls[(len(controls)-1)//5]
        clean, flagged = defaultdict(list), 0
        for r in records:
            w, c, reps = [int(r[col]) for col in ("wall_ns", "cpu_ns", "reps")]
            k = r["case"], r["method"]
            raw[k].append((Fraction(w, reps), Fraction(c, reps)))
            peak = max(int(r[f"control_{u}_ns"]) for u in ("before", "after"))
            if 19*w <= 20*c <= 21*w and 10*peak <= 11*control:
                clean[k].append((int(r["reverse"]), Fraction(w, reps)))
            else:
                flagged += 1
        kept = {}
        for k, values in clean.items():
            rev = sum(a for a, _ in values)
            if len(values) >= 6 and min(rev, len(values)-rev) >= 2:
                kept[k] = median(w for _, w in values)
        assert (len(records), control, flagged, len(kept)) == tuple(
            int(audit[series-1][f]) for f in ("samples", "control20_ns", "flagged", "eligible"))
        per_series.append(kept)
    samples = defaultdict(list)
    for first, second in zip(per_series[::2], per_series[1::2]):
        for k in first.keys() & second.keys():
            if 9*second[k] <= 10*first[k] <= 11*second[k]:
                samples[k].append((first[k]+second[k])/2)
    accepted = {k: median(values) for k, values in samples.items()
                if 10*max(values) <= 11*min(values)}
    for r in csvrows(where/"costs.csv"):
        k = r["case"], r["method"]
        assert len(samples[k]) == int(r["valid_pairs"])
        assert (k in accepted) == (r["status"] == "ok")
    assert len(raw) == 252 and all(len(vals) == 48 for vals in raw.values())
    print("host conditions, flagged intervals, valid, valid with one pair",
          len(raw), sum(int(r["flagged"]) for r in audit), len(accepted),
          sum(len(samples[k]) == 1 for k in accepted))
    ratios = defaultdict(list)
    for r in csvrows(where/"separation.csv"):
        case, new, old = r["case"], r["method"], r["reference"]
        ranges = []
        for j, clock in enumerate(("wall", "cpu")):
            lower = min(x[j] for x in raw[case, old])/max(x[j] for x in raw[case, new])
            upper = max(x[j] for x in raw[case, old])/min(x[j] for x in raw[case, new])
            assert lower == Fraction(r[clock+"_low"]) and upper == Fraction(r[clock+"_high"])
            ranges.append(lower)
        if (new, old) in (("quick", "sized"), ("joined", "combined")):
            for b in ("all", band(r["band"])):
                ratios[new, old, b, "range"].append(min(ranges))
                if (case, new) in accepted and (case, old) in accepted:
                    ratios[new, old, b, "paired"].append(accepted[case, old]/accepted[case, new])
    for k, vals in sorted(ratios.items()):
        if k[2] in ("public", "all"):
            print(*k, len(vals), sum(20*v > 21 for v in vals), round(float(median(vals)), 4))



def pair_limits(ts):
    """Bounds for adding only (2,3) and (3,2) to the regular cross mode."""
    matches = []
    for protect in (True, False):
        used = count = 0
        for i in range(len(ts)-1):
            if i < used or ts[i:i+2] not in ((2, 3), (3, 2)):
                continue
            if protect and ((i and ts[i-1] == ts[i]) or
                            (i+2 < len(ts) and ts[i+2] == ts[i+1])):
                continue
            used, count = i+2, count+1
        matches.append(count*9)
    return matches


def fallback(shape):
    """Savings bound for one mixed 4-row packet, using ordinary equal widths."""
    dp = [0]
    for j, w in enumerate(shape, 1):
        d = dp[-1] + P[w]
        for i in range(j-1, -1, -1):
            if shape[i] != w:
                break
            d = min(d, dp[i]+line(j-i, w))
        dp.append(d)
    return dp[-1] - (8+6*len(shape)+e(sum(shape)))


def budgeted(freq, budget=1200):
    """Maximize the certificate for retained shapes at a fixed byte budget."""
    candidates = {0: (0, ())}
    for s, count in sorted(freq.items()):
        cost = footprint([s], 0)[3]
        for used, (amount, keep) in tuple(candidates.items()):
            if used+cost <= budget:
                nxt = amount+count*fallback(s), keep+(s,)
                if nxt > candidates.get(used+cost, (-1, ())):
                    candidates[used+cost] = nxt
    return set(max(candidates.values())[1])


def measured():
    """Reprice the stored forward QEMU counts with the same instruction unit."""
    phases = BASE.parent/"ribbon"
    plan = {(r["case"], r["method"]): int(r["scan"]) for r in csvrows(phases/"plans.csv")}
    data = {(r["case"], r["method"], r["phase"]): int(r["insns"])
            for r in csvrows(phases/"arm/counts.csv")}
    cases = csvrows(phases/"cases.csv")
    assert len(cases) == 42 and len(plan) == 336 and len(data) == 1260
    for r in cases:
        key = r["case"]
        assert len({data[k, x, "full"]-scan for (k, x), scan in plan.items() if k == key}) == 1
    for scope in ("public", "all"):
        keep = [r["case"] for r in cases if scope=="all" or band(r["band"])==scope]

        def totals(method):
            return tuple(sum(data[k, method, phase] for k in keep) for phase in ("setup", "full"))

        b, p = totals("sized")
        for method in ("sized", "plain", "greedy", "cross", "expand"):
            a, q = totals(method)
            first = (a-b)//(p-q)+1 if p>q else None
            margin = (21*a-20*b)//(20*p-21*q)+1 if 20*p>21*q else None
            wins = sum(20*(data[k, "sized", "setup"]+128*data[k, "sized", "full"]) >
                       21*(data[k, method, "setup"]+128*data[k, method, "full"]) for k in keep)
            print(scope, method, a, q, "first", first, "5%", margin, "wins128", wins)


def fixtures():
    from ribbon_oracle import unpack_frame, FIXTURES, decide
    from row_header_rival import solve

    nz23 = {s for s in ALL if min(s) == 2}
    with_empty = {s for n in (2, 3) for s in product(range(4), repeat=n) if len(set(s)) > 1}
    variants = {
        "local": dict(mode="local"), "cross": {},
        "partial": dict(mode="partial"), "cap256": dict(cap=256),
        "upto11": dict(max_t=11), "expand": {}, "pairs": dict(mixed=TWO),
        "words": dict(mixed={s for s in SHORT if sum(s) == 4}),
        "short": dict(mixed=SHORT), "four": dict(mixed=FOUR),
        "four2": dict(mixed=FOUR, extra=2),
        "split": dict(mixed=FOUR, extra=2, separate=True),
        "eight": dict(mixed={s for s in FOUR if sum(s) == 8}),
        "all108": dict(mixed=ALL),
        "pair23": dict(mixed=nz23 & TWO), "short23": dict(mixed=nz23 & SHORT),
        "all23": dict(mixed=nz23), "empty_pair": dict(mixed={s for s in with_empty if len(s)==2}),
        "empty_short": dict(mixed=with_empty), "empty23": dict(mixed={s for s in with_empty if 1 not in s}),
        "plus23": dict(mixed=nz23 & SHORT, mode="partial"),
        "open23": dict(mixed=nz23 & SHORT),
    }
    print("standalone_shape_codes", [(name, len(o["mixed"]), footprint(o["mixed"], 0)[3])
          for name, o in variants.items() if "mixed" in o])
    measured()
    plans = {(r["case"], r["method"]): r for r in csvrows(BASE.parent/"ribbon/plans.csv")}
    bands = defaultdict(Counter)
    selected, per_band = Counter(), defaultdict(Counter)
    validation = []
    for row in csvrows(BASE/"cases.csv"):
        tag = band(row["band"])
        p = unpack_frame((FIXTURES/(row["case"]+".pmm1")).read_bytes(), row)
        plen = list(map(len, p.rows))
        q = sum(P[t] for t in plen)
        old = solve(p.rows, plen, p.weights)
        oldk = 1607+14*len(p.pairs) if p.pairs else 1586
        results = dict(m=len(p.rows), old=old["scan"], k=oldk, plain=q)
        for name, opts in variants.items():
            upper = p.weights if name in ("expand", "open23") else None
            total, size, freq = predict(p.rows, upper, check=True, **opts)
            results[name] = total
            results[name+"_B"] = size
            if name == "four":
                selected.update(freq)
                per_band[tag].update(freq)
            if name in ("cross", "expand"):
                assert total == sum(t.scan for t in decide(p.rows, p.weights, name))
                ref = plans[p.case, name]
                assert total == int(ref["scan"]) and size+len(p.prefix) == int(ref["left_B"])
        results["greedy"] = sum(t.scan for t in decide(p.rows, p.weights, "greedy"))
        low, high = pair_limits(tuple(plen))
        assert low <= results["cross"]-results["pair23"] <= high
        results.update(pair_low=low, pair_high=high)
        results["local_open"] = predict(p.rows, upper=p.weights, mode="local")[0]
        for key in ("cross", "expand", "partial", "cap256", "four", "four2", "split", "short"):
            results[key+"_win"] = int(20*results["cross"] > 21*results[key])
        assert results["cross"] <= results["greedy"] <= results["plain"]
        for key in ("all", tag):
            bands[key].update(results)
        validation.append((p.rows, tag, results["cross"]))
    assert bands["all"]["m"] == 289924
    assert bands["all"]["old"]+bands["all"]["k"] == 13977762
    assert bands["all"]["cross"] == 13924154
    for key in ("m", "old", "k", "plain", "greedy", *variants,
                "pair_low", "pair_high", "local_open", "four_B", "cross_B", "four_win", "four2_win", "split_win", "short_win"):
        print(key, *(bands[t][key] for t in ("all", "public", "columns", "piece", "other")))
    print("selections", sum(selected.values()), len(selected), selected.most_common(15))
    print("distribution", [(k, sum(v.values()), v.most_common(5)) for k, v in per_band.items()])
    print("leave out one band, cap 1200 bytes")
    for tag in ("public", "columns", "piece", "other"):
        keep = budgeted(selected-per_band[tag])
        result = sum(baseline-predict(rows, mixed=keep)[0]
                     for rows, key, baseline in validation if key==tag)
        print(tag, sorted(keep), "code", footprint(keep, 0)[3], "gain", result)
    print("absolute scores for successively larger post hoc tables")
    for n in (4, 8, 16):
        shapes = {s for s, c in selected.most_common(n)}
        gains = Counter()
        for rows, key, baseline in validation:
            delta = baseline-predict(rows, mixed=shapes)[0]
            gains.update({"all": delta, key: delta})
        missed = sum(fallback(s)*cnt for s, cnt in selected.items() if s not in shapes)
        assert bands["all"]["cross"]-bands["all"]["four"]-gains["all"] <= missed
        print(n, "static", footprint(shapes, 0)[3], "gains", gains, "missed cap", missed)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--host", action="store_true")
    args = parser.parse_args()
    if args.host:
        host()
    if args.check or not (args.fixtures or args.host):
        check_small()
    if args.fixtures:
        fixtures()
