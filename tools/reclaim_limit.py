"""2 KiB terminal and scheduling checks for nonrecursive positive sums."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import combinations
from csv import DictReader
from pair_ceiling import SAVED, BITS, cases, decode, bits, Matching
from pairs512_review import prefix_plan, best_subset, live_slots, lay_out, p4


def assignment(occ, edges):
    left = occ.copy()
    masks = []
    for a, b in edges:
        both = left[a]&left[b]
        masks.append(both)
        left[a] ^= both
        left[b] ^= both
    return left, masks


def constraints(occ, edges):
    adj = [[] for _ in occ]
    for j, (x, y) in enumerate(edges):
        adj[x].append((j, y))
        adj[y].append((j, x))
    fixed, maybe, need = set(), set(), defaultdict(set)
    for i, x in enumerate(occ):
        if not x:
            continue
        union = shared = 0
        for j, u in adj[i]:
            shared |= union&occ[u]
            union |= occ[u]
        if x&~union:
            fixed.add(i)
        else:
            maybe.add(i)
            for j, u in adj[i]:
                if x&occ[u]&~shared:
                    need[i].add(j)
    return fixed, maybe, need

def forced_bound(occ, edges, weights, limit=255):
    # Include only endpoints which must appear in the product if this edge is dropped.
    fixed, maybe, need = constraints(occ, edges)
    live = fixed|{999}
    fake = [(u if j in need[u] else 999, v if j in need[v] else 999) for j, (u, v) in enumerate(edges)]
    # sentinel consumes one extra permanent position
    omitted = best_subset(fake, weights, live, limit+1)
    return sum(w for i, w in enumerate(weights) if not omitted>>i&1), omitted


def isolated(occ, edges):
    seen = [0]*len(occ)
    conflict = [0]*len(occ)
    for u, v in edges:
        conflict[u]|=seen[u]&occ[v]
        conflict[v]|=seen[v]&occ[u]
        seen[u]|=occ[v]
        seen[v]|=occ[u]
    return [(occ[u]&occ[v]&~(conflict[u]|conflict[v])).bit_count() for u, v in edges]

def bound_small(occ, edges, budget, feasible):
    """Tighten top-h sum by splitting on incompatible uses of high edges."""
    if not budget or not edges:
        return 0, 0
    masks = [occ[a]&occ[b] for a, b in edges]
    ranked = sorted(range(len(edges)), key=lambda i:-masks[i].bit_count())
    memo = {}
    def visit(excluded):
        if excluded in memo:
            return memo[excluded]
        choice = [i for i in ranked if i not in excluded][:budget]
        raw = sum(masks[i].bit_count() for i in choice)
        if raw<=feasible or len(memo)>1000:
            return raw
        conflict = []
        for a, b in combinations(choice, 2):
            if edges[a][0] in edges[b] or edges[a][1] in edges[b]:
                overlap = (masks[a]&masks[b]).bit_count()
                if overlap:
                    conflict.append((overlap, a, b))
        if not conflict:
            return raw
        forced = set()
        penalty = 0
        for loss, a, b in sorted(conflict, reverse=True):
            if a in forced or b in forced:
                continue
            forced.update((a, b))
            penalty += loss
            if raw-penalty<=feasible:
                break
        if raw-penalty>feasible:
            forced = {i for _, a, b in conflict for i in (a, b)}
            exact = Matching(occ, [edges[i] for i in forced]).maximum
            penalty = sum(masks[i].bit_count() for i in forced)-exact
        best = max([raw-penalty]+[visit(excluded|{i}) for i in sorted(forced)])
        memo[excluded] = best
        return best
    answer = visit(frozenset())
    return answer, len(memo)


def original_plan(occ, edges):
    old, used = assignment(occ, edges)
    live = {i for i, v in enumerate(old) if v}
    weights = [v.bit_count() for v in used]
    prefix = prefix_plan(edges, weights, live)[0]
    omitted = best_subset(edges, weights, live)
    kept = [e for j, e in enumerate(edges) if not (omitted>>j)&1]
    missing = [e for j, e in enumerate(edges) if (omitted>>j)&1]
    left, masks = assignment(occ, kept)
    # Dropping a label may normally change which rows use subsequent labels.
    assert masks==[v for i, v in enumerate(used) if not (omitted>>i)&1]
    gain = sum(v.bit_count() for v in masks)
    return kept, missing, sum(weights[:prefix]), gain


def static(occ, edges):
    retained, omitted, prefix, old = original_plan(occ, edges)
    summary = Counter(prefix=prefix, old=old)
    solve = Matching(occ, retained)
    if solve.maximum>old:
        value, order = solve.sequence()
        assert value==solve.maximum
        retained = [retained[j] for j in order]
    left, used = assignment(occ, retained)
    gain = sum(v.bit_count() for v in used)
    assert gain==solve.maximum and all(v.bit_count()>=11 for v in used)
    live = {i for i, v in enumerate(left) if v}
    physical = [(x+1, y+1) for x, y in retained]
    surviving = {i+1 for i in live}
    peak, order = live_slots(physical, surviving)
    assert peak<=255
    destinations = lay_out(physical, surviving, order, 255)
    assert not set(destinations)&surviving
    free = 255-sum(bool(v) for v in occ)
    fixed, maybe, need = constraints(occ, edges)
    if not omitted:
        bound = solve.maximum
    elif not maybe:
        bound, branches = bound_small(occ, edges, free, gain)
        summary.update(branches=branches)
    else:
        weights = [(occ[u]&occ[v]).bit_count() for u, v in edges]
        upper = forced_bound(occ, edges, weights)[0]
        isolated_counts = isolated(occ, edges)
        alt = Matching(occ, edges).maximum-sum(isolated_counts)+forced_bound(occ, edges, isolated_counts)[0]
        bound = min(upper, alt)
    assert gain<=bound
    blocked = False
    if not free:
        blocked = not any(not (x & ~y) or not (y & ~x) for x, y in combinations(occ, 2))
    summary.update(gain=gain, upper=bound, tight=int(gain==bound), blocked=int(blocked))
    program = [(physical[i], destinations[i], used[i]) for i in order]
    return summary, left, used, omitted, program


def row_masks(planes, allrows):
    # Bit-slice the count of selected IDs, treating rows as lanes.
    counts = []
    for mask in planes:
        idx = 0
        while mask:
            if idx==len(counts):
                counts.append(0)
            mask, counts[idx] = mask&counts[idx], mask^counts[idx]
            idx += 1
    classes = {0:allrows}
    for j, mask in enumerate(counts):
        next_classes = {}
        for length, a in classes.items():
            if a&mask:
                next_classes[length+(1<<j)] = a&mask
            if a&~mask:
                next_classes[length] = a&~mask
        classes = next_classes
    return classes


def greedy_groups(allrows, targets):
    states = {}
    remaining = allrows
    while remaining:
        match = remaining
        state = 0
        for j, (u, v) in enumerate(targets):
            must = match&u
            use = must & v
            if 2*use.bit_count()>must.bit_count():
                state |= 1<<j
                match ^= must^use
            else:
                match ^= use
        assert match and state not in states
        states[state] = match
        remaining ^= match
    return states


def ungray(z):
    rank = z
    while z:
        z >>= 1
        rank ^= z
    return rank


def route(states):
    return sorted(states, key=ungray)


def complete(states, targets):
    """Optimal flips for a given order and row-to-phase allocation, ending at zero."""
    prev = flags = 0
    path = []
    for code in route(states):
        rows = states[code]
        forced_one = forced_zero = 0
        for j, (u, v) in enumerate(targets):
            if rows&u&v:
                forced_one |= 1 << j
            if rows&u&~v:
                forced_zero |= 1 << j
        assert not forced_one&forced_zero
        flags = (prev&~forced_zero)|forced_one
        path.append((flags, rows))
        prev = flags
    if flags:
        path.append((0, 0))
    return path


def score(classes, path, local=False):
    """Model only. Width blocks of at most 256. Include every phase entry."""
    dynamic = len(path)>1
    if local:
        work = 4+13*len(path)*dynamic
        size = 1+(2+2*len(path))*dynamic
    else:
        work = 13*len(path)
        size = 2+2*len(path)
    prev = flips = total_groups = total_rows = 0
    for code, assigned in path:
        flips += (code^prev).bit_count()
        prev = code
        num = 0
        for t, active in classes.items():
            count = (active&assigned).bit_count()
            if not count:
                continue
            blocks = (count+255)//256
            num += blocks
            total_rows += count
            work += blocks*(13+2*(t==0)-(t in (1, 2, 3)))
            work += count*(10-5*(t==0)+4*t+(t+3)//4+(t==2 or (not local and t==3)))
            if local:
                size += 2*blocks+count*((t if t<3 else 4*((t+3)//4))+(t!=3))
            else:
                size += 2*blocks+count*(2+(2 if t in (1, 2) else 4*((t+3)//4)))
        assert 0<=num<=255 and (num or not assigned)
        total_groups += num
    assert prev==0 and total_rows==sum(x.bit_count() for x in classes.values())
    return dict(flips=flips, stages=len(path), groups=total_groups, work=work, size=size+4*flips)


def phase_plan(left, used, omitted, m, local=False, star=False):
    assert 0<m<=(256 if local else 32640)
    available = []
    for u, v in omitted:
        rows = (left[u]&left[v]).bit_count()
        if rows>=11:
            if left[u].bit_count()>left[v].bit_count():
                u, v = v, u
            available.append((-rows, u, v))
    chosen = []
    # Only one mutable slot per source. Donors are stable and can be shared.
    donors, mutable = set(), set()
    available_rows = left.copy()
    targets = []
    for _, u, v in sorted(available):
        if u in mutable or v in mutable:
            continue
        if u in donors:
            u, v = v, u
        if u in donors or (not star and v in donors):
            continue
        both = left[u]&available_rows[v]
        if both.bit_count()<11:
            continue
        mutable.add(u)
        donors.add(v)
        chosen.append((u, v))
        targets.append((left[u], both))
        available_rows[v] ^= both
        if len(chosen)==64:
            break
    allrows = (1 << m)-1
    classes = row_masks(left+used, allrows)
    static_path = [(0, allrows)]
    trials = [(dict(k=0, gain=0, **score(classes, static_path, local)), [], static_path)]
    gain = 0
    for k, (u, v) in enumerate(chosen, 1):
        both = targets[k-1][1]
        gain += both.bit_count()
        new = Counter()
        for width, active in classes.items():
            if active&both:
                assert width>=2
                new[width-1] |= active&both
            if active&~both:
                new[width] |= active&~both
        classes = new
        if k not in ((1 if local else 0), 2, 4, 6, 8, 10, 12, 16, 20, 24, 28, 32, 40, 48, 64, len(chosen)):
            continue
        states = greedy_groups(allrows, targets[:k])
        path = complete(states, targets[:k])
        trials.append((dict(k=k, gain=gain, **score(classes, path, local)), chosen[:k], path))
    return trials


def verify(occ, left, used, program, trial, m):
    """Symbolically execute physical slot writes. Compare old-ID coverage on every row."""
    stats, chosen, path = trial
    assert 0<m<=32640 and stats["k"]==len(chosen)
    slots = [0]+[1<<i for i in range(len(occ))]
    selectors = [0]+list(left)
    for (a, b), z, rows in program:
        assert slots[a]==1<<(a-1) and slots[b]==1<<(b-1)
        assert not selectors[z]
        slots[z] = slots[a] | slots[b]
        selectors[z] = rows
    for x, y in chosen:
        assert slots[x+1]==1<<x and slots[y+1]==1<<y
        selectors[y+1] &= ~left[x]
    init = slots.copy()
    visited = previous = 0
    covered = [0]*len(occ)
    for code, rows in path:
        assert not rows&visited
        visited |= rows
        for j in bits(previous^code):
            x, y = chosen[j]
            assert slots[y+1]==1<<y
            if code>>j & 1:
                assert slots[x+1]==1<<x
                slots[x+1] += slots[y+1]
            else:
                assert slots[x+1]==(1<<x)|(1<<y)
                slots[x+1] -= slots[y+1]
        previous = code
        for physical, assigned in enumerate(selectors):
            hit = rows & assigned
            if hit:
                for i in bits(slots[physical]):
                    assert not (covered[i]&hit)
                    covered[i] |= hit
    assert previous==0 and init==slots and covered==occ
    assert visited==(1<<m)-1
    assert sum(mask.bit_count() for mask in selectors)==(
        sum(mask.bit_count() for mask in left+used)-stats["gain"])


def choose(trials, price):
    return min(trials, key=lambda trial:trial[0]["work"]+price*trial[0]["flips"])


def local_plans(occ, left, used, omitted, program, m, price=16):
    """Choose the pairs, orientations and schedule afresh per 256-row tile."""
    saved = Counter(work=9)
    mix = Counter(work=9)
    widths = [0]*m
    for t, x in row_masks(left+used, (1<<m)-1).items():
        for i in bits(x):
            widths[i] = t
    for start in range(0, m, 256):
        n = min(256, m-start)
        mask = (1<<n)-1
        def cut(x):
            return (x>>start)&mask
        l, u = list(map(cut, left)), list(map(cut, used))
        trials = phase_plan(l, u, omitted, n, True)
        saved.update(trials[0][0])
        selected = choose(trials, price)
        mix.update(selected[0])
        if selected[0]["k"]:
            sub = [(e, z, cut(x)) for e, z, x in program]
            verify(list(map(cut, occ)), l, u, sub, selected, n)
            mix.update(tiles_on=1)
    assert (saved["work"], saved["size"])==p4(widths)
    # Dispatch on a zero group count in each tile iff this scanner is used.
    overhead = 2*((m+255)//256)
    if mix["work"]+price*mix["flips"]+overhead>=saved["work"]:
        return saved, saved
    mix.update(work=overhead)
    return saved, mix


def row_minima(occ, edges, m):
    solve = Matching(occ, edges)
    active = [0]*len(occ)
    for x, y in edges:
        both = occ[x]&occ[y]
        active[x] |= both
        active[y] |= both
    rows = [0]*m
    for i, mask in enumerate(active):
        bit = 1<<i
        for j, b in enumerate(mask.to_bytes((m+7)//8, 'little')):
            for k in BITS[b]:
                rows[j*8+k] |= bit
    cuts = {x:sum(solve.match(c) for c in solve.components(x)) for x in set(rows)}
    widths = [0]*m
    for t, v in row_masks(occ, (1<<m)-1).items():
        for i in bits(v):
            widths[i] = t-cuts[rows[i]]
    assert sum(widths)==sum(v.bit_count() for v in occ)-solve.maximum
    return widths


def lower(occ, edges, m):
    """4-ID decoder lower bound. Includes only c per distinct additional label."""
    classes = Counter(row_minima(occ, edges, m))
    body = sum((10-5*(t==0)+4*t+(t+3)//4+(t==2))*n for t, n in classes.items())
    groups = sum(12*(n//256)+min(12, 2*(n%256)) for n in classes.values())
    raw = body+groups+9
    losses = isolated(occ, edges)
    return {c:raw+sum(min(c, i) for i in losses) for c in (0, 1, 2, 16)}


def sweep(left, used, trial, m, tiled):
    """Sum of rank differences between row 2j and row 2j+1, no cache model."""
    _, chosen, path = trial
    rem = left.copy()
    for u, v in chosen:
        rem[v] &= ~left[u]
    classes = row_masks(rem+used, (1<<m)-1)
    if tiled:
        assert not chosen
        path = [(0, ((1<<min(m-i, 256))-1)<<i) for i in range(0, m, 256)]
    rank = [0]*m
    n = 0
    for _, rows in path:
        for t in sorted(classes):
            for i in bits(rows&classes[t]):
                rank[i] = n
                n += 1
    assert n==m
    return sum(abs(rank[i]-rank[i+1]) for i in range(0, m-1, 2))


def checks():
    # A changed assignment can revive a previously blocked use.
    left, used = assignment([1, 3, 3], [(0, 1), (1, 2)])
    assert used==[1, 2] and assignment([1, 3, 3], [(1, 2)])[1]==[3]
    # The majority rule can form three groups although two suffice.
    targets = [(3, 2), (7, 1)]
    assert len(greedy_groups(31, targets))==3
    alternate = complete({2:1, 1:30}, targets)
    assert len(alternate)==3 and alternate[-1]==(0, 0)  # includes restoration
    # All 128 nonempty-row families on three labels, all eight edge subsets.
    # Check the optimistic terminal and isolated-edge bounds against every order.
    from itertools import permutations
    count = 0
    for family in range(128):
        occ = [sum(1<<r for r in bits(family) if (r+1)>>u&1) for u in range(3)]
        pairs = list(combinations(range(3), 2))
        for mask in range(8):
            edges = [pairs[j] for j in bits(mask)]
            weights = [(occ[u]&occ[v]).bit_count() for u, v in edges]
            losses = isolated(occ, edges)
            upper = forced_bound(occ, edges, weights, 3)[0]
            nu = Matching(occ, edges).maximum
            alt = nu-sum(losses)+forced_bound(occ, edges, losses, 3)[0]
            opt = 0
            for k in range(len(edges)+1):
                for seq in permutations(edges, k):
                    left, used = assignment(occ, seq)
                    if k+sum(bool(m) for m in left)<=3:
                        opt = max(opt, sum(x.bit_count() for x in used))
            assert opt<=min(upper, alt)
            count += 1
    print("checked", count, "small terminal bounds and two counterexamples")


def fixtures(verbose=False):
    margins = defaultdict(list)
    plans = defaultdict(dict)
    with (SAVED/"plans.csv").open() as stream:
        for p in DictReader(stream):
            plans[p["case"]][p["method"]] = p
    totals = defaultdict(Counter)
    if verbose:
        print('source original new upper k add stages flips save16 save8',
              'four half top save8ref st8 dy8 st16 dy16')
    for row, label in cases():
        occ, edges, all_gain, _, _ = decode(row, label)
        if not edges:
            continue
        m = int(row["m"])
        z, left, used, omitted, program = static(occ, edges)
        trials = phase_plan(left, used, omitted, m)
        base = trials[0][0]
        selected = choose(trials, 16)
        verify(occ, left, used, program, selected, m)
        best = selected[0]
        stars = phase_plan(left, used, omitted, m, star=True)
        st = choose(stars, 16)
        verify(occ, left, used, program, st, m)
        star_gain = best["work"]+16*best["flips"]-st[0]["work"]-16*st[0]["flips"]
        z.update(star=max(0, star_gain), star_on=int(star_gain>0), star_loss=max(0,-star_gain))

        narrow, tile = local_plans(occ, left, used, omitted, program, m)
        z.update(cases=1, all_gain=all_gain, cut=best["gain"], update=best["flips"],
                 n_on=int(best["k"]>0), stages=best["stages"], groups=best["groups"],
                 n8=int(bool(tile["k"])), update8=tile["flips"], cut8=tile["gain"],
                 tiles_on=tile["tiles_on"], m=m)
        for price in (16, 32, 64):
            choice = choose(trials, price)[0]
            z["save"+str(price)] = base["work"]-choice["work"]-price*choice["flips"]
        z["fixed32"] = base["work"]-best["work"]-32*best["flips"]
        z["fixed64"] = base["work"]-best["work"]-64*best["flips"]
        z["save8"] = narrow["work"]-tile["work"]-16*tile["flips"]
        # Compare against saved scan counts. Common base cost is omitted.
        source = row["source"]
        ref = plans[row["case"]]
        for method in ("four", "half", "top", "triple", "save8"):
            data = ref[method]
            h = int(data["pairs"])-127
            assert h==(0 if method=="four" else len(edges))
            key = "ref_"+method
            z[key] = int(data["scan"])+14*h+(method=="triple")
            z[key+"_B"] = int(data["left_B"])
        floors = lower(occ, edges, m)
        for c, bound in floors.items():
            diff = bound-z["ref_half"]
            margins[c].append((diff, source))
            z["above_"+str(c)] = int(diff>0)
            z["floor_"+str(c)] = bound
        assert floors[0]>int(ref["half"]["scan"]) and floors[2]>z["ref_half"]
        z["reclaimed"] = len(program)
        for name, c in (("st8", narrow), ("dy8", tile), ("st16", base), ("dy16", best)):
            z[name] = c["work"]+16*(len(program)+c["flips"])
            z[name+"_B"] = c["size"]+272+4*len(program)
            for rival in ("four", "half", "top", "triple", "save8"):
                z[name+"_vs_"+rival] = int(z[name]<z["ref_"+rival])
        z["best2"] = min(z[k] for k in ("dy8", "dy16", "ref_four"))
        z["best4"] = min(z["ref_"+k] for k in ("half", "top", "triple", "save8"))
        z["dy16_vs_best4"] = int(z["dy16"]<z["best4"])
        z["dy16_vs_st8"] = int(z["dy16"]<z["st8"])
        z["dy16_vs_dy8"] = int(z["dy16"]<z["dy8"])
        z["dy0_vs_half"] = int(z["dy16"]-16*best["flips"]<z["ref_half"])
        if verbose and source in ("held-cloud-509", "held-cloud-12289", "held-iid-12289",
                                  "corpus-uci-mushroom", "corpus-mnist-2"):
            spread = [sweep(left, used, trial, m, local) for trial, local in
                      ((trials[0], True), (trials[0], False), (selected, False))]
            print("detail", source, "gaps", spread, "static count", len(program), "local",
                  tile["tiles_on"], tile["gain"], tile["flips"], "bytes",
                  *[z[k+"_B"] for k in ("ref_four", "ref_half", "st8", "dy8", "st16", "dy16")],
                  "max k case", trials[-1][0])
        band = row["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band not in ("public", "columns"):
            band = "other"
        if verbose:
            print(source, *[z[k] for k in ("old", "gain", "upper")], best["k"], best["gain"],
                  best["stages"], best["flips"], z["save16"], z["save8"],
                  *[z[k] for k in ("ref_four", "ref_half", "ref_top", "ref_save8",
                                   "st8", "dy8", "st16", "dy16")], flush=True)
        totals[band].update(z)
        totals["all"].update(z)
    for band, t in totals.items():
        print(band, dict(t))
    for price, bounds in margins.items():
        print("min excess over half", price, min(bounds))
    all_cases = totals["all"]
    assert (all_cases["cases"], all_cases["gain"], all_cases["upper"])==(35, 123723, 125288)
    assert (all_cases["save16"], all_cases["save8"])==(514906, 82688)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="read the saved 42 inputs")
    parser.add_argument("--verbose", action="store_true", help="also print per-input results")
    args = parser.parse_args()
    checks()
    if args.fixtures:
        fixtures(args.verbose)
