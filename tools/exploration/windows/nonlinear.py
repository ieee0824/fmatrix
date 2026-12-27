"""Check small arbitrary, possibly nonlinear lookup decoders at the zero response."""
from itertools import combinations, product

def check():
    n,w,d = 15,7,5
    # Include an empty atom to cover one-access transcripts too.
    D = [()]+[(i,) for i in range(n)]
    D += [(i,s*j) for i,j in combinations(range(n),2) for s in (1,-1)]
    D += [tuple((x+i)%n for i in range(w)) for x in range(n)]
    targets = [(0,)+T for T in combinations(range(1,w),d-1)]
    assert len(D)==241 and len(targets)==15
    P = []
    for a in range(1,5):
        for J in combinations(range(n),a):
            for signs in product((-1,1),repeat=a):
                v = [0]*n
                for j,s in zip(J,signs):
                    v[j] = s
                P.append(v)
    # Bit p represents the p-th ternary input of support at most four.
    def zeros(J):
        Z = bytearray((len(P)+7)//8)
        if len(J)==2:
            i,j = J
            s = 1 if j>0 else -1
            assert j!=0
            for p,v in enumerate(P):
                if v[i]+s*v[abs(j)]==0:
                    Z[p//8] |= 1<<(p%8)
        else:
            for p,v in enumerate(P):
                if sum(v[i] for i in J)==0:
                    Z[p//8] |= 1<<(p%8)
        return int.from_bytes(Z,'little')
    zero = [zeros(J) for J in D]
    nz = [(1<<len(P))-1-zeros(T) for T in targets]
    survived = total = 0
    for i,j in combinations(range(len(D)),2):
        available = zero[i]&zero[j]
        u,v = D[i], D[j]
        for t,T in enumerate(targets):
            # Any nonempty intersection gives the same all-zero transcript
            # as B=0, but a different target, regardless of decoder logic.
            if not (available&nz[t]):
                assert len(v)==w and len(u)==2 and u[1]>0
                assert set(v)-set(T)==set(u) and set(T)<=set(v)
                survived += 1
            total += 1
    expected = sum(set(T)<=set(W) for T in targets for W in D if len(W)==w)
    assert expected==survived
    print('probes, targets, transcripts, compatible:',len(P),len(targets),total,survived)

if __name__=='__main__':
    check()
