"""Multiple independent triple thresholds on a pair of finite-field coordinates."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations, product
from random import Random

from armprobe.report import require
from row_order import REPORT, output
from row_six_switches import proj


def layouts10():
    for shift in range(8):
        p,q = 8+shift%2,9-shift%2
        chosen = [(0,1,7),(0,1,3),(0,1,6),(0,1,4),(0,1,5),(0,2,4),(0,2,5),
                  (p,q,1),(0,1,q),(p,2,3),(0,2,q),(p,1,4),(p,2,5),(p,2,4),
                  (p,1,5) if shift<4 else (p,2,6)]
        def move(t):
            return tuple((j+shift)%8 if j<8 else j for j in t)
        yield tuple(map(move,((0,p),(1,2),(q,7),(3,6),(4,),(5,)))), list(map(move,chosen))


def pack(layouts):
    """Read (block offset, index in the ordered list of fifteen tests)."""
    patterns = (((0,7),(2,1),(4,5)),
                ((0,14),(1,9)),
                ((0,0),(2,8)),
                ((0,2),(2,10)),
                ((0,3),(1,11)),
                ((0,4),(1,12)),
                ((0,6),(2,13)))
    bins = []
    for t in range(8):
        for row in patterns:
            b = {}
            for offset,index in row:
                j = (t+offset)%8
                target = layouts[j][1][index]
                require(j not in b and all(set(target).isdisjoint(other) for other in b.values()),"overlap")
                b[j] = target
            bins.append(b)
    require(all(len(a.keys()&b.keys())<=2 for a,b in combinations(bins,2)),"three shared blocks")
    return bins


def linear(q,slope,x,y):
    return (x+slope*y)%q


def permute(q,pairs,mask):
    # Inputs of enabled tests are fixed points. Cycle every disabled
    # test through an unused symbol; at least one must be available.
    move = [u for u,i in pairs if not (mask>>i&1)]
    spare = next(v for v in range(q) if all(u!=v for u,i in pairs))
    p = list(range(q))
    cycle = move+[spare]
    for u,v in zip(cycle,cycle[1:]+cycle[:1],strict=True):
        p[u] = v
    return p


def prepare():
    n,q = 10,5
    layouts = list(layouts10())
    triples = tuple(combinations(range(n),3))
    bins = pack(layouts)
    free = 257-q*q*len(layouts)
    require(len(bins)<=free and q*len(layouts)+free<=256,"anchor budget")
    fixed = [[q*len(layouts)+i]*n for i in range(free)]
    blocks = []
    seen = []
    for h,(axes,tests) in enumerate(layouts):
        require(len(axes)==q+1 and all(1<=len(u)<=2 for u in axes),"duplicate count")
        require(sorted(sum(axes,()))==list(range(n)),"partition")
        assigned = [[] for _ in range(q-1)]
        for t in tests:
            a, = set(t).intersection(axes[0])
            b, = set(t).intersection(axes[1])
            c, = set(t)-{a,b}
            d, = (j for j,g in enumerate(axes[2:]) if c in g)
            i = triples.index(tuple(sorted(t)))
            seen.append(i)
            x,y = d,len(assigned[d])
            z = linear(q,d+1,x,y)
            assigned[d].append((z,i))
            row, = (r for r,values in enumerate(bins) if values.get(h)==t)
            for k,v in ((a,x),(b,y),(c,z)):
                fixed[row][k] = h*q+v
        for matches in assigned:
            require(len({u for u,i in matches})==len(matches)<q,"test cardinality")
            for state in range(1<<len(matches)):
                mask = sum(1<<i for j,(u,i) in enumerate(matches) if state>>j&1)
                p = permute(q,matches,mask)
                require(sorted(p)==list(range(q)),"not bijective")
                require(all((p[u]==u)==bool(mask>>i&1) for u,i in matches),"wrong fixed points")
        blocks.append((axes,assigned))
    require(sorted(seen)==list(range(len(triples))),"missing or duplicated test")
    fixed = list(map(tuple,fixed))
    for t in triples:
        require(len(set(proj(fixed,t)))==free,"anchors overlap")
    for h in range(len(blocks)):
        touched = Counter(tuple(j for j,v in enumerate(r) if v//q==h) for r in fixed)
        del touched[()]
        require(touched==Counter(tuple(sorted(t)) for t in layouts[h][1]),"anchor coverage")
    plane = [(x,y)+tuple(linear(q,s,x,y) for s in range(1,q)) for x,y in product(range(q),repeat=2)]
    for pair in combinations(range(q+1),2):
        require(len(set(proj(plane,pair)))==q*q,"directions are dependent")
    # Disjoint external labels can be renamed independently in each
    # column. Twenty unused anchor positions and the spare row remain.
    for j in range(n):
        unused = [r for r,row in enumerate(fixed) if row[j]>=q*len(layouts)]
        require(len(unused)==21,"unused anchor count")
        for i,r in enumerate(unused):
            row = list(fixed[r])
            row[j] = q*len(layouts)+i
            fixed[r] = tuple(row)
    return q,plane,fixed,blocks,Counter(map(len,bins))


def matrix(prepared,mask):
    q,plane,fixed,blocks,_ = prepared
    out = list(fixed)
    for h,(axes,assigned) in enumerate(blocks):
        p = [list(range(q))]*2+[permute(q,pairs,mask) for pairs in assigned]
        for values in plane:
            row = [None]*len(fixed[0])
            for group,sub,v in zip(axes,p,values,strict=True):
                for j in group:
                    row[j] = h*q+sub[v]
            out.append(tuple(row))
    return out


def query_certificate(n):
    """Compute the signed sum modulo p on fixed families, not all masks."""
    triples = list(combinations(range(n),3))
    p = 3 if n==9 else 5
    def translate(x,u,v):
        if n==9:
            return 3*((x//3+u)%3)+(x%3+v)%3
        return (x+u)%5 if x<5 else 5+(x-5+v)%5
    orbits = set()
    for t in triples:
        images = {sum(1<<translate(x,u,v) for x in t) for u,v in product(range(p),repeat=2)}
        orbits.add(tuple(sorted(images)))

    def succeeds(words):
        # 9 vertices require a perfect matching; 10 require two disjoint triples.
        for a,b in combinations(words,2):
            if not a&b and (n==10 or ((1<<n)-1-a-b) in words):
                return True
        return False

    # A fixed family can only fail if each orbit in it fails on its own.
    bad = [o for o in sorted(orbits) if not succeeds(o)]
    require(len(bad)==(0 if n==9 else 4),"unexpected orbits")
    signed = 0
    for mask in range(1<<len(bad)):
        chosen = {x for j,o in enumerate(bad) if mask>>j&1 for x in o}
        if not succeeds(chosen):
            signed += (-1)**len(chosen)
    require(signed%p==({9:1,10:4}[n]),"zero or unexpected leading coefficient")
    return len(orbits),len(bad),signed%p


def samples(prepared):
    pairs = list(combinations(range(10),2))
    triples = list(combinations(range(10),3))
    n = len(triples)
    rng = Random(202612280129)
    full = (1<<n)-1
    masks = [0,full]+[1<<i for i in range(n)]+[full^(1<<i) for i in range(n)]
    masks += [rng.getrandbits(n) for _ in range(64)]
    masks += [sum(1<<i for i in rng.sample(range(n),k)) for k in (2,3,4,5) for _ in range(32)]
    hist = None
    for mask in dict.fromkeys(masks):
        rows = matrix(prepared,mask)
        require(len(rows)==len(set(rows))==257 and all(set(col)==set(range(61)) for col in zip(*rows)),
                "rows or alphabet")
        actual = [Counter(proj(rows,t)) for t in pairs]
        if hist is None:
            hist = actual
        require(hist==actual and max(map(len,hist))<=249,"pair histogram")
        support = [len(set(proj(rows,t))) for t in triples]
        require(support==[257-(mask>>i&1) for i in range(n)],"bad triple")
        # Full four-column coverage is already implied by direction and
        # anchor checks. Exercise the extremes directly as well.
        if mask in (0,full):
            require(all(len(set(proj(rows,t)))==257 for t in combinations(range(10),4)),"four columns")
        enabled = [set(t) for t,q in zip(triples,support,strict=True) if q==256]
        four = any(a.isdisjoint(b) for a,b in combinations(enabled,2))
        body = bytes(v for row in rows for v in row)
        yield dict(mask=f"{mask:030x}",enabled=len(enabled),tables=4 if four else 5,
                   symbols=61,pair_min=min(map(len,hist)),pair_max=max(map(len,hist)),
                   sha256=sha256(body).hexdigest())


def run():
    for n in (9,10):
        print(n,"groups; orbits, failing orbits, signed residue",query_certificate(n))
    f = prepare()
    data = list(samples(f))
    print(len(data),"materialized inputs, anchors by test count",dict(f[-1]))
    return data


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    output(REPORT/"twins/ten.csv",run(),args.check)
