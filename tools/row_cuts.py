"""Cut candidates for the optional free-order search. No timings or claims use LP values."""
from collections import defaultdict, deque

EPS = 1e-6


def pairs(x, arcs):
    out = defaultdict(float)
    for value, (u, v, _) in zip(x, arcs, strict=True):
        if value > EPS:
            out[min(u, v), max(u, v)] += value
    return out


def clusters(n, costs):
    """All merge nodes of a maximum spanning forest, strongest edges first."""
    components = [{i} for i in range(n)]
    label = list(range(n))
    for (i, j), value in sorted(costs.items(), key=lambda t: -t[1]):
        if value < EPS:
            break
        a, b = label[i], label[j]
        if a == b:
            continue
        if len(components[a]) < len(components[b]):
            a, b = b, a
        for t in components[b]:
            label[t] = a
        components[a].update(components[b])
        components[b].clear()
        yield tuple(sorted(components[a]))


def quick(n, weights):
    # For each interior set S of a path cover, x(E[S]) <= |S|-1.
    adj = [[] for _ in range(n)]
    for (u, v), val in weights.items():
        adj[u].append((v, val))
        if val > 1 + EPS:
            yield (u, v)
    for nodes in clusters(n, weights):
        if len(nodes) < 3:
            continue
        members = set(nodes)
        if sum(w for u in nodes for v, w in adj[u] if v in members) > len(nodes)-1 + EPS:
            yield nodes


def mincut_sets(n, weights, limit):
    """Undirected cuts to vertex n below a threshold, with an early exit at the limit."""
    adj = [[] for _ in range(n+1)]
    dest, initial = [], []
    for (i, j), value in weights.items():
        if value > EPS:
            adj[i].append(len(dest))
            dest.append(j)
            adj[j].append(len(dest))
            dest.append(i)
            initial.extend([value, value])
    for source in range(n):
        cap = initial.copy()
        flow = 0.
        while flow < limit - EPS:
            # Only a few augmentations are needed on half-integral covers.
            parent = [-1]*(n+1)
            parent[source] = -2
            queue = deque([source])
            while queue and parent[n] < 0:
                i = queue.popleft()
                for e in adj[i]:
                    j = dest[e]
                    if cap[e] > EPS and parent[j] == -1:
                        parent[j] = e
                        queue.append(j)
            if parent[n] < 0:
                yield tuple(j for j in range(n) if parent[j] != -1)
                break
            add = limit - flow
            j = n
            while j != source:
                edge = parent[j]
                add = min(add, cap[edge])
                j = dest[edge ^ 1]
            flow += add
            j = n
            while j != source:
                edge = parent[j]
                cap[edge] -= add
                cap[edge ^ 1] += add
                j = dest[edge ^ 1]


def fractional(n, weights):
    # Add 2 - degree at each vertex as a link to a dummy sink. Then
    # capacity(S) = 2|S| - 2 x(E[S]), so a cut <2 violates the path constraint.
    # An edge of weight one can be contracted. Extending a violating
    # subset across that edge adds at least one unit of internal weight.
    parent = list(range(n))

    def find(i):
        while parent[i] != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i

    for (i, j), v in weights.items():
        if v >= 1.-EPS:
            parent[find(i)] = find(j)
    grouped = defaultdict(list)
    for i in range(n):
        grouped[find(i)].append(i)
    parts = list(grouped.values())
    a = {i: k for k, nodes in enumerate(parts) for i in nodes}
    m = len(parts)
    network = defaultdict(float)
    unused = [2.*len(nodes) for nodes in parts]
    for (i, j), v in weights.items():
        x, y = a[i], a[j]
        if x != y:
            network[min(x, y), max(x, y)] += v
        unused[x] -= v
        unused[y] -= v
    for i, v in enumerate(unused):
        network[i, m] = max(0., v)
    for subset in set(mincut_sets(m, network, 2.)):
        nodes = tuple(sorted(i for k in subset for i in parts[k]))
        if len(nodes) >= 2:
            yield nodes


def blossoms(n, weights):
    # Odd crossing sets F: 2 x(E[S]) + 2 x(F) <= 2 |S| + |F| - 1.
    # The degree cap and x(F) <= |F| give this by integrality.
    adj = [[] for _ in range(n)]
    costs = {}
    for (i, j), v in weights.items():
        adj[i].append((j, v))
        adj[j].append((i, v))
        costs[i, j] = min(v, 1-v)
    for nodes in clusters(n, costs):
        s = set(nodes)
        crossed = []
        inside = 0.
        for i in nodes:
            for j, value in adj[i]:
                if j not in s:
                    crossed.append((value, min(i, j), max(i, j)))
                elif i < j:
                    inside += value
        best = sorted(crossed, reverse=True)
        added = 0.
        for k, (v, _, _) in enumerate(best, 1):
            added += v
            if k % 2 and inside + added > len(nodes) + k//2 + EPS:
                yield nodes, tuple(sorted((a, b) for _, a, b in best[:k]))
                break
            if v < .5 and k % 2:
                break
