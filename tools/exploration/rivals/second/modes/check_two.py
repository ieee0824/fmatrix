"""2-color results, standard library, Python 3.10+. No timing or randomness."""
from math import comb
from itertools import product

def odd(y, ring):
    if ring and 0 in y:
        k=y.index(0)
        y=y[k:]+y[:k]
    out=0
    carry=0
    for x in tuple(y)+(0,):
        if x:carry^=x&1
        else:out+=carry;carry=0
    return out

def theorem():
    # Score change of 0,1 unmarked symbols (Z,O), A,B requiring one mode.
    # State (pendingA,pendingB,last) where last=0 before any marked symbol.
    # Direct finite-word check. The proof in the note works at any length.
    count=0
    for word in product("ZOAB",repeat=7):
        yy=[tuple(({'Z':0,'O':1,'A':3,'B':0}[ch] if not c
                   else {'Z':0,'O':1,'A':0,'B':3}[ch]) for ch in word) for c in range(2)]
        change2=sum(sum(x)+3*odd(x,False) for x in yy)-4*len(word)
        j=0;last=None
        for c in word:
            if c in 'AB' and c!=last:j+=1;last=c
        assert change2%2==0 and change2//2<=max(2,j),(word,change2,j)
        count+=1
    print('potential, length-7 words:',count)

def local(n,kind):
    # + and - name the mode containing all triples; 0 and 1 the mode owning the rainbow.
    g=tuple((n+j)//3 for j in range(3))
    ds=[];counts=[]
    for c in [0,1]:
        total=0
        allowed=[]
        for y in product(range(4),repeat=3):
            if sum(y)!=3:continue
            if 3 in y:ok=True
            elif kind in '+-':
                ok=(c==int(kind=='-') or (y!=(1,1,1) and (y.index(1)-y.index(2))%3==1))
            else:
                ok=(c==int(kind) if y==(1,1,1)
                    else (y.index(1)-y.index(2))%3==1+c)
            if ok:
                allowed.append(y)
                total+=comb(g[0],y[0])*comb(g[1],y[1])*comb(g[2],y[2])
        counts.append(total)
        dp={}
        for x in product(*(range(a+1) for a in g)):
            dp[x]=max([0]+[1+dp[tuple(a-b for a,b in zip(x,y))] for y in allowed
                          if all(a>=b for a,b in zip(x,y))])
        ds.append(dp)
    for x in ds[0]:
        t,r=divmod(sum(x),3)
        a,b=(d[x] for d in ds)
        assert max(a,b)==t and min(a,b)>=t-int(t>0 and r==0)
        if kind in '+-':assert (a,b)[int(kind=='-')]==t
    return counts

def cert(sizes,kinds,split=False,expected=None):
    physical=(10,22,11,21,21,21,22) if split else sizes
    pp=sum(comb(n,2) for n in physical)+sum(m*n for m,n in zip(physical,physical[1:]))
    if split:pp+=physical[0]*physical[-1]
    gen=pp+sum(comb(n,3) for n in sizes)
    triples=[local(n,k) for n,k in zip(sizes,kinds)]
    peak=[128+pp+sum(x[c] for x in triples) for c in (0,1)]
    print('P, T per block, active counts, builds:',pp,triples,peak,gen)
    if expected:assert (max(peak),gen)==expected
    # Last three inter-block rectangles, e.g. C-D,D-E,E-F in the split circle
    assert pp+128<=4096 and max(peak)-3*441<=8192
    # In each block retain the best possible count, then optionally lose one.
    # For fixed groups a loss is possible only in the smaller of the two tables.
    # For split A, if both have equal count choose the same residual in both.
    # If not, the larger mode leaves zero and the smaller one has a free split of 3.
    checks=0;fail=[]
    for r in product(range(3),repeat=6):
        t,rest=divmod(16-sum(r),3)
        if rest or t<0:continue
        kinds_here=[]
        for j,k in enumerate(kinds):
            kinds_here.append('.' if r[j] else ('.'+k if k in '+-' else '.+-'))
        for loss in product(*kinds_here):
            if sum(c!='.' for c in loss)>t:continue
            y=[tuple(3 if flag==('+' if c else '-') else x
                     for x,flag in zip(r,loss)) for c in (0,1)]
            # order B,A,C,D,E,F; a split gives X,B,Y,C,D,E,F
            amax=max(v[1] for v in y)
            for xpart in range(amax+1 if split else 1):
                scored=[]
                for v in y:
                    if split:
                        a=xpart if v[1] else 0
                        v=(a,v[0],v[1]-a)+v[2:]
                    u=(16-sum(v))//3
                    s=odd(v,split)
                    scored.append((16-u+s)//2)
                checks+=1
                if min(scored)>7:fail.append((r,loss,xpart,scored))
    print('residual assignments, failures:',checks,len(fail),fail[:1])
    if expected:assert not fail
    return fail

if __name__=='__main__':
    theorem()
    cert((21,22,21,21,22,21),'+0--1+',False,(9137,11991))
    cert((22,21,21,21,21,22),'++---0',True,(9387,11849))
    assert cert((22,21,21,21,21,22),'++0--1',True)
