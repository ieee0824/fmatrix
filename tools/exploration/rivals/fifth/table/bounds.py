"""Arithmetic checks for BOUNDS.md. No benchmark collections are used."""
from itertools import combinations
from check import split


def check_shape(n,q):
    ws=split(n,q)
    for i,w in enumerate(ws):
        for k in range(w+1):
            assert 0<=16-k<=n-w
        for j,v in enumerate(ws):
            if i!=j:
                for k in range(w):
                    # (k+1,1) and (k,2) use the same other 14-k selections.
                    assert v>=2 and 0<=14-k<=n-w-v
    assert max(ws)-min(ws)<=1
    for signs in range(q+1):
        results=[]
        for oriented in combinations(range(q),signs):
            C=set(oriented)
            prices=[1<<(w-int(i in C)) for i,w in enumerate(ws)]
            baseline=sum(prices)
            unsigned=[j for j in range(q) if j not in C]
            if unsigned:
                anchor=max(unsigned,key=lambda j:ws[j])
                optimum=baseline-prices[anchor]//2
                for e in range(q):
                    assert baseline-prices[e]//2>=optimum
                actual=sum(1<<(w-int(i==anchor or i in C)) for i,w in enumerate(ws))
                setup=actual-q+ws[anchor]-1+2*sum(ws[j] for j in C)
                assert actual==optimum
                results.append((optimum,setup))
            else:
                for e in range(q):
                    for j in range(q):
                        if j!=e:
                            assert baseline-prices[e]//2+prices[j]>=baseline
                results.append((baseline,None))
        best=min(results)
        free=n-1-min(signs,q-1)
        k,extra=divmod(free,q)
        assert best[0]==(q+extra)*(1<<k)
        if signs<q:
            assert best[1]==min(x[1] for x in results)
        print(n,q,signs,best)


if __name__=='__main__':
    for n in (28,32):
        for q in (4,5):
            check_shape(n,q)
