"""Learn column dictionaries on a small prefix and test unseen raw rows.

Counts refer to the recorded ARM1176 guest, not elapsed time. The test-only
certificate uses raw left bits but no right operand or expected product.
"""
from argparse import ArgumentParser
from collections import Counter
import csv
from hashlib import sha256
from itertools import combinations
from random import Random

import turns_rival_basis as basis
from turns_rival_basis import check

K = 128
ROOT = basis.ROOT/"results/row-order/arbor"
LABELS = dict(M="tree", D="positive", C="center", Y="hybrid")
# Calibration constants of the frozen guest. Do not transfer them to another build.
START = dict(M=1245, D=1249, C=1713, Y=1245)
ROW = dict(M=19, D=14, C=13, Y=19)


def records(name):
    with (ROOT/(name+".csv")).open() as stream:
        return list(csv.DictReader(stream))


def old_recipes():
    out = {}
    for r in records("recipes"):
        data = bytes.fromhex(r["hex"])
        for j, tag in enumerate(LABELS):
            chunk = data[272*j:272*(j+1)]
            h, g = chunk[:2]
            mask = int.from_bytes(chunk[2:18], "little")
            pairs = [(chunk[i],chunk[i+1]) for i in range(18,18+2*h,2)]
            out[r["case"],tag] = (g, mask, pairs)
    return out


def inputs():
    lut = {bytes((x>>i)&1 for i in range(8)):x for x in range(256)}
    for r in records("cases"):
        key = r["case"]
        body = (basis.ROOT/"build/row-groups-inputs"/(key+".pmm1")).read_bytes()
        end = 64+128*int(r["m"])
        check(sha256(body[64:end+512]).hexdigest() == r["inputs"], "fixture digest")
        rows = [int.from_bytes(bytes(lut[body[j:j+8]] for j in range(i,i+128,8)),"little")
                for i in range(64,end,128)]
        yield r, rows


