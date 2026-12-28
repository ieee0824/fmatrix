"""Check R20 parent search against the 26 R16 book panels and small examples.

Only exact candidate counts and A32 estimates are reported. Bits are grouped
into support changes and opposite signs independently of the Go search.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from itertools import product
from struct import pack

from armprobe.report import require
from trit_block_sparse import BOOK, saved


def masks(row):
    p = sum(1 << j for j,x in enumerate(row) if x > 0)
    n = sum(1 << j for j,x in enumerate(row) if x < 0)
    return p, n, p|n, (p|n).bit_count()


def fold_counts(v, limit):
    """How many popcount64 operations does an exact cutoff need?"""
    if not v:
        return 0
    left, right = v >> 64, v & ((1 << 64)-1)
    lb = (left | right).bit_count()
    return 1 + int(lb < limit and bool(left & right))


def choices(rows, stats):
    """Track an unpruned oracle and both exact screens on the same pairs."""
    masks_by_row = [masks(r) for r in rows]
    stale = bytearray(len(rows))
    all_pairs = visits = loads = cnt_h = cnt_l = 0
    fold_h = fold_l = 0
    small_visits = small_loads = small_counts = 0
    for i, (p,n,s,w) in enumerate(masks_by_row):
        full_l, full_h = (w, 0), (w, 0)
        l, h, short = (w, 0), (w, 0), (w, 0)
        best_l = best_h = w-1
        best_s = min(31, w)
        for j in range(i-1, max(-1,i-257), -1):
            a,b,c,q = masks_by_row[j]
            # Exactly one contribution for a support change and one or
            # two for a sign flip. The two sets are disjoint.
            singles = (c ^ s).bit_count()
            opposite = (a & n) | (b & p)
            flips = opposite.bit_count()
            x, y = singles+2*flips, singles+flips
            all_pairs += 1
            d = i-j
            if x < full_l[0]:
                full_l = (x,d)
            if y < full_h[0]:
                full_h = (y,d)

            if w >= 2:
                visits += 1
                if not stale[j] and abs(w-q) < best_l:
                    loads += 1
                    if y == 0:
                        l = h = (0,d)
                    elif best_l > 1:
                        cnt_h += 2
                        fold_h += fold_counts((s^c)|opposite, best_l)
                        if y < best_l:
                            if y < best_h:
                                best_h, h = y, (y,d)
                            if max(w,q) < 128:
                                cnt_l += 2
                                fold_l += fold_counts(opposite, best_l-y)
                            else:
                                require(x == 2*y-abs(w-q), "support saturation")
                            if x < best_l:
                                best_l, l = x, (x,d)

            if w:
                small_visits += 1
                if not stale[j] and abs(w-q) < best_s:
                    small_loads += 1
                    if x == 0:
                        short = (0,d)
                    elif best_s > 1:
                        small_counts += fold_counts((s^c)|opposite, best_s)
                        if y < best_s:
                            small_counts += fold_counts(opposite,best_s-y)
                            if x < best_s:
                                best_s, short = x, (x,d)
            if x == 0:
                stale[j] = 1
                break
        want_s = full_l if full_l[0] < min(31,w) else (w,0)
        want_l = full_l if w-full_l[0] >= 2 else (w,0)
        want_h = full_h if w-full_h[0] >= 2 else (w,0)
        require((l,h,short) == (want_l,want_h,want_s), "screen changed a parent")
        yield w,l,h,short
    require(fold_h+fold_l <= cnt_h+cnt_l <= 4*all_pairs and small_counts <= 4*all_pairs,
            "count bound")
    stats.update(pairs=all_pairs, full=6*all_pairs, visits=visits, loads=loads,
                 h=cnt_h, l=cnt_l, counts=cnt_h+cnt_l, folded=fold_h+fold_l,
                 short_visits=small_visits,
                 short_loads=small_loads, short_counts=small_counts)


def price(rows, method):
    ref = method in ("ref2", "ref4")
    right = 1203 if method == "ref4" else 616
    scan = 4 if ref else 5
    hints = bytearray()
    sizes = []
    terms = refs = 0
    for n,l,h,short in rows:
        if method == "ref4":
            t,d = h
        elif method == "short":
            t,d = short
        elif method == "escape":
            t,d = n,0
        else:
            t,d = l
        if method != "escape":
            hints.extend(pack("<H",d))
        if ref:
            sizes.append(1+bool(d)+2*t)
            scan += 13+5*bool(d)+4*t
        else:
            if t > 30:
                t,d = n,0
            sizes.append(min(32,1+n,1+t+bool(d)))
            if d:
                scan += 19+5*t if t else 10
            elif t < 32:
                scan += 16+5*t
            else:
                scan += 54+7*t
        refs += bool(d)
        terms += t
    table = 4096 if method == "ref4" else 2048
    return (sum(sizes),table,max(sizes),right,scan,right+scan,terms,refs), bytes(hints)


def small():
    # All pairs with four live columns. Literal distances and tie thresholds
    # can be checked without integer masks or any stored input.
    stats = Counter()
    trits = [r+(0,)*124 for r in product((-1,0,1),repeat=4)]
    for a in trits:
        for b in trits:
            _, result = choices((a,b), stats)
            w,l,h,s = result
            x = sum(abs(v-u) for v,u in zip(a,b))
            y = sum(v != u for v,u in zip(a,b))
            require(l == ((x,1) if w-x >= 2 else (w,0)), "L1")
            require(h == ((y,1) if w-y >= 2 else (w,0)), "Hamming")
            require(s == ((x,1) if w-x >= 1 else (w,0)), "short")
    for d in (1,255,256,257):
        data = [(1,)*128]+[(0,)*128]*(d-1)+[(1,)*128]
        _,l,h,s = list(choices(data,stats))[-1]
        require(l == h == s == ((0,d) if d <= 256 else (128,0)), "distance")
    print("small: 6561 ordered pairs, distances 1/255/256/257")


def development(detail=False):
    with (BOOK/"plans.csv").open(newline="") as f:
        controls = {(p["case"],p["method"]):p for p in DictReader(f)
                    if p["method"] in ("ref2","ref4")}
    require(len(controls)==52, "development plans")
    digest = sha256()
    groups = defaultdict(Counter)
    prices = defaultdict(Counter)
    for c in saved():
        stats = Counter()
        results = list(choices(c.rows, stats))
        digest.update(c.name.encode()+b"\0")
        sizes = {}
        for name in ("ref2","ref4","escape","escaperef","short"):
            values,hints = price(results,name)
            left,table,peak,right,scan,total,terms,refs = values
            digest.update(pack("<8I",*values))
            digest.update(hints)
            prices[name].update(left=left,total=total,refs=refs,terms=terms)
            sizes[name] = values
            if name in ("ref2","ref4"):
                plan = controls[c.name,name]
                require((left,table,terms,refs) == tuple(int(plan[k]) for k in
                        ("left_B","work_B","terms","refs")), "stored metadata")
                require(sha256(hints).hexdigest()==plan["hint_sha"], "stored hints")
        a, b = sizes["escaperef"], sizes["short"]
        require(a[:3] == b[:3] and a[5] >= b[5] and a[7] <= b[7], "short dominance")
        stats.update(saving=a[5]-b[5], extra=b[7]-a[7])
        for group in ("all", c.band):
            groups[group].update(stats)
        if detail:
            print(c.name, *[f"{k}={v}" for k,v in stats.items()])
    columns = ("pairs","visits","loads","full","h","l","counts","folded","short_visits",
               "short_loads","short_counts","saving","extra")
    print("band", *columns)
    for k,s in groups.items():
        print(k, *(s[j] for j in columns))
    print("method positions left_B terms parents")
    for k,s in prices.items():
        print(k,s["total"],s["left"],s["terms"],s["refs"])
    print("plans",digest.hexdigest())
    require(digest.hexdigest()=="bf7a46eff1a7efea8807fc8bb408298fc4adf89a2009f7f37dfd7fb9b75085f2",
            "expected Go audit plans")


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--detail",action="store_true")
    args = parser.parse_args()
    small()
    if args.fixtures or args.detail:
        development(args.detail)


if __name__ == "__main__":
    main()
