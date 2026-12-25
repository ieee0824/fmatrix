"""Check endpoint and path inequalities used by the simultaneous 9/8 bound."""
from collections import Counter
from dataclasses import dataclass
import heapq

from armprobe.report import require


@dataclass(frozen=True)
class Vertex:
    kind: str
    d: int
    other: int
    out: int
    inc: int

    def penalties(self):
        if self.kind == "interior":
            return None
        return max(0, self.other-self.d), max(0, self.d-self.other)


def single(d):
    return Vertex("single", d, d, 0, 0 if d == 1 else min(5, d+1))


def interior(d):
    return Vertex("interior", d, 0, 3 if d <= 5 else 1, 6)


def endpoints(a, b):
    if a == 1:
        out, inc = 3, 0
    elif a == 2:
        out, inc = (0, 3) if b <= 3 else (1, 5)
    else:
        out, inc = 1, 6
    return Vertex("head", a, b, out, inc), Vertex("tail", b, a, 3 if (a, b) == (2, 3) else 0, 6)


def possible(x, y):
    # Among positive integer savings at given sizes, use the smallest one.
    # Any larger saving further increases the gain from joining the Y paths.
    g = 2-x.d % 2
    delta = y.d-g
    if delta < max(1, abs(x.d-y.d)):
        return False
    a, b = x.penalties(), y.penalties()
    if a is None or b is None:
        return True
    if {x.kind, y.kind} == {"head", "tail"} and x.other == y.d and y.other == x.d:
        # The merge inequalities only apply to two distinct paths.
        return True
    return g <= a[0]+b[1] and x.d-delta <= b[0]+a[1]


def excess(a, b):
    # A lower bound on delta - 1 for two distinct sets of these sizes.
    return max(2*(a == b), abs(a-b))-1


def path_bounds(a, sizes):
    # All path lengths, including the direct arc. The extra cost at an
    # interior vertex covers its actual price and the long-row allowance.
    cost = {b: excess(a, b) for b in sizes if b > 1}
    heap = [(v, b) for b, v in cost.items()]
    heapq.heapify(heap)
    while heap:
        v, i = heapq.heappop(heap)
        if v != cost[i]:
            continue
        t = interior(i)
        extra = 9-t.inc-t.out-(i >= 16)
        require(extra >= 0, "negative step")
        for b in cost:
            new = v+extra+excess(i, b)
            if new < cost[b]:
                cost[b] = new
                heapq.heappush(heap, (new, b))
    return cost


def main():
    sizes = [*range(1, 19), 31, 127, 128, 255, 256, 257, 32768, 65535]
    vertices = []
    counts = Counter()
    for a in sizes:
        x = single(a)
        vertices.append(x)
        require(x.out+x.inc+(a >= 16) <= 3*(a > 1)+max(0, a-2), x)
        if a > 1:
            vertices.append(interior(a))
        costs = path_bounds(a, sizes)
        for b in costs:
            if b < a:
                continue
            x, y = endpoints(a, b)
            vertices.extend((x, y))
            require(x.out+x.inc+y.out+y.inc+(a >= 16)+(b >= 16)
                    <= 6+3*(1+(a > 1))+max(0, a-2)+costs[b], (a, b))
            counts["paths"] += 1
    for x in vertices:
        for y in vertices:
            counts["pairs"] += 1
            if possible(x, y):
                require(x.out+y.inc >= 6, (x, y))
                counts["covered"] += 1
    print(f"{len(sizes)} sizes", dict(counts))


if __name__ == "__main__":
    main()