def learn(rows):
    """Pure training. Do not inspect the validation/test rows or old recipes."""
    price = 1  # Require at least two occurrences in this small training set.
    col = basis.columns(rows,K)
    mask = sum(1<<j for j,(a,b) in enumerate(col) if a.bit_count() > b.bit_count())
    book = {}
    for tag, flip in (("D",0), ("C",mask)):
        slots = [(b if flip>>j&1 else a,0) for j,(a,b) in enumerate(col)]
        _, pairs = basis.fill(slots,[],K,False,price)
        book[tag] = 0,flip,pairs
    u, _ = basis.spanning(col)
    t, _, _, _ = basis.exchange(u,col)
    _, states = basis.evaluate([t],col)
    _, _, forest = basis.prune(t,states,len(rows)//40)
    start = basis.encode(forest,states,K)
    _, pairs = basis.fill(*start,K,price=price)
    book["Y"] = len(start[1]),0,pairs
    return book


def labels(cols, recipe):
    """Label the forest, then return bit planes of the additions and subtractions."""
    g, mask, pairs = recipe
    vals = [(b,a) if mask>>j&1 else (a,b) for j,(a,b) in enumerate(cols)]
    children = set()
    for a,b in pairs[:g]:
        check(a not in children and b not in children, 'shared forest child')
        children.update((a,b))
        check(a < b < len(vals), "forest order")
        vals.append(basis.combine(vals[a],vals[b]))
    parent = [0]*len(vals)
    for j in range(len(vals)-1,-1,-1):
        p,n = vals[j]
        prev = parent[j]
        here = p | (prev & ~n)
        if j >= K:
            a,b = pairs[j-K]
            parent[a] = parent[b] = here
        vals[j] = here & ~prev,prev & ~here
    return vals


def scan(cols, recipe, tag, target, verify=False):
    """Return the exact projected instruction numerator for every prefix.

    target is deployment m. The denominator is the number of observed rows.
    Fixed overheads are never scaled as per-row costs.
    """
    n = (cols[0][0]|cols[0][1]).bit_count()
    g, mask, pairs = recipe
    check(0 <= g <= len(pairs) < K and (tag == 'C' or not mask), 'recipe bounds')
    vals = labels(cols,recipe)
    positive = negative = terms = 0
    for p,q in vals:
        positive ^= p
        negative ^= q
        terms += (p|q).bit_count()

    def cost(h):
        fixed = START[tag] + 14*h + 20*(h>0)
        rows = ROW[tag]*n + 6*terms-positive.bit_count()-negative.bit_count()
        return fixed*n + rows*target

    curve = {g:cost(g)}
    for a,b in pairs[g:]:
        i,j = sorted((a,b))
        check(i < j < len(vals), "pair order")
        x,y = vals[i]
        u,v = vals[j]
        if a > b:
            check(tag == 'Y', 'unexpected subtraction')
            p,q = x&v, y&u
            drop_pos, drop_neg = q,p
        else:
            p,q = x&u, y&v
            drop_pos, drop_neg = p,q
        hit = p|q
        vals[i] = x&~hit,y&~hit
        vals[j] = u&~hit,v&~hit
        vals.append((p,q))
        positive ^= drop_pos
        negative ^= drop_neg
        terms -= hit.bit_count()
        h = len(vals)-K
        curve[h] = cost(h)
        if verify:
            pp = [0,0]
            t = 0
            for a0,b0 in vals:
                pp[0] ^= a0
                pp[1] ^= b0
                t += (a0|b0).bit_count()
            check((positive,negative,terms) == (*pp,t), "prefix parity")
    return curve, vals


def base(rows, target, large=True):
    """Project the recorded controls from row degrees, with the denominator len(rows)."""
    n = len(rows)
    d = [x.bit_count() for x in rows]
    zeros = d.count(0)
    idx = 146*n+sum(14+18*(v//4)+6*(v%4) for v in d)*target
    if zeros == n:
        direct = (2*target+81)*n
    elif min(d) == max(d):
        direct = idx-40*n
    else:
        direct = idx+(15*n-18*zeros)*target-73*n
    options = {"direct-or-csr":direct, "index":idx, "word4":(4695+218*target)*n}
    if large:
        options["word-rot"] = (26097+80*target)*n
    return options


def fit(projected, reference, margin=True):
    cost, tag, h = min((cost,label,h) for label,path in projected.items()
                       for h,cost in path.items())
    ok = 20*cost < 19*reference if margin else cost < reference
    return (tag,h) if ok else None


def stress():
    """No duplicated masks. Change the column layout while preserving the degree."""
    rng = Random(202612280945)
    masks = rng.sample(list(combinations(range(16),8)),2048)
    normal = [sum(255 << (8*j) for j in s) for s in masks]
    shifted = [sum(1 << (j+16*b) for j in s for b in range(8)) for s in masks]
    for key,rows in (("stable",normal), ("drift",normal[:192]+shifted[192:])):
        check(len(set(rows)) == len(rows), "duplicate control")
        yield dict(band="stress",case=key), rows
    # Every new mask travels with its complement. These two controls also have
    # the same per-column frequencies on the deployment rows.
    prefix = normal[:192]
    all_bits = (1<<K)-1
    seen,alternate = set(prefix),set(prefix)
    cases = [list(prefix),list(prefix)]
    for a,b in zip(normal[192:],shifted[192:]):
        pairs = ((a,a^all_bits),(b,b^all_bits))
        if any(x in seen for x in pairs[0]) or any(x in alternate for x in pairs[1]):
            continue
        for dest,pair in zip(cases,pairs):
            dest.extend(pair)
        seen.update(pairs[0])
        alternate.update(pairs[1])
        if len(cases[0])==2048:
            break
    for key,rows in zip(("balanced-stable","balanced-drift"),cases):
        check(len(set(rows))==len(rows)==2048, "size control")
        check(all(x.bit_count()==64 for x in rows), "row degrees")
        check(all(x.bit_count()==928 for x,_ in basis.columns(rows[192:],K)), "marginals")
        yield dict(band="stress",case=key), rows


def reverse(vals, cols, recipe):
    """Verify exact coefficients for all rows, without inspecting B or C."""
    g, mask, pairs = recipe
    use = list(vals)
    for a,b in reversed(pairs[g:]):
        plus, minus = use.pop()
        check(not (plus & minus), "mixed term")
        for idx in (a,b):
            p,q = use[idx]
            check(not ((p|q) & (plus|minus)), "overlapping replacements")
            use[idx] = (p|minus,q|plus) if a>b and idx==a else (p|plus,q|minus)
    state = [0]*len(use)
    for j in reversed(range(len(use))):
        p,q = use[j]
        prev = state[j]
        check(not (p&prev) and not (q & ~prev), "invalid state change")
        here = (prev|p) & ~q
        if j<K:
            check(here == cols[j][mask>>j&1], "coefficient changed")
        else:
            a,b = pairs[j-K]
            state[a] = state[b] = here


def audit_old(key, cols, rows, old, counts):
    """Check the formulae against all recorded full phases of four controls and four recipes."""
    n = len(rows)
    for label,x in base(rows,n).items():
        check(counts[key,label]*n == x, (key,label))
    for tag,label in LABELS.items():
        recipe = old[key,tag]
        path, terms = scan(cols,recipe,tag,n)
        check(path[len(recipe[-1])] == counts[key,label]*n, (key,label))
        reverse(terms,cols,recipe)


def small_center(col, mask, rank):
    """Only 32 columns eligible for a pair. Keep all 128 singleton terms."""
    active = [v[mask>>j&1] for j,v in enumerate(col)]
    ids = list(range(K))
    if rank:
        ids.sort(key=lambda j:-active[j].bit_count())
    ids = sorted(ids[:32])
    _,pairs = basis.fill([(active[j],0) for j in ids], [], 32, False, 1)
    remap = ids + list(range(K,K+len(pairs)))
    return 0,mask,[(remap[i],remap[j]) for i,j in pairs]


def samples(train, valid, cols, target):
    """Keep training and validation projections separate from exact test counts."""
    book = learn(train)
    train_col = basis.columns(train,K)
    valid_col = basis.columns(valid,K)
    seen = {tag:scan(train_col,r,tag,target)[0] for tag,r in book.items()}
    other = {name:small_center(train_col,book["C"][1],rank)
             for name,rank in (("first",False),("rank",True))}
    hold, actual = {},{}
    for name,r in {**book,**other}.items():
        tag = name if name in book else "C"
        hold[name] = scan(valid_col,r,tag,target)[0]
        actual[name], vals = scan(cols,r,tag,target)
        reverse(vals,cols,r)
        check(all(c%target==0 for c in actual[name].values()), "actual denominator")
    for curves in (hold,actual):
        curves["cap"] = {h:c for h,c in curves["C"].items() if h<=31}
    return seen,hold,actual,book


def compare(train, valid, test, sampled, quick, large):
    target = len(test)
    tr, val, obs, book = sampled
    rt, rv = (min(base(r,target,large).values()) for r in (train,valid))
    refs = base(test,target,large)
    baseline = min(refs,key=refs.get)
    ro = refs[baseline]
    tentative = fit(tr,rt,False)
    selected = fit({k:val[k] for k in book},rv)
    shortcut = 5*min(quick[1]["C"].values()) < 4*rv

    def actual(sel):
        return ro if sel is None else obs[sel[0]][sel[1]]

    def guard(chosen, curves):
        if chosen is None:
            return ro, None
        tag = chosen[0]
        low, h = min((cost,h) for h,cost in curves[tag].items())
        if 20*low >= 19*ro:
            return ro, None
        return low, (tag,h)

    def one(tag):
        return guard(fit({tag:val[tag]},rv),obs)[0]

    cert, used = guard(selected,obs)
    fast = guard(("C",None),quick[2])[0] if shortcut else cert
    frozen = actual(selected) if 20*actual(selected)<19*ro else ro
    oracle = min(ro,min(min(obs[k].values()) for k in book))
    costs = dict(base=ro, always=obs["C"][len(book["C"][2])], train=actual(tentative),
                 valid=actual(selected), frozen=frozen, fixed=one("C"), guard=cert,
                 progressive=fast,
                 first=one("first"), rank=one("rank"), cap=one("cap"), oracle=oracle)
    check(all(x%target==0 for x in costs.values()), "exact scale")
    check(oracle <= cert <= frozen <= ro, "guard ordering")

    def code(sel):
        return "-" if sel is None else sel[0]+str(sel[1])

    return dict(baseline=baseline, train_n=len(train), large=large, shortcut=shortcut,
                selected=code(selected), used=code(used), size=target,
                **{k:x//target for k,x in costs.items()})


def check_prefix(cols, target, sampled, marker):
    tag,h = marker[0],int(marker[1:])
    g,mask,pairs = sampled[3][tag]
    recipe = g,mask,pairs[:h]
    curve, vals = scan(cols,recipe,tag,target)
    reverse(vals,cols,recipe)
    check(curve[h] == sampled[2][tag][h], "truncated recipe")
    terms = sum((p|q).bit_count() for p,q in vals)
    left = 1+2*h+terms+target*(1+(tag=="Y"))+16*(tag=="C")
    work = 8*(K+h+(tag=="C"))
    return left,work


def novel_rows(test, seen, marker, book):
    # Keep the earlier validation decision unchanged and count each new mask only once.
    test = list(dict.fromkeys(x for x in test if x not in seen))
    n = len(test)
    if not n:
        return 0,0,0
    reference = min(base(test,n).values())//n
    if marker == "-":
        return n,reference,reference
    tag,h = marker[0],int(marker[1:])
    g,mask,pairs = book[tag]
    recipe = g,mask,pairs[:h]
    cols = basis.columns(test,K)
    path,vals = scan(cols,recipe,tag,n)
    reverse(vals,cols,recipe)
    return n,reference,path[h]//n


def analyze(r, rows, old=None, counts=None):
    key = r["case"]
    if old is not None:
        audit_old(key,basis.columns(rows,K),rows,old,counts)
    valid, test = rows[128:192], rows[192:]
    cols = basis.columns(test,K)
    quick = None
    for n in (32,128):
        train = rows[:n]
        seen = set(train+valid)
        copies = sum(x in seen for x in test)
        sampled = samples(train,valid,cols,len(test))
        if quick is None:
            quick = sampled
        checked = {"-":(0,0)}
        for large in (True,False):
            row = compare(train,valid,test,sampled,quick,large)
            for marker in (row["selected"],row["used"]):
                if marker not in checked:
                    checked[marker] = check_prefix(cols,len(test),sampled,marker)
            left,work = checked[row["used"]]
            check(work <= 2048, "dictionary work")
            if large and n==128:
                row["novel"] = novel_rows(test,seen,row["selected"],sampled[3])
            yield dict(case=key,band=r["band"],duplicates=copies,left=left,work=work,**row)


def run_old():
    old = old_recipes()
    counts = {(r["case"],r["method"]):int(r["insns"]) for r in records("arm/counts")
              if r["phase"]=="full"}
    for r,rows in inputs():
        yield from analyze(r,rows,old,counts)


def self_test():
    # The first pair costs 34 instructions. Five hits save 7 or 5 each.
    for row,delta in ((3,-1),(7,9)):
        path,_ = scan(basis.columns([row]*5,K),(0,0,[(0,1)]),"D",5,True)
        check(path[1]-path[0] == 5*delta, "odd tail")
    rows = list(range(64))+[0,(1<<K)-1]
    cols = basis.columns(rows,K)
    pairs = [(0,1),(2,3),(128,129),(4,5),(130,131),(132,0),(132,1)]
    recipe = 5,0,pairs
    curve,vals = scan(cols,recipe,"Y",len(rows),True)
    check(vals[-1][1] and vals[-2][1], "unused subtraction control")
    for h in curve:
        part = 5,0,pairs[:h]
        _,v = scan(cols,part,"Y",len(rows),True)
        reverse(v,cols,part)
        body = 0
        for i in range(len(rows)):
            body += 19
            for signs in zip(*v):
                count = sum(x>>i&1 for x in signs)
                body += 12*(count//2)+5*(count%2)
        check(curve[h] == (1245+20+14*h+body)*len(rows), "explicit loop")
    bad = list(vals)
    p,q = bad[0]
    bad[0] = p^1,q
    try:
        reverse(bad,cols,recipe)
    except ValueError:
        return
    raise ValueError("accepted a corrupted coefficient")


POLICIES = ("base","always","train","valid","frozen","guard","fixed","progressive",
            "first","rank","cap","oracle")


def report(label, group):
    total = {k:sum(r[k] for r in group) for k in POLICIES}
    size = sum(r["size"] for r in group)
    print(f"{label}  n={len(group)}  rows={size}  duplicates={sum(r['duplicates'] for r in group)}")
    print("    policy   predicted   fewer more same")
    for key in POLICIES:
        if key=="progressive" and group[0]["train_n"]==32:
            continue
        wins = sum(r[key]<r["base"] for r in group)
        losses = sum(r[key]>r["base"] for r in group)
        print(f"{key:>11} {total[key]:11} {wins:6} {losses:4} {len(group)-wins-losses:4}")
    saved = total["base"]-total["guard"]
    print("  candidates",sum(r["selected"]!="-" for r in group),
          "adopted",dict(Counter(r["used"][0] for r in group)),
          "shortcut",sum(r["shortcut"] for r in group))
    print("  extra instructions/row at R=1/16/128",*(round(saved*w/size,3) for w in (1,16,128)))
    print("  adopted dictionaries only, left/work B",sum(r["left"] for r in group),
          sum(r["work"] for r in group))
    if "novel" in group[0]:
        trial = [r["novel"] for r in group if r["novel"][0]]
        print("  unique unseen, cases/rows/base/valid/wins/losses",len(trial),
              *map(sum,zip(*trial)),sum(v<b for _,b,v in trial),sum(v>b for _,b,v in trial))
    return total


def main(args):
    if args.check:
        self_test()
    for r,rows in stress():
        for item in analyze(r,rows):
            if not item["large"] or item["train_n"]!=128:
                continue
            print(item["case"],item["selected"],item["used"],item["base"],
                  item["valid"],item["guard"])
            if args.check:
                expected = {"stable":(86994,86994), "drift":(557754,174577),
                            "balanced-stable":(86966,86966),
                            "balanced-drift":(559912,174577)}[r["case"]]
                check(item["base"]==174577 and (item["valid"],item["guard"])==expected,
                      "control result")
    if not args.fixtures:
        return
    results = list(run_old())
    expected = {(128,True):13561188,(128,False):17051215,
                (32,True):14505999,(32,False):18558790}
    for (n,large),goal in expected.items():
        section = [r for r in results if r["train_n"]==n and r["large"]==large]
        print(f"\ntrain={n}  work limit={32 if large else 4} KiB")
        if args.verbose:
            keys = [k for k in POLICIES if n==128 or k!="progressive"]
            print("case rows overlap reference validation kept",*keys)
            for r in section:
                print(r["case"],r["size"],r["duplicates"],r["baseline"],r["selected"],
                      r["used"],*(r[k] for k in keys))
        total = report("all",section)
        if args.check:
            check(len(section)==42 and total["guard"]==goal, "inventory or guard total")
            if n==128 and large:
                check(tuple(total[k] for k in POLICIES) ==
                      (18484301,18863916,14009218,13689292,13571746,13561188,
                       13800806,13786595,18360210,18135541,18115915,13532261),
                      "comparison totals")
                check(tuple(map(sum,zip(*(r["novel"] for r in section)))) ==
                      (151884,11626757,10628098), "unseen mask totals")
        if n==128 or large:
            report("public",[r for r in section if r["band"]=="public"])
        if n==128:
            report("artificial nine",[r for r in section if r["band"] in ("few","cloud","iid")])


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",help="run controls and check totals")
    cli.add_argument("--fixtures",action="store_true",help="also read the 42 local PMM1 files")
    cli.add_argument("--verbose",action="store_true",help="print per-input predictions")
    main(cli.parse_args())
