"""Check the small instances and boundary cases of the shared-origin lower bound.

The general proof in docs/ORIGIN_BOUND.md uses Frein, Leveque & Sebo.
This checker does not assume their theorem in the exact small search.
"""
from itertools import combinations, product


def check(ok):
    if not ok:
        raise ValueError("origin bound check failed")


def parts(x):
    while x:
        a = x & -x
        yield a
        x ^= a


def subsets(x):
    y = x
    while True:
        yield y
        if y == 0:
            break
        y = (y-1)&x


def origin(b,d):
    # Positive and negative coordinates of the physical vector in the
    # basis of signed leaves. Normal entries have no negative coordinate.
    return d & ~b, b & ~d


def crossings(n):
    # An initial entry and an ordinary support can share a word exactly
    # when every flipped leaf is absorbed by that initial support.
    for b,d in product(range(1<<n), repeat=2):
        p,m = origin(b,d)
        check(not p&m and bool(m)==bool(b&~d) and (not m)==(d&b==b))
        if not m:
            check(p|b==d and not p&b)


def solve_two(n,b):
    """Minimum physical slots for one initial entry and <=1 ordinary term."""
    labels = {}
    def bit(k):
        return 1<<labels.setdefault(k,len(labels))
    clauses = []
    for x in range(1<<n):
        candidates = []
        for d in subsets(x):
            candidate = bit(origin(b,d))
            if d!=x:
                candidate |= bit((x^d,0))
            candidates.append(candidate)
        clauses.append(tuple(set(candidates)))

    best = len(labels)
    def visit(used):
        nonlocal best
        cost = used.bit_count()
        if cost>=best:
            return
        options = []
        for rule in clauses:
            more = {p&~used for p in rule}
            if 0 in more:
                continue
            choices = [v for v in more if cost+v.bit_count()<best]
            if not choices:
                return
            options.append(choices)
        if not options:
            best = cost
            return
        # A disjoint set of candidate unions gives an admissible lower
        # bound even if a word can be used in both roles.
        options.sort(key=len)
        taken = 0
        for opts in options:
            union = 0
            for v in opts:
                union |= v
            if not union&taken:
                taken |= union
                cost += min(v.bit_count() for v in opts)
                if cost>=best:
                    return
        for v in sorted(options[0],key=lambda v:(v.bit_count(),v)):
            visit(used|v)
    visit(0)
    return best


def block_cases(q):
    """Exhaust the exceptional support and all possible other flips.

    In an equality family on n-1 points, every choice of one point per
    block needs q terms. Any candidate extra support T must be contained
    in every such choice omitting at least one other flipped point.
    """
    total = survivors = 0
    for triples in range(q):
        widths = [3]*triples+[2]*(q-triples)
        blocks = []
        start = 0
        for size in widths:
            blocks.append(((1<<size)-1)<<start)
            start += size
        universe = (1<<start)-1
        choices = [sum(a) for a in product(*(parts(b) for b in blocks))]
        for flips in range(1,universe+1):
            common = universe
            for y in choices:
                if flips&~y:
                    common &= y
            total += universe
            for extra in subsets(common):
                if extra==0:
                    continue
                survivors += 1
                check(flips.bit_count()==1 and extra.bit_count()==1 and flips|extra in blocks)
                y = next(y for y in choices if flips&~y)
                check(y&extra==extra)
                # The unique initial-only singleton p of y is missing
                # from every potential collection of ordinary terms.
                for p in parts(y):
                    normals = set(parts(y^p))
                    for mask in (0,*normals):
                        check((p&(y^mask))!=0 and p not in normals)
                    # j alone or j+x leaves all q groups nonempty.
                    check(sum(bool(h&(y|flips)) for h in blocks)==q)
                    check(sum(bool(h&((y|flips)^extra)) for h in blocks)==q)
    return total,survivors


def avoid(q):
    # q+1 nonempty supports on 2q points, at least q of size >=2:
    # test every multiset with one singleton and q pairs on 2q points.
    # Larger supports contain one of these subfamilies.
    from itertools import combinations_with_replacement
    points = tuple(1<<i for i in range(2*q))
    pairs = [x|y for x,y in combinations(points,2)]
    count = 0
    for single in points:
        for rest in combinations_with_replacement(pairs,q):
            sets = (single,*rest)
            a,b = next((i,j) for i,j in combinations(range(q+1),2) if sets[i]&sets[j])
            avoid = next(parts(sets[a]&sets[b]))
            for j,s in enumerate(sets):
                if j not in (a,b):
                    avoid |= next(parts(s))
            check(avoid.bit_count()<=q and all(s&avoid for s in sets))
            count += 1
    return count


def witness():
    widths = [2]+[3]*24+[2]*27
    check(sum(widths)==128 and len(widths)==52)
    check(2**widths[0]+sum(2**w-1 for w in widths[1:])==253)
    check(4*128-5*51==257)
    for idx,n in product(range(4),range(52)):
        b = (idx<<6)|n
        check(0<=b<=255 and b>>6==idx and b&63==n)
    for q in range(2,81):
        for n in range(2*q+1,3*q+1):
            f = 4*n-5*q
            check(f-3-4*(n-1-2*q)==3*q+1)
            check(4*(n-2)-5*(q-1)==f-3)
            check(2*q<=n-1<=3*q and n-2>2*(q-1))


if __name__=="__main__":
    crossings(8)
    for n in (4,5):
        # Up to coordinate permutation, B is determined by its size.
        minima = [solve_two(n,(1<<j)-1) for j in range(n+1)]
        print("q=2, n=",n,"minimum by number of flips",minima,flush=True)
        check(minima==[4*n-9]*(n+1))
    witness()
    print("avoidance multisets",sum(avoid(q) for q in (2,3,4)))
    print("block tests and exceptions",*(block_cases(q) for q in (2,3,4,5)))
