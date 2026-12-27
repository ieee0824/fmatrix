"""Small complete check of all auxiliary inequalities, without dominance pruning.

python3 check_lemmas.py 8
A profile is (red_count, all_costs, sum_of_q). Same-size forests with the
same profile are interchangeable in all future joins and root additions.
"""
import sys


def verify(profile, component=False):
    a, f, Q = profile
    n = len(f) - 1
    s = n - 2 * a

    def E(k):
        return f[k] - a - k if 0 <= k <= n else float('-inf')

    def check(ok, fact):
        if not ok:
            raise AssertionError((fact, profile, component, [E(i) for i in range(n + 1)]))

    check(max(0, s) <= Q <= n and E(Q) >= 0, 'A endpoint')
    for k in range(min(n, max(Q, s + 1)) + 1):
        check(E(k) >= -1, ('A', k))
    for k in range(a + 1, Q + 1):
        if s >= a or k >= a + 2:
            check(E(k) >= 0, ('B', k))
    if -1 <= s <= a - 2 or (s == a - 1 and E(s) <= 0):
        check(E(s + 1) >= 0 or E(s + 2) >= -1, 'C')
    if s >= a + 1 and E(a) < 0:
        check(E(s + 1) >= 0, 'D')
    if component and a > 0:
        if s >= a + 1:
            check(E(s + 1) >= 0, '1')
        if Q >= a + 1:
            check(s >= a - 1 and E(a + 2) >= 0, '2 up')
            for k in range(a + 1, Q + 1):
                check(E(k) >= 0, ('2 interval', k))
            if a >= 2:
                check(E(a - 2) >= 0, '2 down')
            if E(a - 1) < 0:
                check(component == 'red' and a >= 2, '3 top')
                if s >= a:
                    check(E(a + 2) >= 1, '3 surplus')


def attach(forest, red):
    a, f, _ = forest
    a += red
    g = tuple(abs(a - k) + max(f[max(0, k - 1):k + 1]) for k in range(len(f) + 1))
    s = len(g) - 1 - 2 * a
    q = 0 if s <= 0 else (s if g[s] >= a + s else a + 1)
    C = a, g, q
    verify(C, 'red' if red else 'blue')
    return C


def join(left, right):
    a, f, q = left
    b, g, p = right
    h = [-1] * (len(f) + len(g) - 1)
    for i, x in enumerate(f):
        for j, y in enumerate(g):
            h[i + j] = max(h[i + j], x + y)
    return a + b, tuple(h), q + p


def main(limit):
    empty = (0, (0,), 0)
    verify(empty)
    forests = [{empty}]
    components = [set()]
    for n in range(1, limit + 1):
        C = {attach(P, color) for P in forests[n - 1] for color in (0, 1)}
        components.append(C)
        F = C.copy()
        # For at least two components, one has size <= n//2.
        for i in range(1, n // 2 + 1):
            for P in components[i]:
                for T in forests[n - i]:
                    F.add(join(P, T))
        for P in F:
            verify(P)
        forests.append(F)
        print('n', n, 'component_profiles', len(C), 'forest_profiles', len(F), 'OK')


if __name__ == '__main__':
    main(int(sys.argv[1]) if len(sys.argv) > 1 else 8)
