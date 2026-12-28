#!/usr/bin/env python3
"""Integer checks for the rank-six argument in TRIT_TWELVE_GEOMETRY.md."""
N, H, L, E, D = 256, 6487, 68, 9730, 64
M = 3**8


def coefficients():
    cross = max(2*(2*a*(6-a) + b*(6-a) + (2-b)*a + b*(2-b))
                for a in range(7) for b in range(3))
    assert cross == 50 and 2*cross <= 128
    assert 2*7*7 == 98 and 2*7 <= 128


def twice_phi(a, b=1):
    # 2 b^2 phi(a/b), including nonintegral extreme points.
    return a*(a-b) if a <= L*b else L*b*(2*a-(L+1)*b)


def many_changes():
    assert N*N-H == 3**10 and N*(N-65) > 3*(H+E)
    interior = H-523
    for k in range(66, L+1):
        assert N*(N-k)+524 > 3*(H+E) and N-2*k <= 2*k
        assert interior*(interior-2*N) > 524*(2*N)*(k-1)
    # Extreme heights: a full columns, then b-a columns of height r/q.
    tight = []
    for a in range(M//N+1):
        fixed = a*twice_phi(N) + N*twice_phi(a)
        assert 27*fixed <= 2*2108*N*a
        for b in range(M//N+1, N+1):
            q, r = b-a, M-N*a
            assert 0 < r <= N*q
            total = fixed*q + twice_phi(r,q) + r*(twice_phi(b)-twice_phi(a))
            assert 27*total <= 2*2108*M*q
            if 27*total == 2*2108*M*q:
                tight.append((a,b))
    assert tight == [(0,81)]
    lower = sum(2*(N*(N-k)-2*H-E) for k in range(1,L+1))
    upper = 3**10*2108//27
    assert lower == 4624000 and upper == 4610196 and lower > upper
    print("same-color pairs required", lower, "available", upper)


def matching(n,t):
    by_chains = sum(len(range(i,n,t))//2 for i in range(t))
    assert by_chains == t*(n//(2*t)) + max(0,n%(2*t)-t)
    return by_chains


def movements():
    # The shortest d-chain has at least 4 vertices. A matching can
    # leave any one of the odd-indexed vertices unmatched on odd paths.
    assert N//D >= 4 and 2*(E+1) > 3*H
    for t in range(1,L+1):
        width = N-t
        I = matching(N,t)
        assert I >= 103 and (N-2*D)*I > 2*H
        assert min((width-D)*N,width*(N-D),(N-2*D)*N) > 4*H
        assert (width-3)*N > 6*H and width*(N-3) > 6*H
        assert 3*((width-max(t,D))*N-4*H) > 2*H
        assert 3*(width*(N-D)-4*H) > 2*H


def one_color():
    count, least = 0, (N*N,)
    for t in range(1,L+1):
        I, R = matching(N,t), matching(D+t,t)
        assert D*I > H and 32 <= R < I
        for g in range(1,N+1):
            e = H-(N-g)*R
            for q in range(min(g,D)):
                p = g-q
                ell = (D*I-H+D-q-1)//(D-q)
                if e < q*ell:
                    continue
                bound = p*I-H
                if p <= N-D:
                    bound += (N-g)*R+D*(I-R)-e-max(0,D-p)*(e//p)
                least = min(least,(bound,t,g,p,q,ell,e))
                count += 1
    assert count == 456876 and least == (10098,36,112,70,42,31,1303)
    assert 2*least[0] > 3**9
    print("row configurations", count, "guaranteed matched edges", least[0])


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run without -O so arithmetic assertions are checked")
    coefficients()
    many_changes()
    movements()
    one_color()
