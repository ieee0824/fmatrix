"""A lower bound from immutable projections and a solver for unambiguous blocks."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from functools import reduce
from itertools import combinations, combinations_with_replacement, product
from operator import and_, or_
from random import Random


def require(ok, reason):
    if not ok:
        raise AssertionError(reason)


@dataclass(frozen=True)
class Projection:
    lower: int
    tags: int
    blocks: int
    peak: int
    # count is for the lower bound only. None denotes an unresolved choice.
    status: str
    count: int | None
    prototypes: tuple = ()
    dictionary: frozenset = frozenset()


def prepare(classes, required):
    if not classes or any(not rows or min(rows)<0 for rows in classes):
        raise ValueError("nonempty classes of nonnegative masks required")
    common = [reduce(and_,rows) for rows in classes]
    if required is None:
        required = [0]*len(classes)
    if len(required)!=len(classes) or any(f<0 or f & ~a for f,a in zip(required,common)):
        raise ValueError("not a mandatory subset")
    universe = reduce(or_,(reduce(or_,rows) for rows in classes))
    mutable = reduce(or_,(a ^ f for a,f in zip(common,required)))
    immutable = universe ^ mutable
    by_tag = defaultdict(lambda:defaultdict(set))
    for i,(rows,a) in enumerate(zip(classes,common)):
        for x in rows:
            by_tag[(x ^ a) & immutable][i].add(x)
    return common,required,universe,immutable,by_tag


def lower_bound(classes, required=None):
    groups = prepare(classes,required)[-1]
    return sum(max(map(len,blocks.values())) for blocks in groups.values())


def graph(allowed, required, edges, universe):
    """Solve binary disjoint sums. Each component consumes one mask of choices."""
    n = len(allowed)
    links = [[] for _ in range(n)]
    for i,j,label in edges:
        links[i].append((j,label))
        links[j].append((i,label))
        # Where the label is zero, both endpoints must be zero.
        allowed[i] &= label
        allowed[j] &= label
    value = [None]*n
    dimension = 0
    for root in range(n):
        if value[root] is not None:
            continue
        value[root] = 0
        one,zero = 0,0
        component = [root]
        for i in component:
            delta = value[i]
            must,forbidden = required[i], universe ^ allowed[i]
            one |= (must & ~delta) | (forbidden & delta)
            zero |= (must & delta) | (forbidden & ~delta)
            if one & zero:
                return None
            for j,label in links[i]:
                y = delta ^ label
                if value[j] is None:
                    value[j] = y
                    component.append(j)
                elif value[j]!=y:
                    return None
        free = universe & ~(one | zero)
        dimension += free.bit_count()
        # Visit class vertices first. Put every optional component-wide 1
        # in the prototypes, leaving a canonical normalized dictionary.
        for i in component:
            value[i] ^= one | free
    return value,dimension


def solve(classes, required=None):
    """Attain the lower bound or distinguish a contradiction from ambiguity."""
    common,must,universe,immutable,groups = prepare(classes,required)
    widths = [max(map(len,blocks.values())) for blocks in groups.values()]
    g = len(classes)
    summary = sum(widths),len(groups),sum(map(len,groups.values())),max(widths)
    allowed,forced = common.copy(),list(must)
    edges = []
    shapes = []
    unresolved = False
    for j,(tag,blocks) in enumerate(groups.items(),g):
        anchor = max(blocks.values(),key=len)
        common_part = reduce(and_,anchor)
        shape = {x ^ common_part for x in anchor}
        shapes.append(shape)
        # The tag and every unselected immutable bit are prescribed.
        # A common dictionary bit cannot appear in its normalized shape.
        allowed.append((universe & ~reduce(or_,shape)) & (tag | ~immutable))
        forced.append(tag)
        for i,rows in blocks.items():
            mask = reduce(and_,rows)
            pattern = {x ^ mask for x in rows}
            votes = Counter()
            for d in shape:
                a = d & mask
                if not (a & must[i]) and (d ^ a) in pattern:
                    votes[a] += 1
            options = [a for a,hits in votes.items() if hits==len(rows)]
            if not options:
                return Projection(*summary,"shape",0)
            if len(options)>1:
                unresolved = True
                continue
            edges.append((i,j,mask ^ options[0]))
    assignment = graph(allowed,forced,edges,universe)
    if assignment is None:
        return Projection(*summary,"equations",0)
    if unresolved:
        return Projection(*summary,"ambiguous",None)
    value,dimension = assignment
    p = tuple(value[:g])
    d = frozenset(x | shift for shape,shift in zip(shapes,value[g:],strict=True) for x in shape)
    require(len(d)==summary[0],"dictionary width")
    for i,rows in enumerate(classes):
        require(must[i] & ~p[i]==0,"lost a required bit")
        for x in rows:
            require((x ^ p[i]) in d and p[i] & ~x==0,"inexact sum")
    return Projection(*summary,"exact",1 << dimension,p,d)


def direct(classes, required):
    # Independent reference: enumerate actual prototypes and count the
    # distinct integer differences, never computing the projected blocks.
    choices = []
    for rows,must in zip(classes,required,strict=True):
        common = reduce(and_,rows)
        free = common ^ must
        parts = []
        pick = free
        while True:
            parts.append({x-(pick|must) for x in rows})
            if not pick:
                break
            pick = (pick-1) & free
        choices.append(parts)
    return Counter(len(set().union(*v)) for v in product(*choices))


def check():
    stats = Counter()
    def visit(items):
        classes,must = zip(*items)
        expected = direct(classes,must)
        r = solve(classes,must)
        require(r.lower<=min(expected),("lower bound",items,r))
        if r.count is not None:
            require(r.count==expected[r.lower],("count",items,r,expected))
        else:
            require(r.status=="ambiguous","unexpected decline")
        if r.peak==1:
            require(r.count is not None,"unresolved singleton tag")
        if r.prototypes:
            seen = {x-p for rows,p in zip(classes,r.prototypes,strict=True) for x in rows}
            require(seen==r.dictionary and len(seen)==r.lower,"actual references")
        stats[r.status] += 1
        stats["single" if r.peak==1 else "multiple"] += 1

    options = [(rows,must) for n in range(1,5) for rows in combinations(range(4),n)
               for must in range(4) if all(not must & ~x for x in rows)]
    for items in combinations_with_replacement(options,4):
        visit(items)
    groups = [rows for n in range(1,4) for rows in combinations(range(8),n)]
    for x,y in product(groups,repeat=2):
        visit(((x,0),(y,0)))
    rng = Random(202612280612)
    for _ in range(2400):
        nbits = rng.randrange(2,8)
        items = []
        for _ in range(rng.randrange(2,6)):
            tag = rng.randrange(1<<nbits)
            rows = [tag|rng.randrange(1<<nbits) for _ in range(rng.randrange(1,8))]
            common = reduce(and_,rows)
            free = common & rng.randrange(1<<nbits)
            while free.bit_count()>2:
                free &= free-1
            items.append((rows,common ^ free))
        visit(items)
    for status in ("exact","equations","shape","ambiguous","single","multiple"):
        require(stats[status]>0,("untested branch",status))
    print("projection",stats["single"]+stats["multiple"],dict(stats))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    check()
