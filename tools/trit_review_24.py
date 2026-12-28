"""Independent integer identities and replay of the R23 M2 records.

Read only the three named archives. No build, timing or external data.
"""
from collections import Counter, defaultdict
from itertools import product
from statistics import median

from trit_review_23 import LABELS, ROOT, load, rate, runs, signed, summary, verify

SETS = {"duets": 44, "spans": 75, "edge3": 90}


def audit(suite):
    folder = ROOT / suite
    count = SETS[suite]
    hashes, payload, totals = {}, {}, Counter()
    groups = defaultdict(list)
    stamps = {(r["phase"], int(r["series"]), r["case"], r["method"]): r
              for r in load(folder, "times")}
    for phase, series, repeats in (("mul", 3, 8), ("pack", 0 if suite == "edge3" else 2, 6)):
        for i in range(1, series+1):
            run, size, flags = runs(folder, phase, i, count, repeats, hashes, payload)
            totals.update(flags)
            totals["intervals"] += size
            for case, g in run.items():
                shape = tuple(map(int, case.split("-")[-1].split("x")))
                groups[phase, *shape].append(g)
                for method in g[0, 0]:
                    row = stamps.pop((phase, i, case, method))
                    obs = [z[method] for z in g.values()]
                    left, work = payload[shape, method]
                    times = ["%.4f" % median(col) for col in zip(*(t for _, t in obs))]
                    verify(row, samples=len(obs), flags=sum(x for x, _ in obs),
                           left_B=left, work_B=work,
                           wall_ns=times[0], thread_ns=times[1], cpu_ns=times[2])
                    totals["times"] += 1
    assert not stamps and len(hashes) == count
    contrasts = defaultdict(list)
    for row in load(folder, "paired"):
        phase, a, b = (row[h] for h in ("phase", "method", "reference"))
        m, k, n = (int(row[h]) for h in ("m", "k", "n"))
        assert row["case"] == f"{suite}-{m}x{k}x{n}"
        verify(row, **rate(groups[phase, m, k, n], a, b))
        contrasts[phase, n, a, b].append(row)
        totals["decisions"] += 1
    for tab in ("summary", "matched"):
        seen = set()
        for row in load(folder, tab):
            key = row["phase"], int(row["n"]), row["method"], row["reference"]
            rows = contrasts[key]
            assert key not in seen and rows
            seen.add(key)
            counts = Counter(r["result"] for r in rows)
            keep = [r for r in rows if r["result"] != "insufficient"]
            def middle(src, field):
                return "%.6f" % median(float(r[field]) for r in src) if src else ""
            verify(row, cases=len(rows), all_wall=middle(rows, "raw"), clean_wall=middle(keep, "clean"),
                   **{label: counts[label] for label in LABELS})
            if tab == "matched":
                verify(row, matched_cases=len(keep), matched_wall=middle(keep, "raw"))
            totals[tab] += 1
        assert seen == set(contrasts)
    print(suite, dict(totals))
    return groups, payload, totals


def against_both(groups, a, refs):
    # Unregistered diagnostic. The faster control can change on every pass
    # and clock. Keep the pair only when all six observations are clean.
    mix = []
    for g in groups:
        h = {}
        for order, row in g.items():
            controls = [row[ref] for ref in refs]
            best = tuple(map(min, zip(*(t for _, t in controls))))
            h[order] = {a: row[a], "best": (any(b for b, _ in controls), best)}
        mix.append(h)
    return rate(mix, a, "best")


def outcomes(suite, groups, payload):
    print("raw, raw same shapes, clean, faster slower held insufficient")
    checks = {"duets": [(1, "balanced", ("pinned",)), (2, "balanced", ("dense", "tile8"))],
              "spans": [(4, a, ("dense", "tile8")) for a in ("span", "pair")],
              "edge3": [(3, a, ("dense",)) for a in ("direct", "auto")]}
    for n, a, refs in checks[suite]:
        data = {(m, k): g for (ph,m,k,c),g in groups.items() if ph == "mul" and c == n}
        winners, oracle, eligible = [], [], []
        for ref in refs:
            print(n, a, ref, summary([rate(g, a, ref) for g in data.values()]))
        for (m,k),g in sorted(data.items()):
            enough = payload[(m,k,n), a][0]*4 <= m*k
            separately = all(rate(g, a, ref)["result"] == "faster" for ref in refs)
            joint = against_both(g, a, refs)
            if enough:
                eligible.append(joint)
                if separately:
                    winners.append((m,k))
                if joint["result"] == "faster":
                    oracle.append((m,k))
        print("  quarter", len(eligible), "separate", winners, "simultaneous", oracle,
              "joint", summary(eligible))
    for (a,b) in {"duets":[("balanced","rows"), ("balanced","duo")],
                  "spans":[("pair","span"), ("span","auto")], "edge3":[("direct","four")]}[suite]:
        for n in range(1,5):
            selected = [(m,k,rate(g, a,b)) for (ph,m,k,c),g in groups.items()
                        if ph=="mul" and c==n and {a,b} <= g[0][0,0].keys()]
            if not selected:
                continue
            print(n, a, b, summary([v for _,_,v in selected]))
            if n == 1:
                print(" m>=1536", summary([v for m,_,v in selected if m >= 1536]))
            if (a,b) == ("pair","span"):
                print(" changed", summary([v for m,_,v in selected if m % 16 == 0]))
    return Counter(rate(g, "alias", "auto")["result"] for (ph,*_),g in groups.items() if ph == "mul")


