"""Audit changing-right single-thread products. Preserve every observation."""
import argparse
import csv
import gzip
import io
import math
from datetime import datetime
from pathlib import Path
from statistics import median

from single import collect, probes


ROOT = Path(__file__).resolve().parents[1] / "results/row-order/ternary"
# Name maps to (number of shapes, seed, [(phase, series count, pairs)]).
SCHEDULES = {
    "patch": (216, 2026122954, [("mul",3,10),("pack",2,8)]),
    "routing": (264, 2026122948, [("mul",3,10),("pack",2,8)]),
    "rescue": (162, 2026122946, [("mul",3,12),("pack",2,8)]),
    "linear": (124, 2026122923, [("mul",3,10),("pack",2,8)]),
    "pilot": (66, 2026122807, [("mul", 2, 4), ("pack", 1, 3)]),
    "repeat": (66, 2026122807, [("mul", 2, 4), ("pack", 1, 3)]),
    "lanes": (96, 2026122807, [("mul", 3, 5), ("pack", 2, 4)]),
    "tails": (300, 2026122807, [("mul", 2, 4)]),
    "streaming": (12, 2026122807, [("mul", 2, 4)]),
    "duets": (44, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "spans": (75, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "edge3": (90, 2026122807, [("mul", 3, 8)]),
    "carry": (75, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "carrylong": (75, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "radix": (160, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "radwide": (135, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "together": (284, 2026122919, [("mul",3,8),("pack",2,6)]),
    "together4": (142, 2026122919, [("mul",3,8),("pack",2,6)]),
    "fringe": (238, 2026122913, [("mul",3,8),("pack",2,6)]),
    "fringe4": (119, 2026122913, [("mul",3,8),("pack",2,6)]),
    "edgerule": (288, 2026122911, [("mul", 3, 8), ("pack", 2, 6)]),
    "edgerule4": (144, 2026122911, [("mul", 3, 8), ("pack", 2, 6)]),
    "cover": (184, 2026122909, [("mul", 3, 8), ("pack", 2, 6)]),
    "cover4": (92, 2026122909, [("mul", 3, 8), ("pack", 2, 6)]),
    "nine": (150, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "nine4": (75, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "sum2": (73, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "strips": (100, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "stripedge": (72, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "wing": (87, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
    "wingtail": (48, 2026122807, [("mul", 3, 8), ("pack", 2, 6)]),
}
CLOCKS = ("wall_ns", "thread_ns", "cpu_ns")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def save(path, items, check):
    dst = io.StringIO()
    w = csv.DictWriter(dst, fieldnames=list(items[0]), lineterminator="\n")
    w.writeheader()
    w.writerows(items)
    data = dst.getvalue().encode()
    if check:
        require(path.read_bytes() == data, "stale " + str(path))
    else:
        path.write_bytes(data)


def flag(r, ref):
    wall = int(r["wall_ns"])
    return ((not .95 <= int(r["thread_ns"]) / wall <= 1.05),
            (not .95 <= int(r["cpu_ns"]) / wall <= 1.05),
            max(probes(r)) > 1.10 * ref)


def elapsed(r, clock):
    return int(r[clock]) / (int(r["reps"]) * int(r["per_rep"]))


def paired(group, count, name, ref, clock, clean):
    # Pair samples with the same direction *and* the reversed pass.
    # Drop the entire quartet if any of the four bracketing tests fail.
    ratios = []
    for i in range(count):
        w = [group[i, side][m] for side in (0, 1) for m in (name, ref)]
        if clean and any(s["flag"] for s in w):
            continue
        a, b, c, d = (elapsed(s, clock) for s in w)
        ratios.append(math.sqrt((b / a) * (d / c)))
    return ratios


EDGE_BLOCKS = ((36,384), (54,2048), (90,896), (90,1152),
               (126,8192), (432,2048), (900,512), (1440,2048))


def edge_reader(m, k, n):
    r = m % 18
    if r in (16,17) or (k >= 1024 and r in range(8,13 if n == 2 else 16)):
        return "cover"
    return "nine18" if n == 4 else "nine36"


LINEAR_SHAPES = ((10,128),(40,128),(240,128),(80,512),(720,512),
                 (40,2048),(240,2048),(80,8192),(40,65408),(1920,2048))
LINEAR_BASE = ("lin2", "lin206", "linlast", "linrandom", "lin10")


def linear_profile(path=ROOT/"linear"/"profile.csv"):
    with path.open() as f:
        rows = list(csv.DictReader(f))
    expected = [(m,k,n,band) for m,k in LINEAR_SHAPES
                for band in LINEAR_BASE + (("linspread","lincluster") if m>=80 else ())
                for n in (1,2)]
    require(len(rows) == len(expected) == SCHEDULES["linear"][0], "linear profile size")
    out = {}
    for i, (row,(m,k,n,band)) in enumerate(zip(rows,expected)):
        case = f"{band}-{m}x{k}x{n}"
        require(row["case"] == case and row["band"] == band, "linear case order")
        require([int(row[a]) for a in ("m","k","n","seed")] ==
                [m,k,n,SCHEDULES["linear"][1]], "linear dimensions")
        require(len(bytes.fromhex(row["sha256"])) == 32, "linear digest")
        groups, eligible, runs, scanned, size, mask = [int(row[h]) for h in
            ("groups","eligible","runs","scanned","payload_B","mask_B")]
        require(groups == m//10 and size == 2*k*groups, "linear payload")
        mixed = 0 < eligible < groups
        require(0 <= eligible <= groups and mask == ((groups+7)//8 if mixed else 0),
                "linear bitmap")
        require((2 <= runs <= min(groups, 2*min(eligible,groups-eligible)+1)) if mixed
                else runs == 1, "linear run count")
        require(eligible*2*k + (groups-eligible) <= scanned <= size, "linear early exits")
        if band in ("lin2","lin206","linlast","linspread","lincluster"):
            good = {"lin2": groups, "lin206": groups, "linlast": 0,
                    "linspread": groups//2, "lincluster": groups//2}[band]
            require(eligible == good and scanned == size, "linear planted symbols")
            require(runs == {"linspread":groups,"lincluster":2}.get(band,1), "linear runs")
        if n == 2:
            require(all(rows[i-1][h] == row[h] for h in row if h not in ("case","n","sha256")),
                    "linear left changed with width")
        out[case] = i, row
    return out


RESCUE_SHAPES = ((40,128),(240,128),(720,512),(40,2048),(240,2048),(1920,2048),
                 (240,4096),(80,8192),(40,65408))
RESCUE_BANDS = ("iid05","iid10","iid20","few4","clash5","triple15","triple16","lastmiss","iidall")


def rescue_profile(path=ROOT/"rescue"/"profile.csv"):
    with path.open() as f:
        rows = list(csv.DictReader(f))
    expected = [(m,k,band,n) for m,k in RESCUE_SHAPES for band in RESCUE_BANDS for n in (1,2)]
    require(len(rows)==len(expected)==SCHEDULES["rescue"][0], "rescue profile size")
    out = {}
    for i, (r, (m,k,band,n)) in enumerate(zip(rows,expected)):
        case = f"{band}-{m}x{k}x{n}"
        require(r["case"]==case and r["band"]==band and
                [int(r[h]) for h in ("m","k","n","seed")]==[m,k,n,SCHEDULES["rescue"][1]],
                "rescue order and dimensions")
        require(len(bytes.fromhex(r["sha256"]))==32, "rescue digest")
        groups, fast, ok, changed, nnz, ex, events, body = (
            int(r[h]) for h in ("groups","eligible","oriented","changed","nnz",
                                "exceptions","events","payload_B"))
        require(groups==m//10 and body==groups*2*k, "rescue body")
        require(0<=fast<=ok<=groups and ok-fast<=changed<=2*(ok-fast), "rescue headers")
        require(groups-fast<=ex<=2*k*(groups-fast) and 3*ex<=nnz<=m*k, "rescue exceptions")
        require((ex==0)==(fast==groups), "rescue eligibility")
        cap = body//16
        fallback = 4*ex>cap
        require(r["fallback"]==str(fallback).lower() and events==(0 if fallback else ex),
                "rescue fallback")
        def bitmap(v):
            return (groups+7)//8 if 0<v<groups else 0
        require(int(r["linear_B"])==body+bitmap(fast) and
                int(r["orient_B"])==body+bitmap(ok)+(2*groups if changed else 0) and
                int(r["repair_B"])==body+4*events and
                int(r["csr_B"])==2*nnz+4*(2*m+1), "rescue layout")
        if band in ("few4","triple15"):
            require(ok==groups,"missing guaranteed orientation")
        elif band in ("clash5","triple16"):
            require(ok==0,"invalid orientation of obstruction")
        elif band=="lastmiss":
            require(fast==0 and events==ex==groups,"invalid planted miss")
        if band in ("few4","clash5","triple15","triple16"):
            require(nnz==(m*k if band in ("few4","clash5") else 3*body), "planted density")
        if band in ("iid10","iid20"):
            require(int(rows[i-2]["nnz"])<=nnz, "non-nested support sizes")
        if n==2:
            require(all(rows[i-1][h]==r[h] for h in r if h not in ("case","n","sha256")),
                    "rescue left changed with width")
        out[case] = i, r
    return out


ROUTING_SHAPES = ((80,128),(240,128),(80,512),(90,512),(100,512),(110,512),(720,512),
                  (80,2048),(240,2048),(1920,2048),(80,8192),(80,65408))
ROUTING_BANDS = ("rspread","rcluster","rshuffle","rhard","rquarter","rnearly",
                 "ronly","rnone","riid05","riid10","riid20")


PATCH_BANDS = ("p05","p10","p12","p14","p16","p18","p20","p25","p30","ptwo","pfour","pmix")


def patch_profile(path=ROOT/"patch"/"profile.csv"):
    with path.open() as f:
        rows = list(csv.DictReader(f))
    book = {}
    cases = [(m,k,b,n) for m,k in RESCUE_SHAPES for b in PATCH_BANDS for n in (1,2)]
    require(len(rows)==len(cases)==SCHEDULES["patch"][0],"patch dimensions")
    for i,(r,(m,k,b,n)) in enumerate(zip(rows,cases,strict=True)):
        tag = f"{b}-{m}x{k}x{n}"
        require(r["case"]==tag and r["band"]==b and len(bytes.fromhex(r["sha256"]))==32 and
                [int(r[h]) for h in ("m","k","n","seed")]==[m,k,n,SCHEDULES["patch"][1]],
                "patch order, digest or dimensions")
        g,e,z,x,c,y,u,p = (int(r[h]) for h in
            ("groups","eligible","nnz","exceptions","common","rare","events","payload_B"))
        require(g==m//10 and 0<=e<=g and p==2*g*k and g-e<=x<=2*k*(g-e)
                and y>=0 and c>=0 and x==c+y and 3*c+4*y<=z<=m*k,"patch counts")
        fallback = 4*x>p//16
        require(r["fallback"]==str(fallback).lower() and u==(0 if fallback else x) and
            [int(r[h]) for h in ("repair_B","linear_B","csr_B")]==
            [p+4*u,p+((g+7)//8 if 0<e<g else 0),2*z+4*(2*m+1)],"patch bytes")
        if b in ("ptwo","pfour","pmix"):
            require(x==p//128 and z==4*x and e==0 and not fallback,"planted positions")
            if b!="pmix":
                require(y==(x if b=="pfour" else 0),"planted coefficient support")
        elif b!="p05":
            require(int(rows[i-2]["nnz"])<=z,"nonzero count decreased")
        if n==2:
            require(all(rows[i-1][h]==r[h] for h in r if h not in ("case","n","sha256")),
                    "left changed across right widths")
        book[tag]=i,r
    return book


def routing_profile(path=ROOT/"routing"/"profile.csv"):
    from itertools import groupby
    with path.open() as f:
        rows = list(csv.DictReader(f))
    expected = [(m,k,b,n) for m,k in ROUTING_SHAPES for b in ROUTING_BANDS for n in (1,2)]
    require(len(rows)==len(expected)==SCHEDULES["routing"][0],"routing profile size")
    out = {}
    def reads(x):
        return x//4+x%4
    for i,(r,(m,k,b,n)) in enumerate(zip(rows,expected)):
        case = f"{b}-{m}x{k}x{n}"
        require(r["case"]==case and r["band"]==b and len(bytes.fromhex(r["sha256"]))==32 and
                [int(r[h]) for h in ("m","k","n","seed")]==[m,k,n,SCHEDULES["routing"][1]],
                "routing order, digest or dimensions")
        g,e,used,body,nnz,ex,ok,changed,scalar,vec = (int(r[h]) for h in (
            "groups","eligible","used","payload_B","nnz","exceptions","oriented","changed","scanned","vector_B"))
        flags = r["status"]
        require(g==m//10 and body==2*k*g and len(flags)==g and set(flags)<={"0","1"} and
                e==flags.count("1"),"routing labels")
        runs = [len(list(v)) for _,v in groupby(flags)]
        require(int(r["runs"])==len(runs) and int(r["original_reads"])==sum(map(reads,runs)),
                "ordered sweeps")
        # Enumerate every feasible cut independently of the implementation.
        best = max(s for s in range(e+1) if reads(s)+reads(g-s)==reads(g))
        require(used==best and int(r["indexedall_reads"])==reads(e)+reads(g-e) and
                int(r["indexed_reads"])==int(r["lookup_reads"])==reads(g),"indexed sweeps")
        require(e*2*k+g-e<=scalar<=vec<=body and vec%64==0 and vec-scalar<=63*(g-e),
                "scan lengths")
        require(e<=ok<=g and ok-e<=changed<=2*(ok-e) and g-e<=ex<=2*k*(g-e)
                and 3*ex<=nnz<=m*k, "routing alternatives")
        def mask(x):
            return (g+7)//8 if 0<x<g else 0
        def table(x):
            return 2*(1+g) if 0<x<g else 0
        require([int(r[h+"_B"]) for h in ("linear","indexedall","indexed","repair","orient","csr")] ==
                [body+mask(e),body+table(e),body+table(used),body+(4*ex if 4*ex<=body//16 else 0),
                 body+mask(ok)+(2*g if changed else 0),2*nnz+4*(2*m+1)],"routing bytes")
        if b in ("rspread","rcluster","rshuffle","rquarter","rnearly","ronly"):
            require(ex==g-e and scalar==body, "planted last miss")
            if b=="rshuffle":
                require(e==(g+1)//2,"shuffled count")
            else:
                target = {"rspread":("10"*g)[:g],"rcluster":"1"*((g+1)//2)+"0"*(g//2),
                          "rquarter":("1000"*g)[:g],"rnearly":"1"*(g//2)+"0"+"1"*(g-1-g//2),
                          "ronly":"1"*g}
                require(flags==target[b],"planted routing order")
        if b=="rhard":
            require(flags==("10"*g)[:g],"dense failures")
        if n==2:
            require(all(rows[i-1][h]==r[h] for h in r if h not in ("case","n","sha256")),
                    "routing left changed with width")
        out[case] = i,r
    return out


def shape_methods(suite, m, k, n):
    if suite == "patch":
        require((m,k) in RESCUE_SHAPES and n in (1,2), "patch shape")
        return {"auto","alias","look30","look40","repair","fastrepair","delayed","pairfix",
                "copypairfix","scan64","b16","b48","nine18","nine36","row8","dense","signedcsr",
                "tile8" if n==2 else "pinned" if k==128 else "vec8"}
    if suite == "routing":
        require((m,k) in ROUTING_SHAPES and n in (1,2), "routing shape")
        return {"auto","alias","look30","look40","linear","scan64","indexedall","indexed",
                "copyindex","indexlookup","repair","orient","signedcsr","b16","b48","nine18",
                "nine36","row8","dense","tile8" if n==2 else "pinned" if k==128 else "vec8"}
    if suite == "rescue":
        require((m,k) in RESCUE_SHAPES and n in (1,2), "rescue shape")
        return {"auto","alias","look30","look40","linear","repair","orient","copyorient",
                "orientlookup","signedcsr","b16","b48","nine18","nine36","row8","dense",
                "tile8" if n==2 else "pinned" if k==128 else "vec8"}
    if suite == "linear":
        require((m,k) in LINEAR_SHAPES and n in (1,2), "linear shape")
        return {"auto","alias","look30","look40","sh40","linear","copylinear","splitlookup",
                "b16","b48","nine18","nine36","row8","dense",
                "tile8" if n==2 else "pinned" if k==128 else "vec8"}
    if suite in ("together","together4"):
        require((1<=m<=17 and k in (128,512,2048,8192,65408))
                or (36<=m<=53 and k in (2048,8192))
                or (m-144 in (0,3,4,5,7,8,9,11,12,13,16,17) and k==65408)
                or (m-720 in (0,4,5,8,9,12,13,16,17) and k==2048), "together shape")
        common = {"auto","alias","cover","route","nine18","fringe","apart","pairs",
                  "together","copytogether","dense"}
        if suite=="together4":
            require(n==4, "together wide")
            return common | {"tile8"}
        require(n in (1,2), "together stream")
        return common | {"row8","nine36","tile8" if n==2 else "pinned" if k==128 else "vec8"}
    if suite in ("fringe","fringe4"):
        require((1<=m<=4 and k in (128,256,2048,8192,65408))
                or (36<=m<=53 and k in (128,256,2048,8192))
                or (720<=m<=737 and k==2048)
                or (m-144 in (0,1,2,3,4,7,9,16,17) and k==65408),"fringe shape")
        common = {"auto","alias","cover","route","nine18","fringe","fringe128","copyfringe","dense"}
        if suite=="fringe4":
            require(n==4, "fringe wide")
            return common | {"tile8"}
        require(n in (1,2), "fringe stream")
        return common | {"row8","nine36","tile8" if n==2 else "pinned" if k==128 else "vec8"}
    if suite in ("edgerule", "edgerule4"):
        require((m-m%18,k) in EDGE_BLOCKS, "edgerule shape")
        common = {"auto","alias","cover","copycover","route","nine18","dense"}
        if suite=="edgerule4":
            require(n==4, "edgerule wide")
            return common | {"tile8"}
        require(n in (1,2), "edgerule stream")
        return common | {"row8","nine36","vec8" if n==1 else "tile8"}
    if suite in ("cover","cover4"):
        require((72<=m<=89 and k in (128,1024)) or (720<=m<=737 and k in (128,4096))
                or (m in (18,19,21,25,35,36,37,51,53,61,62,63,64,65,67) and k==1024)
                or (m in (35,37,79,239,721) and k==65408),"cover shape")
        common={"auto","alias","cover","copycover","nine18","dense"}
        if suite=="cover4":
            require(n==4,"cover wide")
            return common|{"pair","base4","six","over6","tile8"}
        require(n in (1,2),"cover stream")
        ctrl={"tile8"} if n==2 else {"pinned","balanced"} if k==128 else {"vec8"}
        return common|{"nine36","s10","s30","o30","b16","b48","row8"}|ctrl
    if suite in ("nine", "nine4"):
        require((m == 720 and k in (128,256,384,512,768,1024,1152,1536,1664,2048,4096,6400,8192,12288,24576,65408))
                or (m in (18,19,35,36,37,70,144,180,238,240,509,719,721,1440,2040,2880,4096)
                    and k in (128,1024,4096)) or (m,k) in (
                    (144,1536),(144,1664),(288,4992),(288,5120),(432,17408),(432,17536),
                    (36,65408),(240,65408)), "nine shape")
        if suite=="nine4":
            require(n == 4, "nine panel width")
            return {"auto","alias","nine18","same9","base4","pair","look","shift",
                    "halves","six","short","dense","tile8"}
        require(n in (1,2), "nine stream width")
        ctrl = "tile8" if n==2 else "pinned" if k==128 else "vec8"
        return {"auto","alias","nine18","nine36","same9","b16","b48","s10","s30",
                "look30","sh30","carry","row8","dense",ctrl} | ({"balanced"} if k==128 else set())
    if suite=="radix":
        require(n in (1,2), "radix stream width")
        extra = ((m in (238,239,241) and k in (128,1024,12288))
                 or (m in (509,2040,4096,3840) and k==128)
                 or (m in (509,2040,4096,4800) and k in (384,1024,4096))
                 or (m==240 and k==384) or (m==70 and k in (128,1024,12288,65408)))
        if not extra:
            shape_methods("strips",m,k,n)
        ctrl = "tile8" if n==2 else "pinned" if k==128 else "vec8"
        return {"auto","alias","look30","sh30","look10","sh10","look40","sh40","same30",
                "b16","b48","s10","s30","f10","f40","carry","row8","dense",ctrl} | (
                {"balanced"} if k==128 else set())
    if suite=="radwide":
        require(n in (4,6,8),"radix panel width")
        extra = ((m in (19,39,78,509) and k in (128,1024))
                 or (m==240 and k in (128,256,384,1024,4096,12288,24576,65408)))
        if not extra:
            shape_methods("wing",m,k,n)
        return {"auto","alias","look","shift","samelook","halves","six","short","base4","dense","tile8"}
    if suite=="sum2":
        require(n==2 and ((m in (23,80,509,2040,4096,4097,16320)
                           and k in (128,256,257,384,416,509,1024,1025,4096,4127))
                          or (m in (2032,2048,2056) and k==384)), "sum2 shape")
        base={"auto","alias","direct","added","again","row8","dense","tile8"}
        return base if k%128 else base|{"b16","b48","f10","f40","s10","s30"}
    if suite in ("strips","stripedge"):
        require(n in (1,2),"stream width")
        base={"auto","alias","b16","b48","same48","f10","f40","s10","s30","carry","dense"}
        if suite=="strips":
            require((m in (10,16,20,30,40,48,80,240,480,960,4080) and k==128) or
                    (m in (80,480,1200) and k in (256,1024,4096)) or
                    (m==240 and (k in (256,32768,65408) or k in range(1024,24577,1024))) or
                    (m in (16320,65280,131040) and k==1024),"strip dimensions")
        else:
            require(m in (38,39,40,41,78,79,80,81,238,239,240,241) and k in (128,1024,12288),
                    "strip edge dimensions")
            base.update(("o30","o40"))
        if k==128:
            base.add("balanced")
        base.add("tile8" if n==2 else "pinned" if k==128 else "vec8")
        return base
    if suite in ("wing", "wingtail"):
        require(n in (4,6,8),"wing width")
        primary = {"auto", "alias", "halves", "short", "six", "base4", "dense", "tile8"}
        if suite == "wing":
            require((m in (10,20,40,80,160,320,480,2040,4080) and k == 128)
                    or (m in (20,80,320,2040,4080) and k in (384,1024,4096))
                    or (m in (16320,65520,131040) and k==1024)
                    or (m in (20,80) and k == 65408),"wing shape")
            return primary | {"twin"} | ({"carry"} if n==4 else set())
        require(m in (18,19,78,79,80,81,508,509) and k in (128,1024),"wing tail")
        return primary | {"over5","over6","over84"}
    if suite in ("carry", "carrylong"):
        require(n in (1, 2, 4), "carry width")
        if suite == "carry":
            require(k == 128 and m in (9, 10, 11, 16, 19, 20, 21, 30, 40, 80, 160, 320, 509, 510, 512, 1020, 1024, 1530, 1536, 2040, 2048, 3070, 3072, 4090, 4096), "carry panel")
        else:
            require((m in (30, 80, 509, 2040, 4090) and k in (256, 384, 1024, 4096))
                    or (m in (16380, 65530, 131070) and k == 1024)
                    or (m in (20, 80) and k == 65408), "carry depth")
        methods = {"auto", "alias", "dense", "carry"}
        if n == 4:
            return methods | {"span", "tile8"}
        if k == 128:
            return methods | {"balanced", "pinned" if n == 1 else "tile8"}
        return methods | {"vec8" if n == 1 else "tile8"}
    if suite == "duets":
        require(m in (4,7,8,9,15,16,17,24,31,32,64,127,128,256,509,512,768,1024,1536,2048,3072,4096) and k==128 and n in (1,2), "duet shape")
        return {"auto","alias","dense","body","duo","balanced"} | ({"pinned","rows"} if n==1 else {"tile8"})
    if suite == "spans":
        require(n==4 and ((m in (16,64,128,509,512,2048,4096) and k in (32,64,96,128,256,384,416,512,1024,2048)) or
                          (m in (8192,16384,32768,65536,131072) and k==1024)), "span shape")
        return {"auto","alias","dense","span","pair","tile8"} | ({"wide"} if k==128 else set())
    if suite == "edge3":
        require(m in (8,64,509) and k in (1,2,3,4,5,6,7,8,11,15,16,17,23,24,31,32,33,47,48,63,64,65,79,80,95,96,97,111,112,127) and n==3,"triple shape")
        return {"auto","alias","dense","direct","four"}
    if suite == "lanes":
        names = {"auto", "body", "dense"}
        if n == 1:
            return names | {"rows", "lane", "dup", "pinned"}
        return names | {"tile8", "wide" if n == 4 else "four"}
    if suite == "tails":
        return {"auto", "dense", "direct"}
    if suite == "streaming":
        return {"auto", "dense"} | ({"vec8"} if n == 1 else {"tile8", "tile4"})
    if suite in ("pilot", "repeat"):
        names = {"auto", "dense", "vec2", "blas"}
        names.update(("vec4", "vec8") if n == 1 else ("tile4", "tile8"))
        if n == 1 and k == 128:
            names.add("pinned")
        if n < 4:
            names.add("four")
        if k % 128:
            names.add("direct")
        return names
    raise ValueError("suite")


def audit(rows, suite, phase, series, pairs):
    count, seed, _ = SCHEDULES[suite]
    profile = linear_profile() if suite == "linear" else rescue_profile() if suite == "rescue" else routing_profile() if suite == "routing" else patch_profile() if suite == "patch" else None
    groups = collect(rows)
    require(len(groups) == count and len({k[0] for k in groups}) == count, "case count")
    controls = sorted(x for r in rows for x in probes(r))
    ref = controls[len(controls) // 5]
    stamps = []
    for r in rows:
        require(int(r["series"]) == series and r["phase"] == phase, "phase or series")
        require(int(r["seed"]) == seed and int(r["per_rep"]) == (4 if phase == "mul" else 1), "seed or work")
        require(all(int(r[x]) > 0 for x in CLOCKS), "missing clock")
        require(len(bytes.fromhex(r["sha256"])) == 32, "digest")
        r["flags"] = flag(r, ref)
        r["flag"] = any(r["flags"])
        stamps.append(datetime.fromisoformat(r["start"].replace("Z", "+00:00")))
    require(all(x < y for x, y in zip(stamps, stamps[1:])), "clock order")
    meta = {}
    times, comparisons = [], []
    for key, group in sorted(groups.items()):
        case = key[0]
        first = group[0, 0]
        base = first["auto"]
        m, k, n = (int(base[h]) for h in ("m", "k", "n"))
        require(case == f"{base['band']}-{m}x{k}x{n}", "shape")
        require(set(first) == shape_methods(suite, m, k, n), "method set " + case)
        require(len(group) == 2 * pairs, "pair count")
        if suite in ("duets", "spans", "edge3", "carry", "carrylong", "wing", "wingtail", "strips", "stripedge", "sum2", "radix", "radwide", "nine", "nine4", "cover", "cover4", "edgerule", "edgerule4", "fringe", "fringe4", "together", "together4", "linear", "rescue", "routing", "patch"):
            if suite=="routing":
                require(case in profile,"unexpected routing case")
                ix,row = profile[case]
                require(base["sha256"]==row["sha256"],"routing input mismatch")
                require(all(int(q["order_seed"])==971*series+ix for part in group.values()
                            for q in part.values()),"routing schedule")
                for name,field in (("linear","linear_B"),("scan64","linear_B"),
                                   ("indexedall","indexedall_B"),("indexed","indexed_B"),
                                   ("copyindex","indexed_B"),("indexlookup","indexed_B"),
                                   ("look40","payload_B"),("look30","payload_B"),
                                   ("repair","repair_B"),("orient","orient_B"),("signedcsr","csr_B")):
                    require(first[name]["left_B"]==row[field] and int(first[name]["work_B"])==0,
                            "routing bytes "+name)
            elif suite == "patch":
                require(case in profile,"unexpected patch case")
                ix,row = profile[case]
                require(base["sha256"]==row["sha256"],"patch input mismatch")
                require(all(int(q["order_seed"])==971*series+ix for part in group.values()
                            for q in part.values()), "patch schedule")
                sizes = {**dict.fromkeys(("repair","fastrepair","delayed","pairfix","copypairfix"),"repair_B"),
                         "scan64":"linear_B","signedcsr":"csr_B","look40":"payload_B"}
                for name, field in sizes.items():
                    require(first[name]["left_B"]==row[field] and int(first[name]["work_B"])==0,
                            "patch bytes "+name)
            elif suite == "rescue":
                require(case in profile,"unexpected rescue case")
                ix,row = profile[case]
                require(base["sha256"]==row["sha256"],"rescue input mismatch")
                require(all(int(q["order_seed"])==971*series+ix for part in group.values()
                            for q in part.values()), "rescue schedule")
                for name, field in (("linear","linear_B"),("repair","repair_B"),
                                    ("orient","orient_B"),("copyorient","orient_B"),
                                    ("orientlookup","orient_B"),("signedcsr","csr_B")):
                    require(first[name]["left_B"]==row[field] and int(first[name]["work_B"])==0,
                            "rescue bytes "+name)
            elif suite == "linear":
                require(case in profile, "unexpected linear case")
                ix, row = profile[case]
                require(base["sha256"] == row["sha256"], "linear input mismatch")
                require(all(int(q["order_seed"]) == 971*series+ix for part in group.values()
                            for q in part.values()), "linear schedule")
                for name in ("linear","copylinear","splitlookup"):
                    require(int(first[name]["left_B"]) == int(row["payload_B"])+int(row["mask_B"])
                            and int(first[name]["work_B"]) == 0, "linear bytes "+name)
            else:
                require(base["band"] == suite, "family")
            for h in ("left_B", "work_B"):
                require(first["alias"][h] == base[h], "identity control")
            if "row8" in first:
                require(int(first["row8"]["left_B"])==m*k and int(first["row8"]["work_B"])==0,
                        "direct INT8 payload")
            if suite in ("edgerule","edgerule4","fringe","fringe4","together","together4"):
                choice = edge_reader(m,k,n)
                if suite.startswith("edgerule") and choice == "cover":
                    require(10*(2*(m//18)+(m%18)//8) >= m, "infeasible edgerule")
                for h in ("left_B","work_B"):
                    require(first["route"][h]==first[choice][h], "edgerule size "+h)
            if suite=="sum2":
                for name in ("direct","added","again"):
                    require(first[name]["left_B"]==first["direct"]["left_B"],"vector payload")
                    staged=(k>128 if name=="direct" else k%128!=0)
                    require(int(first[name]["work_B"])==(8*min(m,4096) if staged else 0),
                            "vector workspace "+name)
            for name in {"b16","b48","same48","s10","s30","f10","f40","o30","o40",
                         "look10","look30","look40","sh10","sh30","sh40","same30"} & set(first):
                q, r = divmod(m,10)
                size = 2*q*k+r*(k//4)
                if name in ("b16","b48","same48"):
                    size=m*k//4
                if name in ("o30","o40") and r>=8:
                    size=2*(q+1)*k
                require(int(first[name]["left_B"])==size and int(first[name]["work_B"])==0,
                        "strip bytes "+name)
            for name in {"cover","copycover"} & set(first):
                q,r=divmod(m,18)
                cap=16*q+r
                u=cap//8
                units=cap if m<18 or 10*u<m else 8*u
                require(int(first[name]["left_B"])==units*(k//4) and
                        int(first[name]["work_B"])==(4*k if n==4 and m>=18 else 0),"cover layout "+name)
            for name in {"nine18", "nine36", "same9", "fringe", "fringe128", "copyfringe",
                         "apart", "pairs", "together", "copytogether"} & set(first):
                q, r = divmod(m,18)
                require(int(first[name]["left_B"]) == 4*q*k + r*(k//4) and
                        int(first[name]["work_B"]) == (4*k if n==4 and q else 0), "nine layout "+name)
            for name in {"span", "pair", "duo", "balanced"} & set(first):
                require(int(first[name]["left_B"]) == m*k//4 and
                        int(first[name]["work_B"]) == (4*k if name in ("span", "pair") else 0), "prefix layout")
            for name in {"halves","short","twin","six","over5","over6","over84","base4",
                         "look","shift","samelook"} & set(first):
                q, r = divmod(m, 10)
                size = 2*q*k + r*(k//4)
                if name=="base4":
                    size = m*k//4
                elif name.startswith("over") and q and r>=8:
                    size = 2*(q+1)*k
                require(int(first[name]["left_B"]) == size and
                        int(first[name]["work_B"]) == k*n, "wide layout "+name)
            if "carry" in first:
                q, r = divmod(m, 10)
                require(int(first["carry"]["left_B"]) == 2*q*k + r*(k//4), "five-row bytes")
                require(int(first["carry"]["work_B"]) == (k*n if q and n > 1 else 0), "carry workspace")
        require(0 < int(base["left_B"]) <= m * ((k+3)//4), "payload cap")
        for method, info in sorted(first.items()):
            items = [g[method] for g in group.values()]
            for r in items:
                require(all(r[h] == base[h] for h in ("sha256", "band", "m", "k", "n")), "input changed")
                require(all(r[h] == info[h] for h in ("left_B", "work_B", "probe_reps")), "allocation or control changed")
                require(int(r["left_B"]) > 0 and int(r["work_B"]) >= 0, "invalid bytes")
            meta[case, method] = (info["sha256"], info["left_B"], info["work_B"])
            row = dict(case=case, phase=phase, series=series, method=method,
                       left_B=info["left_B"], work_B=info["work_B"], samples=len(items),
                       flags=sum(r["flag"] for r in items))
            for clock in CLOCKS:
                row[clock] = "%.4f" % median(elapsed(s, clock) for s in items)
            times.append(row)
        for reference in sorted(set(first) - {"auto"}):
            row = dict(case=case, phase=phase, series=series, candidate="auto", reference=reference)
            for clock in CLOCKS:
                all_ratios = paired(group, pairs, "auto", reference, clock, False)
                good = paired(group, pairs, "auto", reference, clock, True)
                row["clean_pairs"] = len(good)
                row[clock[:-3]] = "%.6f" % median(all_ratios)
                row[clock[:-3]+"_clean"] = "%.6f" % median(good) if good else ""
            comparisons.append(row)
    summary = dict(phase=phase, series=series, cases=count, intervals=len(rows),
                   probe_p20_ns="%.4f" % ref, flagged=sum(r["flag"] for r in rows),
                   thread=sum(r["flags"][0] for r in rows), process=sum(r["flags"][1] for r in rows),
                   probe=sum(r["flags"][2] for r in rows))
    return summary, meta, times, comparisons, stamps[0], stamps[-1]


def report(suite, check=False, root=ROOT, offsets=None):
    folder = root / suite
    times, comparisons, controls, spans = [], [], [], []
    anchor = None
    expected = set()
    for phase, runs, pairs in SCHEDULES[suite][2]:
        start = (offsets or {}).get(phase, 0)
        for i in range(start+1, start+runs+1):
            src = folder / f"{phase}{i}.csv.gz"
            expected.add(src)
            with gzip.open(src, "rt") as f:
                rows = list(csv.DictReader(f))
            a, meta, t, c, begin, end = audit(rows, suite, phase, i, pairs)
            if anchor is None:
                anchor = meta
            require(anchor == meta, "series inputs, plan bytes or scratch changed")
            require(all(end < lo or begin > hi for lo, hi in spans), "series overlap")
            spans.append((begin, end))
            controls.append(a)
            times.extend(t)
            comparisons.extend(c)
    require(set(folder.glob("*.csv.gz")) == expected, "unexpected logs")
    save(folder/"audit.csv", controls, check)
    save(folder/"times.csv", times, check)
    save(folder/"comparisons.csv", comparisons, check)
    print(suite, sum(a["intervals"] for a in controls), "intervals",
          sum(a["flagged"] for a in controls), "flagged",
          len(comparisons), "comparisons")
    return anchor, spans


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("suite", choices=SCHEDULES)
    cli.add_argument("--check", action="store_true")
    args = cli.parse_args()
    report(args.suite, args.check)
