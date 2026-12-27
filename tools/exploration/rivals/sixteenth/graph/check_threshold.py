"""小さい赤青森について THRESHOLD.md の四命題と成分の補足を照合する。

実行例  python3 -B check_threshold.py 7
同じ (赤点数, F, Q) を持つ森だけをまとめる。F は生の辺寄与から作る。
"""

from sys import argv


def excess(red, cost):
    return tuple(value - red - k for k, value in enumerate(cost))


def top(child, color):
    a, cost, _ = child
    a += color
    # 先頭の点を選ばず k 点、または選んで子から k-1 点。
    vals = tuple(abs(a - k) + max(cost[max(0, k - 1) : k + 1])
                 for k in range(len(cost) + 1))
    s = len(vals) - 1 - 2 * a
    e = excess(a, vals)
    q = 0 if s < 0 else s if e[s] >= 0 else a + 1
    return a, vals, q


def join(first, rest):
    a, x, q = first
    b, y, u = rest
    cost = [-1] * (len(x) + len(y) - 1)
    for i, first_value in enumerate(x):
        for j, rest_value in enumerate(y):
            cost[i + j] = max(cost[i + j], first_value + rest_value)
    return a + b, tuple(cost), q + u


def verify(state, component):
    a, vals, q = state
    n = len(vals) - 1
    s = n - 2 * a
    e = excess(a, vals)
    assert n >= q >= max(0, s) and e[q] >= 0, state
    assert min(e[: max(q, s + 1) + 1]) >= -1, state
    if s >= a:
        assert all(v >= 0 for v in e[a + 1 : q + 1]), state
        if e[a] < 0:
            assert e[s + 1] >= 0, state
    if 0 <= s < a and e[s + 1] < 0 and e[s + 2] < -1:
        assert s == a - 1 and e[s] > 0, state
    if component and q > a >= 1:
        assert e[a + 2] >= 0 and e[max(a - 2, 0)] >= 0, state
        if s >= a and e[a - 1] < 0:
            assert e[a + 2] >= 1, state


def main(limit):
    forests = [{(0, (0,), 0)}]
    trees = [set()]
    verify(next(iter(forests[0])), False)
    for n in range(1, limit + 1):
        trees.append({top(f, c) for f in forests[n - 1] for c in (0, 1)})
        for t in trees[n]:
            verify(t, True)
        forests.append({join(t, f) for i in range(1, n + 1)
                        for t in trees[i] for f in forests[n - i]})
        for f in forests[n]:
            verify(f, False)
        print(n, len(trees[n]), len(forests[n]))


if __name__ == "__main__":
    main(int(argv[1]) if len(argv) == 2 else 7)
