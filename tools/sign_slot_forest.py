"""Independent small checks for fixed-address sharing of complete sign tables.

A physical slot can occur once in any number of tables. Enumerate equality
patterns of slots, without a horizontal order or adjacency requirement.
"""
from collections import Counter
from functools import cache
from itertools import product
from math import comb, perm, prod

from sign_trifold_capacity import maximum, witnesses
from trit_signs import require


def layouts(lengths):
    # Canonically number slots in order of first occurrence.
    def visit(tables, used):
        if len(tables) == len(lengths):
            yield tables
            return
        n = lengths[len(tables)]

        def extend(row, limit):
            if len(row) == n:
                yield from visit(tables+(row,), limit)
            else:
                for v in range(limit+1):
                    if v not in row:
                        yield from extend(row+(v,), max(limit, v+1))
        yield from extend((), used)
    yield from visit((), 0)


def count_by_slots(lengths):
    # Match k distinct positions to previously existing addresses.
    counts = {0:1}
    for n in lengths:
        next_counts = Counter()
        for given, ways in counts.items():
            for k in range(min(n,given)+1):
                next_counts[given+n-k] += ways*comb(n,k)*perm(given,k)
        counts = next_counts
    return counts


def forest(tables):
    # Include the private slots as leaves. Test acyclicity via E=V-c.
    n = len(tables)
    unseen = set(range(n))
    parts = []
    while unseen:
        todo = [unseen.pop()]
        addresses = set()
        since = 0
        while todo:
            i = todo.pop()
            since += 1
            addresses.update(tables[i])
            found = {j for j in unseen if addresses.intersection(tables[j])}
            unseen -= found
            todo.extend(found)
        parts.append(since)
    vertices = n+len(set().union(*tables))
    edges = sum(map(len,tables))
    return edges == vertices-len(parts), any(v%2 for v in parts)


@cache
def shifts(groups, edges):
    answer = set()
    for free in product(range(4),repeat=groups-1):
        d = (*free, -sum(free))
        answer.add(tuple((d[i]-d[a])%4 for i,a in edges))
    return answer


def translated(tables):
    # Independent exact test over Z/4. Enumerate ALL zero-total shifts.
    # For each unit right input test equality at every reused address.
    # Solutions on the units extend linearly to arbitrary right inputs.
    first, equations = {}, []
    values = []
    for i,row in enumerate(tables):
        width = len(row).bit_length()-1
        require(1<<width == len(row), "complete sign table")
        for rank,slot in enumerate(row):
            a,b = first.setdefault(slot,(i,rank))
            if a != i:
                equations.append((i,rank,a,b))
        values.extend((i,bit) for bit in range(width))
    attainable = shifts(len(tables), tuple((i,a) for i,r,a,b in equations))
    for group,k in values:
        def coefficient(i,r):
            return 2*((r>>k)&1)-1 if i==group else 0
        target = tuple((coefficient(a,b)-coefficient(i,r))%4 for i,r,a,b in equations)
        if target not in attainable:
            return False
    return True


def accepted_counts(lengths):
    # Count via set partitions of the labelled tables. Within each
    # connected part sum Bacher's bipartite-tree formula over slot degrees.
    counts = Counter()

    def visit(rest, sizes, ways):
        if not rest:
            if any(n%2 for n in sizes):
                counts[sum(lengths)-len(lengths)+len(sizes)] += ways
            return
        first, *tail = rest
        for take in product((False,True),repeat=len(tail)):
            group = [first]+[v for v,use in zip(tail,take) if use]
            remaining = [v for v,use in zip(tail,take) if not use]
            n = len(group)
            b = sum(group)-n+1
            factor = 1 if n==1 else prod(group)*b**(n-2)
            visit(remaining, sizes+(n,), ways*factor)

    visit(lengths, (), 1)
    return counts


def audit(lengths):
    counts = Counter()
    valid = Counter()
    failures = Counter()
    for tables in layouts(lengths):
        n = len(set().union(*tables))
        counts[n] += 1
        acyclic, odd = forest(tables)
        possible = translated(tables)
        require(possible == (acyclic and odd), f"mismatch {tables}")
        if possible:
            valid[n] += 1
        else:
            failures["parity" if acyclic else "cycle"] += 1
    require(counts == count_by_slots(lengths), "enumeration")
    require(valid == accepted_counts(lengths), "tree count")
    require(min(valid) == sum(lengths)-len(lengths)+1+int(len(lengths)%2==0),
            "one sweep optimum")
    return (sum(counts.values()), sum(valid.values()), failures["cycle"],
            failures["parity"], min(valid))


if __name__=="__main__":
    require(maximum(504,"path")==126 and maximum(505,"path")==128, "capacity")
    require(witnesses(505,"path")=={((5,8,8),(32,48,48))}, "unique split")
    total = 0
    for lengths in ((2,),(2,2),(2,2,2),(2,2,2,2),(4,2),(4,4),(4,2,2),
                    (4,4,2),(4,2,2,2),(4,4,4),(2,2,2,2,2)):
        record = audit(lengths)
        print(lengths,*record)
        total += record[0]
    print("fixed-address layouts", total)
