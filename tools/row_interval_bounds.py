"""Check cyclic frontiers, the discrete convexity argument and two menus of aligned lengths."""
from argparse import ArgumentParser
from collections import defaultdict

from armprobe.report import require
import row_intervals as ri
import row_match
from row_order import output


def linear(x, q):
    a, b, drops = ri.frontier(x, q)
    best = {len(a): sum(w for _, w in a)}
    for i, d in enumerate(drops, len(a)):
        best[i+1] = best[i]-d
    require(best[len(b)] == len(x) and all(d > 0 for d in drops), "frontier endpoint")
    best.update(dict.fromkeys(range(len(b)+1, len(x)+1), len(x)))
    return best


def circle(x, q, n):
    best = {}
    for j in range(len(x)):
        # Only the group containing the first occupied coordinate can wrap.
        if j and n+x[0]-x[j] >= q:
            continue
        shifted = x[j:]+[n+p for p in x[:j]]
        for k, length in linear(shifted, q).items():
            best[k] = min(best.get(k, n+1), length)
    require(all(best[k-1]+best[k+1] >= 2*best[k] for k in range(min(best)+1, len(x))), "cyclic convexity")
    return best


def brute(x, q, n, cyclic):
    answer = {}
    for mask in range(int(cyclic), 1 << (len(x)-int(not cyclic))):
        cuts = [j+1 for j in range(len(x)) if mask >> j & 1]
        if cyclic:
            y = x+[v+n for v in x]
            cuts.append(cuts[0]+len(x))
        else:
            y, cuts = x, [0]+cuts+[len(x)]
        spans = [y[j-1]-y[i]+1 for i, j in zip(cuts, cuts[1:])]
        k = len(spans)
        if max(spans) <= q:
            answer[k] = min(answer.get(k, n+1), sum(spans))
    return answer


def exhaustive():
    for n in range(1, 11):
        for q in range(1, n+1):
            for mask in range(1, 1 << n):
                x = [i for i in range(n) if mask >> i & 1]
                line, ring = linear(x, q), circle(x, q, n)
                require(line == brute(x, q, n, False) and ring == brute(x, q, n, True), "cut enumeration")
                require(min(line)-1 <= min(ring) <= min(line), "boundary savings")
                if not n % q:
                    fixed = ri.fixed(x, q, n)
                    covered = {i for start, w in fixed for i in range(start, start+w)}
                    require(set(x) <= covered <= set(range(n)) and len(covered) == q*len(fixed)
                            and len(fixed) == min(line), "fixed greedy")
                _, slots = min((2*k+8*v, v) for k, v in line.items())
                require(slots == len(x), "byte optimum")
            yield dict(n=n, q=q, masks=(1 << n)-1)


def menu(xs, tree):
    # Unit = one aligned quartet. Store only full subtrees or runs.
    occupied = {v//4 for v in xs}
    remaining, widths = set(occupied), []
    while remaining:
        i, w = min(remaining), 1
        if tree:
            while w < 4 and i % (2*w) == 0 and set(range(i+w, i+2*w)) <= remaining:
                w *= 2
        else:
            while w < 4 and i+w in remaining:
                w += 1
        remaining.difference_update(range(i, i+w))
        widths.append(w)
    for a, b in ((2, 32), (8, 30)):
        best = [0]*33
        for i in range(31, -1, -1):
            costs = [a+b*j+best[i+j] for j in (1, 2, 3, 4)
                     if i+j <= 32 and (not tree or j != 3 and i % j == 0)]
            if i not in occupied:
                costs.append(best[i+1])
            best[i] = min(costs)
        require(best[0] == sum(a+b*j for j in widths), "menu DP")
    return len(widths)


def schedule(r):
    m, last = int(r["m"]), int(r["last"])
    raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
    used = defaultdict(set)
    for row in ri.selected(raw, m):
        for d, x in row:
            if d < 57:
                used[d].add(x)
    k = length = exact = tree = all4 = 0
    for xs in used.values():
        x = sorted(xs)
        z = circle(x, 4, 128)
        k += min(z)
        length += z[min(z)]
        exact += min(i for i in z if z[i] == len(x))
        tree += menu(xs, True)
        all4 += menu(xs, False)
    fixed = 12*m+1+512*last
    p, u = int(r["part4"]), int(r["U"])
    require(k <= int(r["Kmin"]) and exact <= int(r["Kexact"]) and all4 <= tree <= p, "extra choice")
    return dict(case=r["case"], m=m, Kcircle=k, Lcircle=length, KexactCircle=exact,
                short4_B=r["short4_B"], cyclic_short_B=fixed+24+2*k+8*length,
                exact4_B=r["exact4_B"], cyclic_exact_B=fixed+24+2*exact+8*u,
                part4_B=r["part4_B"], aligned_tree=tree, aligned_all=all4,
                tree_B=fixed+32*p+2*tree+18, all_B=fixed+32*p+2*all4+24)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    small = list(exhaustive())
    output(ri.ROOT/"exhaustive.csv", small, args.check)
    print(sum(r["masks"] for r in small), "nonempty linear and cyclic inputs")
    ri.records(True)
    rows = [schedule(r) for r in ri.ledger().values()]
    output(ri.ROOT/"menus.csv", rows, args.check)
    print("Cases", len(rows), "smaller, larger")
    for a, b in (("cyclic_short", "short4"), ("cyclic_exact", "exact4"), ("tree", "part4"), ("all", "part4")):
        diff = [int(r[a+"_B"])-int(r[b+"_B"]) for r in rows]
        print(a, b, sum(t < 0 for t in diff), sum(t > 0 for t in diff))
