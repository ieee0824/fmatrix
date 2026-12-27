"""Exact convex bounds and independent reachability certificate for the peak."""
from itertools import product

def h(s):
    k=24-s
    return (k-2)*(1<<(k-1)) if k>=2 else -1

def f(w):
    return (1<<(w-1))+(1<<((23-w)//2))+(1<<((24-w)//2))

def lower():
    for w in range(1,24):
        assert f(w)>=192*w-1216
        if w not in (9,10):assert f(w)-(192*w-1216)>=192
    for s in range(2,47):
        assert h(s)>=656-32*s and h(s)>=1568-80*s
    for n in range(4,129):
        bound=max(16384-560*n,4096+352*n)
        assert bound>=9024
        if n not in (13,14):assert bound>=9152
    print('supporting lines and all n: OK')

def peak(s,t):
    w,a=s
    v,b=t
    return (1<<(w-1))+(1<<(v-1))+(1<<a)+(1<<(23-v-b))+h(w+v)

def possible(cap,blocks=None):
    # Each bit in a state records where a path may have started.
    # Widths >=11 alone fill at least 1024 slots. For cap=1071,
    # their two-block use still cannot fit (checked just below).
    for w,v in product(range(11,24),range(1,24)):
        assert (1<<(w-1))+(1<<(v-1))+2+h(w+v)>cap
    vs=[(w,a) for w in range(1,11) for a in range(24-w)]
    graph=[[j for j,t in enumerate(vs) if peak(s,t)<=cap] for s in vs]
    n=len(vs)
    todo=[[0]*n for _ in range(129)]
    for i,(w,a) in enumerate(vs):
        todo[0][i]=1<<i
    if blocks is None:
        for total in range(128):
            for i,origins in enumerate(todo[total]):
                if not origins:continue
                nexttotal=total+vs[i][0]
                if nexttotal>128:continue
                row=todo[nexttotal]
                for j in graph[i]:row[j]|=origins
        return any((mask>>i)&1 for i,mask in enumerate(todo[128]))
    # Track number of blocks and width together, retaining only widths
    # that could reach 128 using blocks of width at most 10.
    layer={(0,i):1<<i for i in range(n)}
    for step in range(blocks):
        after={}
        for (total,i),origins in layer.items():
            nt=total+vs[i][0]
            if nt>128 or nt+10*(blocks-1-step)<128:continue
            for j in graph[i]:
                after[nt,j]=after.get((nt,j),0)|origins
        layer=after
    return any((mask>>i)&1 for (t,i),mask in layer.items() if t==128)

def construct():
    for tight in (False,True):
        ws=[9]*6+[10]
        aa=[7]*5+([6,6] if tight else [7,6])
        p=list(zip(ws,aa))*2
        active=[peak(x,y) for x,y in zip(p,p[1:]+p[:1])]
        d=sum(1<<(w-1) for w,a in p)
        pcount=sum(active)-2*d
        assert (max(active),d+pcount)==((1024,9152) if tight else (1072,9024))
        print('peak, total, D, P:',max(active),d+pcount,d,pcount)

if __name__=='__main__':
    lower()
    assert not possible(1023)
    assert possible(1024)
    assert not possible(1071,13)
    print('closed walk length 128 at cap 1023: impossible; 1024: feasible; 13 blocks at 1071: impossible')
    construct()