def archives():
    total, controls = Counter(), Counter()
    for suite in SETS:
        groups, payload, stats = audit(suite)
        controls.update(outcomes(suite, groups, payload))
        total.update(stats)
    assert total["intervals"] == 78264 and total["decisions"] == 2948
    assert total["summary"] == total["matched"] == 70
    print("Archive total", dict(total), "alias/auto", dict(controls))

def s8(v):
    return (v + 128) % 256 - 128


def affine_bounds():
    # Deliberately do not prune partial support collisions. Coefficients
    # of prod(1 + z**v + z**(2*v)) sum to 243. At z=2 a repeated
    # exponent causes a carry and hence a strict popcount decrease.
    def search(v, lo, room, poly):
        left = 5 - len(v)
        if not left:
            if poly.bit_count() == 243:
                yield v
            return
        if left == 1:
            lo = max(lo, room - 6)
        for a in range(lo, (room-left*(left-1)//2)//left+1):
            yield from search(v+(a,), a+1, room-a, poly*(1 + (1<<a) + (1<<(2*a))))

    hist = Counter()
    multipliers = set()
    for v in search((), 1, 127, 1):
        assert sum(v) >= 121 and any(t & 1 for t in v)
        ms = [m for m in range(1, 128) if sum(abs(s8(x*m)) for x in v) <= 127]
        hist[len(ms)] += 1
        multipliers.update(ms)
    assert hist == {1:4, 2:12, 3:9} and multipliers == {1,3,9,57,85}
    print("Affine injection counts by multiplier classes", sorted(hist.items()))


def five(a):
    p = sum(x*w for x,w in zip(a, (1,3,9,27,87)))
    # Use -A so the final numerator for row 4 is a single MLA.
    u, b = s8(-3*p), s8(85*p)
    h = (p+u)//2
    j = (b+h)//2
    c = s8(85*j)
    k = (j+c)//2
    d = s8(k+3*u)
    return p,u,b,c,d


def restore5(v, wide):
    p,u,b,c,d = v
    h = (p+u)//2
    j = (b+h)//2
    k = (j+c)//2
    assert (2*h,2*j,2*k) == (p+u,b+h,j+c)
    terms = [(p,-b), (j,-c), (k-h,d), (d-k,u), (u,-p)]
    if wide:
        # X = K-H and X = D-K use SHSUB and ASR 7. No overflowing SUB.
        return tuple((x//2 >> 7) - ((z*(3<<23)) >> 31) for x,z in terms)
    return tuple(signed(x-3*z) >> 8 for x,z in terms)


BIAS = (-127,-126,-123,-114,-87,-6)


def restore6(v, wide):
    if not wide:
        return tuple(signed(y-3*x) >> 8 for x,y in zip(v,v[1:]))
    z = [x+c for x,c in zip(v,BIAS)]
    assert all(signed(x)==x for x in z)
    return tuple(((x*(-3<<23)) >> 31) + (y >> 8) for x,y in zip(z,z[1:]))


def identities():
    cube = list(product((-1,0,1), repeat=5))
    codes, history, different = {}, [], 0
    for a in cube:
        x = sum(w*t for w,t in zip((81,27,9,3,1),a))
        z = 127 - (256*(x+121)+6)//243
        assert z == -((x*256+121)//243) == (-4315*x+2048)//4096
        assert -127 <= z <= 127 and z not in codes
        codes[z] = a
        tq = (256*(x+121)+242)//243 - 128
        different += tq != -z
        assert restore6([s8(tq*3**j) for j in range(6)],False)==tuple(-t for t in a)
        corrected = 127 if tq == -128 else -tq
        assert restore6([s8(corrected*3**j) for j in range(6)], False)==a
        u = [s8(z*3**j) for j in range(6)]
        v = five(a)
        p,t,b,c,d = v
        h = (p+t)//2
        j = (b+h)//2
        k = (j+c)//2
        history.append((*v,h,j,k,d-k,k-h))
        for scale in (*range(-128,128),-128*65408,127*65408,-128*132096,127*132096,-128*132104,127*132104):
            expected = tuple(scale*x for x in a)
            for values, fn in ((u,restore6),(v,restore5)):
                acc = [scale*x for x in values]
                assert fn(acc, abs(scale)>128*65535) == expected
        # One accumulated vector cannot have 3*U in int32 at all legal lengths.
        if a == (-1,)*5:
            for values,fn in ((u,restore6),(v,restore5)):
                acc = [-128*65536*x for x in values]
                assert fn(acc, False) == (-2**23,)*5
                assert fn(acc, True) == (2**23,)*5
    assert different == 7
    assert [max(col) for col in zip(*history)] == [127,125,127,110,123,81,74,66,145,127]
    # A mixed sum verifies halving after an inner product (parity invariant).
    for fn, arr in ((restore5,list(map(five,cube))),
                    (restore6,[[s8(z*3**j) for j in range(6)] for z in codes])):
        weights = [s8(91*i) for i in range(243)]
        def mix(rows):
            return tuple(sum(x*w for x,w in zip(c,weights)) for c in zip(*rows))
        assert fn(mix(arr),False)==fn(mix(arr),True)==mix(cube)
    for c,e in zip(BIAS,BIAS[1:]):
        assert e-3*c == 255
        for u in range(256):
            assert ((-3*(u+c)) >> 8) + ((3*u+e) >> 8) == 0
    assert (2**31-1-127)//(127*128) == 132104
    # A positive-oriented alternative byte -128 cannot simply be negated.
    assert restore6([s8(-(-128)*3**j) for j in range(6)],False) == (1,)*5
    print("243 codes x 256 RHS, both orientations and long-inner boundary witnesses passed")


def guard():
    # Occupancy count is independent of signs. Each of the sixteen octets
    # contributes its popcount and number of occupied groups of 3, 3 and 2.
    for mask in range(256):
        x = sum((mask >> i & 1) << (8*i) for i in range(4))
        y = sum((mask >> (i+4) & 1) << (8*i) for i in range(4))
        assert (((x | y<<4)*0x01020408) >> 24 & 255) == mask
    for m in range(1,4097):
        stop = (156*m-2)//173 + 1
        assert 173*(stop-1) <= 156*m-2 < 173*stop
        # Earliest strict loss occurs with expensive rows and then zeros.
        for n in (stop-1,stop):
            assert (8+870+183*n+10*(m-n)>876+166*m) == (n==stop)
    assert 10+3*23 + 5*183 == 166*6-2
    assert 16*(10+3*30) + 62*183 == 166*78-2
    print("Sparse guard, m=4096 earliest strict stop",stop)


def models():
    from trit_carry_one import price as one
    from trit_carry_pack import price as pack
    from trit_carry_mm import price as mm
    from trit_duo import price as duo
    wins = []
    for m in range(1,4097):
        a, b = one(m), duo(m,1,True)
        if a["total"] < b["total"]:
            wins.append(m)
    assert wins == [10,11]
    for m,k in product((*range(1,42),509,4096), (128,256,1024,65408)):
        g,r = divmod(m,10)
        u,v = divmod(g,2)
        h = k//32
        left = m*k//4 - g*k//2
        if g:
            assert pack(10*g,k)["total"] == 23+g*(13+90*h)
        a = one(m,k)
        assert a["left"] == left and a["read"]+a["write"] == 4*m+16*r*(k//128-1)
        core = 15+(203*g if k==128 else (49+93*h)*u+(22+48*h)*v)
        assert a["core"]==(core if g else 0)
        for n in (2,4):
            item = mm(m,k,n)
            assert item["left_B"] == left and item["work_B"] == n*k*bool(g)
            assert item["core_right_B"] == n*k*(u+v)
            assert item["tail_dst_B"] == 4*n*r*(4*(k//128)-3)
            assert item["smmla"] == 6*g*(n//2)*(k//8)
            if n == 2:
                cost = 18+12*h+u*(44+93*h)+v*(21+48*h)
            else:
                cost = 13+16*h+2*bool(u)+u*(82+150*h)+v*(45+73*h)
            assert item["core_total"] == (cost if g else 0)
    print("Static checks, 128x1 wins against balanced", wins)
    for q in (1,2,3,4):
        regs = 5*q + q + 2 + 3
        saving = lambda k: (q-2)*(k//8)-4*q
        print("5 products", 2*q, "columns, 10 rows", regs, "SIMD regs, saving at K=128", saving(128))


if __name__ == "__main__":
    affine_bounds()
    identities()
    models()
    guard()
    archives()
