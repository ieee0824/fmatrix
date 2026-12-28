"""Price closed deletions of an already encoded positive sum DAG. No timing.

The residual parse is frozen. Re-parsing with fewer symbols is a different
problem. For tail cost 7 we allow one optional expansion on each row.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from random import Random
from interval_sum_tree import ROOT, fixture, check, records

BIAS = ROOT/"results/row-order/bias"


def centers():
    with (BIAS/"cases.csv").open() as src:
        roster = list(DictReader(src))
    with (BIAS/"arm/counts.csv").open() as src:
        old = {(p["case"],p["phase"]): p for p in DictReader(src) if p["method"]=="early"}
    labels = {r["case"]:bytes.fromhex(r["hex"]) for r in records("recipes.csv")}
    check(len(roster)==len(labels)==42, "42 cases")
    for r in roster:
        name, m = r["case"], int(r["m"])
        check(sha256(labels[name]).hexdigest() == r["recipe_sha"], "frozen recipe")
        recipe = labels[name][544:816]
        base = int.from_bytes(recipe[2:18], "little")
        cols = fixture(r)
        check(base == sum((x.bit_count()*2>m) << j for j,x in enumerate(cols)), "orientation")
        x = [a^((1 << m)-1) if base >> j & 1 else a for j,a in enumerate(cols)]
        pairs = [(recipe[18+2*j],recipe[19+2*j]) for j in range(recipe[0])]
        yield name, r["band"], m, x, pairs, base, old[name,"setup"], old[name,"full"]


def annotate(cols, pairs):
    ids = list(cols)
    events = []
    for a, b in pairs:
        check(0 <= a < b < len(ids), "positive operands")
        event = ids[a] & ids[b]
        events.append(event)
        ids[a] ^= event
        ids[b] ^= event
        ids.append(event)
    return events, ids


def residues(planes, m):
    lo = hi = 0
    for v in planes:
        hi ^= lo & v
        lo ^= v
    return ((1 << m)-1) ^ (lo | hi), lo & ~hi, hi & ~lo, lo & hi


def per(t, z, expand=False):
    return 19*(t//4) + z*(t%4) - (2 if expand and z == 7 and t%4 == 3 else 0)


def price(z, expand=False):
    return [min((per(r+d,z,expand)-per(r,z,expand))*(12//d)
                for d in range(1,5)) for r in range(4)]


def weights(events, R, z, expand=False):
    p = price(z, expand)
    return [sum(y*(e&r).bit_count() for y,r in zip(p,R))-14*12 for e in events]


def capped(events, R, candidates, z):
    """Lower costs in twelfths. active[h] means at least h+1 optional uses."""
    active = [0]*4
    for i in candidates:
        v = events[i]
        for j in (3,2,1):
            active[j] |= active[j-1] & v
        active[0] |= v
    parts = []
    for j in range(4):
        cap = active[j] & ~(active[j+1] if j < 3 else 0)
        for r in range(4):
            a = min((per(r+h,z,True)-per(r,z,True))*(12//h) for h in range(1,j+2))
            if cap & R[r] and a:
                parts.append((cap & R[r], a))
    return {j:sum(a*(events[j]&v).bit_count() for v,a in parts)-14*12 for j in candidates}


def nonempty(events, keep):
    mask = 0
    for j in keep:
        mask |= events[j]
    return mask


def descendants(pairs):
    parents = [set() for _ in pairs]
    children = []
    for j, pair in enumerate(pairs):
        child = {j}
        for x in pair:
            if x >= 128:
                child.update(children[x-128])
        children.append(child)
        for i in child:
            parents[i].add(j)
    return parents, children


def altered(events, R, remove, z):
    score = -14*len(remove)
    a,b,c,d = R
    for j in remove:
        y = events[j]
        score += z*y.bit_count() + (19-4*z)*(d&y).bit_count()
        a,b,c,d = (a & ~y) | (d & y), (b & ~y) | (a & y), (c & ~y) | (b & y), (d & ~y) | (c & y)
    if z == 7:
        initial = nonempty(events, range(len(events)))
        remain = nonempty(events, set(range(len(events)))-remove)
        score += 2*((R[3]&initial).bit_count()-(d&remain).bit_count())
    return score, (a,b,c,d)


def best_subset(events, pairs, R, z, limit):
    parents, children = descendants(pairs)
    best, winner = 0, set()
    nodes = 0

    def branch(remove, candidates):
        """remove is closed upward. Its complement is feasible as it stands."""
        nonlocal best, winner, nodes
        nodes += 1
        if nodes > limit:
            raise RuntimeError("branch limit")
        score, current = altered(events,R,remove,z)
        if score < best:
            best, winner = score, remove
        while candidates:
            w = capped(events,current,candidates,z)
            n = -sum(x for x in w.values() if x < 0)
            slack = n + 12*(best-score)
            if slack < 12:
                return
            keep = {j for j,v in w.items() if v > slack-12}
            if not keep:
                break
            for j in keep:
                candidates -= children[j]
        if not candidates:
            return
        choice = min(candidates, key=lambda j: (w[j], -len(parents[j]), j))
        branch(remove | parents[choice], candidates-parents[choice])
        branch(remove, candidates-children[choice])

    branch(set(), set(range(len(events))))
    # Price removal of the last entry once, outside the linear bound.
    empty = set(range(len(events)))
    if empty:
        nothing = altered(events, R, empty, z)[0] - 21
        if nothing < best:
            best, winner = nothing, empty
    return best, winner, nodes


def subtotal(m, d, terms, R, z):
    r = sum(i*bits.bit_count() for i,bits in enumerate(R))
    check((terms-r) % 4 == 0, "residue masks")
    return (1586 if not d else 1607+14*d) + 13*m + 19*((terms-r)//4) + z*r


def prefix(cols, events, m, z):
    r, terms = residues(cols,m), sum(v.bit_count() for v in cols)
    low = r[1] | r[3]
    high = r[2] | r[3]
    best = cost = subtotal(m, 0, terms, r, z)
    seen = 0
    last = 0
    for j, v in enumerate(events):
        cost += 14 + 21*(j == 0)
        cost -= z*v.bit_count() + (19-4*z)*(v & ~(low|high)).bit_count()
        high ^= v & ~low
        low ^= v
        seen |= v
        last = cost - (2*(seen&low&high).bit_count() if z == 7 else 0)
        best = min(best, last)
    return best, last if events else cost


def unfold(ids, pairs, remove, m, z, cols):
    """Reconstruct the reduced code and verify each original column bit for bit."""
    live = list(ids)

    def expand(i, rows):
        a,b = pairs[i]
        check(not rows & (live[a] | live[b]), "overlap")
        live[128+i] ^= rows
        live[a] |= rows
        live[b] |= rows

    for i in sorted(remove, reverse=True):
        expand(i, live[128+i])
    for j, (a,b) in enumerate(pairs):
        if j not in remove:
            check(a-128 not in remove and b-128 not in remove, "dictionary closure")
    if z == 7:
        need = residues(live, m)[3]
        for i in range(len(pairs)-1,-1,-1):
            chosen = need & live[128+i]
            expand(i, chosen)
            need ^= chosen
    terms = sum(v.bit_count() for v in live)
    d = len(pairs)-len(remove)
    cost = subtotal(m,d,terms,residues(live,m),z)
    for j in range(len(pairs)-1,-1,-1):
        check(j not in remove or not live[128+j], "removed ID")
        expand(j, live[128+j])
    check(live[:128] == cols, "coefficient identity")
    return cost, terms


def left(d, terms, m):
    return ((17 + 2*d + 3) & ~3) + terms + m


def brute(rows, pairs, z):
    """Independent direct scorer for tiny cases. No bit-sliced residues."""
    uses = []
    for start in rows:
        x, taken = start, set()
        for j,(a,b) in enumerate(pairs):
            both = 1 << a | 1 << b
            if x & both == both:
                taken.add(j)
                x ^= both | (1 << (128+j))
        uses.append((start.bit_count(), taken))
    values = {}
    for mask in range(1 << len(pairs)):
        kept = {j for j in range(len(pairs)) if mask >> j & 1}
        if any(x >= 128 and x-128 not in kept for j in kept for x in pairs[j]):
            continue
        score = 14*len(kept) + 21*bool(kept)
        for w, taken in uses:
            s = w - len(taken & kept)
            score += min(per(t,z) for t in range(s,w+1))
        values[mask] = score
    return values


def small():
    for z in (5,6,7):
        print("slopes x12", z, price(z), "allow expansion", price(z,True))
        for t in range(129):
            for h in range(1,129-t):
                check(12*(per(t+h,z,True)-per(t,z,True)) >= h*price(z,True)[t%4], "slope")
                cheap = min(per(i,z) for i in range(t,t+h+1))
                check(per(t,z,True) == cheap, "one optional expansion")
    rng = Random(2026122804)
    examples = []
    for j in range(40):
        d = 1 + j%7
        rows = [rng.randrange(1 << 8) for _ in range(5+j%15)]
        # Disjoint pairs and longer sums, plus overlapping alternative pairs.
        pool = [(0,1),(2,3),(4,5),(128,129),(6,7),(3,6),(130,131)]
        examples.append((rows,pool[:d]))
    for z,u,v in ((6,1,10),(7,3,8)):
        rows = [15]*u + [51]*v + [60]*v + [192]*20
        pairs = [(0,1),(2,3),(6,7)]
        val = brute(rows,pairs,z)
        single, both = ((2,-1) if z == 6 else (1,-13))
        check(val[5] == val[6] == val[7]+single and val[4] == val[7]+both,
              "nonadditive deletion")
        examples.append((rows,pairs))
    for rows, pairs in examples:
        cols = [sum(((x >> i)&1) << h for h,x in enumerate(rows)) for i in range(128)]
        events, ids = annotate(cols,pairs)
        m = len(rows)
        R = residues(ids,m)
        for z in (5,6,7):
            vals = brute(rows,pairs,z)
            best, chosen, _ = best_subset(events,pairs,R,z,1000)
            maximum = (1 << len(pairs))-1
            mask = maximum ^ sum(1 << i for i in chosen)
            check(vals[maximum]+best == min(vals.values()) == vals[mask], "branch optimum")
            initial = 1586 + 13*m
            first,last = prefix(cols,events,m,z)
            check(last == initial+vals[maximum] and first ==
                  initial+min(vals[(1 << i)-1] for i in range(len(pairs)+1)), "prefix")
            cost,_ = unfold(ids,pairs,chosen,m,z,cols)
            check(cost == initial + min(vals.values()), "unfold")
    # A two-step extension where the highest immediate gain blocks a
    # better pair of choices. The first-use fee is 21 in both alternatives.
    rows = [15]*6 + [5]*3 + [10]*3 + [3]*4
    cols = [sum(((x >> i)&1) << h for h,x in enumerate(rows)) for i in range(128)]
    def improvement(book):
        _, out = annotate(cols,book)
        t = sum(v.bit_count() for v in out)
        return (sum(per(x.bit_count(),5) for x in rows) + 1586 + 13*len(rows)
                - subtotal(len(rows),len(book),t,residues(out,len(rows)),5))
    check(improvement([(0,1),(2,3)]) == 25 and
          improvement([(0,2),(1,3)]) == 35, "extension counterexample")
    print("verified tiny optimization problems", len(examples)*3)


def extension(ids, m, pairs, cols):
    """Append new sums to the original output, treating every old ID as an atom."""
    initial = len(pairs)
    used = list(ids)
    R = residues(used,m)
    lo, hi = R[1] | R[3], R[2] | R[3]
    old = subtotal(m,initial,sum(v.bit_count() for v in used),R,5)
    choices = []
    weights0 = []
    initial_zero = R[0]
    initial_count = 0
    for b,right in enumerate(used):
        if not right:
            continue
        for a in range(b):
            if not used[a]:
                continue
            initial_count += 1
            hits = (used[a] & right).bit_count()
            if hits >= 3:
                choices.append((a,b))
                weights0.append((5*hits-14, (used[a] & right & initial_zero).bit_count()))
    extra = []
    profiles = [(0,0)]
    gross = terms = tests = 0
    while choices and initial+len(extra) < 128:
        valid = []
        best = 0
        for a,b in choices:
            x = used[a] & used[b]
            tests += 1
            n = x.bit_count()
            if n < 3:
                continue
            valid.append((a,b))
            gain = 5*n - (x & ~(lo|hi)).bit_count() - 14
            if gain > best:
                best, option, rows = gain, (a,b), x
        if not best:
            break
        a,b = option
        used[a] ^= rows
        used[b] ^= rows
        new = len(used)
        choices = valid + [(i,new) for i,v in enumerate(used) if v & rows]
        used.append(rows)
        extra.append(option)
        hi ^= rows & ~lo
        lo ^= rows
        gross += best
        terms += rows.bit_count()
        profiles.append((gross-21*(initial == 0), terms))
    out = Counter(seed_tests=initial_count, scores=tests)
    for cap, tag in ((127,"small"),(128,"wide")):
        # Every accepted step has positive gross gain, so only compare the
        # longest prefix and no changes, including the first-use charge.
        take = min(len(extra), cap-initial)
        gain, reduction = profiles[take]
        if gain <= 0:
            take = gain = reduction = 0
        d = initial+take
        _, final = annotate(cols, pairs+extra[:take])
        total = sum(v.bit_count() for v in final)
        check(total+reduction == sum(v.bit_count() for v in ids), "appended uses")
        check(old-gain == subtotal(m,d,total,residues(final,m),5), "extra price")
        check(unfold(final, pairs+extra[:take], set(), m, 5, cols) == (old-gain,total),
              "extended coefficient vectors")
        room = cap-initial
        scale = max(1, min(room, 4))
        priced = sorted((max(0, scale*v-c) for v,c in weights0), reverse=True)
        bound = max(0, sum(priced[:room])//scale - 21*(initial==0))
        check(gain <= bound, "LCA bound")
        check(room != 1 or gain == bound, "one new pair is exact")
        out.update({tag:gain,tag+"_upper":bound,tag+"_new":take,tag+"_count":bool(take),
                    tag+"_drop":reduction,tag+"_left":left(d,total,m),tag+"_work":8*(129+d),
                    tag+"_256":d==128,tag+"_room":initial<cap})
    return out


def gather(m, x, pairs, base, setup, old, verbose):
    events, ids = annotate(x, pairs)
    R = residues(ids,m)
    terms = sum(v.bit_count() for v in ids)
    odd = (R[1] | R[3]).bit_count()
    d = len(pairs)
    check(all(e.bit_count() >= 11 for e in events), "observed support")
    check(int(old["insns"]) == (1586 if d == 0 else 1607+14*d)+13*m+6*terms-odd,
          "early trace")
    check(int(old["left_B"]) == 17+2*d+m+terms and int(old["work_B"]) == 8*(129+d), "sizes")
    expandable = R[3] & nonempty(events,range(d))
    singletons = (R[3] ^ expandable).bit_count()
    q = Counter(cases=1,m=m,d=d,terms=terms,setup=int(setup["insns"]),early=int(old["insns"]),
                oldleft=int(old["left_B"]),left=left(d,terms,m),work=8*(129+d),
                expanded=expandable.bit_count(), singles=singletons,
                zero2=singletons*(d<127 or not base), zero4=singletons,
                zero_extra=bool(singletons and base and d==127))
    q.update({"r"+str(j):v.bit_count() for j,v in enumerate(R)})
    for z in (5,6,7):
        raw = subtotal(m,d,terms,R,z)
        pre, all_used = prefix(x,events,m,z)
        check(all_used == raw - (2*q["expanded"] if z==7 else 0), "prefix all")
        lower = weights(events,R,z,True)
        budget = -sum(v for v in lower if v<0)
        best, gone, nodes = best_subset(events,pairs,R,z,10000)
        exact, new_terms = unfold(ids,pairs,gone,m,z,x)
        check(exact == all_used+best <= pre, "branch output")
        check(not d or subtotal(m,0,sum(v.bit_count() for v in x),residues(x,m),z) >= all_used,
              "empty dictionary improves")
        check(-12*best <= budget, "lower bound")
        tag = str(z)
        q.update({"raw"+tag:raw, "win"+tag:int(raw < q["early"]),
                  "tie"+tag:int(raw == q["early"]), "loss"+tag:int(raw > q["early"]),
                  "opt"+tag:exact, "pre"+tag:all_used-pre, "saved"+tag:-best,
                  "omit"+tag:len(gone), "changed"+tag:bool(gone),
                  "lower"+tag:budget, "cert"+tag:budget==0, "nodes"+tag:nodes,
                  "left"+tag:left(d-len(gone),new_terms,m), "work"+tag:8*(129+d-len(gone)),
                  "terms"+tag:new_terms})
        if verbose and best:
            print("    z", z, "prune saving", -best, "drop IDs", [128+i for i in sorted(gone)])
    additions = extension(ids, m, pairs, x)
    q.update(additions)
    if verbose:
        print("    append, 2048 B / 2056 B", additions["small"], additions["wide"])
    return q


def fixtures(verbose):
    groups = defaultdict(Counter)
    for key, band, m, x, pairs, base, setup, old in centers():
        if verbose:
            print(key)
        v = gather(m,x,pairs,base,setup,old,verbose)
        if verbose:
            print("    early, 5, 7", v["early"],v["raw5"],v["raw7"], "residues",
                  [v["r"+str(i)] for i in range(4)])
        group = "pieces" if band.startswith("piece") else band
        if group not in ("public","columns","pieces"):
            group = "held"
        groups[group].update(v)
        groups["all"].update(v)
    for group,v in groups.items():
        print(group,dict(v))
    v = groups["all"]
    check([v["saved"+str(z)] for z in (5,6,7)] == [0,3,294], "subset totals")
    check((v["small"], v["wide"]) == (3016,46637), "appended totals")
    check(v["early"] == 17666246 and v["m"] == 289924, "early baseline")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures",action="store_true",help="also read the 42 bias inputs")
    cli.add_argument("--verbose",action="store_true",help="per-input results with --fixtures")
    args = cli.parse_args()
    small()
    if args.fixtures:
        fixtures(args.verbose)
