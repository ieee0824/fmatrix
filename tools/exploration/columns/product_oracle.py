"""Brute-force two-block checks independent of any column order.

Every row consists of four positions so an unconstrained pair dictionary
must realize one of exactly three partitions. Count all dictionaries of
minimum cardinality without assuming any of the planted edges.
"""
from itertools import combinations, product


def check(n, edges, copies):
    # Each test instance has two blocks of s copies of an n-vertex H.
    width = copies * n
    pair = {edge: 1 << i for i, edge in enumerate(combinations(range(2 * width), 2))}
    blocks = [[(offset + a, offset + b) for offset in range(base, base + width, n)
               for a, b in edges] for base in (0, width)]
    planted = sum(pair[e] for block in blocks for e in block)
    clauses = []
    for (a, b), (c, d) in product(*blocks):
        clauses.append((pair[a, b] | pair[c, d],
                        pair[a, c] | pair[b, d],
                        pair[a, d] | pair[b, c]))

    seen = set()
    opt = planted.bit_count()
    solutions = set()

    def search(selected):
        nonlocal opt
        used = selected.bit_count()
        if used > opt or selected in seen:
            return
        seen.add(selected)
        branch = None
        bound = used
        touched = 0
        for clause in clauses:
            new = [option & ~selected for option in clause]
            if 0 in new:
                continue
            possible = new[0] | new[1] | new[2]
            if possible & touched == 0:
                touched |= possible
                bound += min(x.bit_count() for x in new)
                if bound > opt:
                    return
            if branch is None:
                branch = new
        if branch is None:
            if used < opt:
                solutions.clear()
                opt = used
            solutions.add(selected)
        else:
            for x in sorted(branch, key=int.bit_count):
                search(selected | x)

    search(0)
    if copies >= 2:
        assert solutions == {planted}, (n, edges, copies, opt, len(solutions))
    return len(clauses), opt, len(solutions)


if __name__ == '__main__':
    for name, n, edges, copies in [
        ('K2', 2, [(0, 1)], 1), ('K2', 2, [(0, 1)], 2),
        ('P3', 3, [(0, 1), (1, 2)], 2),
        ('K3', 3, list(combinations(range(3), 2)), 2),
        ('star', 4, [(0, 1), (0, 2), (0, 3)], 2),
        ('C4', 4, [(0, 1), (1, 2), (2, 3), (0, 3)], 2),
        ('K4', 4, list(combinations(range(4), 2)), 2)]:
        print(name, copies, check(n, edges, copies), flush=True)
