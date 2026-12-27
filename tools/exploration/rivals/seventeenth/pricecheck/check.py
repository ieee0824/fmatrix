"""Count all fixed binary grids by exact row and column statistics.

Counts include all orders and do not identify a matrix with its complement.
The states store neither the direction of the winning axis nor its base.
"""
from argparse import ArgumentParser
from collections import Counter
from functools import lru_cache
from itertools import product
from math import comb


def require(x,*args):
    if not x:
        raise ValueError(args)


@lru_cache(None)
def extend(cols):
    # Within equal column totals only the number of new ones matters.
    # The binomial multiplicity counts each choice of columns once.
    groups=list(Counter(cols).items())
    out=[]
    for inc in product(*(range(n+1) for z,n in groups)):
        nxt=[]
        mass=1
        for (z,n),w in zip(groups,inc,strict=True):
            nxt.extend([z]*(n-w))
            nxt.extend([z+1]*w)
            mass*=comb(n,w)
        out.append((tuple(nxt),sum(inc),mass))
    return out


def can(a,b,d,allow_tie=False):
    """Predicted existence with d fewer errors, moving to the a-entry table."""
    h=3*d if allow_tie else 3*d+1+(a%2 and b%2)
    if b==2:
        possible=a>=4*h+2-d and (a-d)%2==0
    elif b%2 or (a-d)%2==0:
        possible=a>=2*h+1
    else:
        possible=a%2==1 and a>=2*h+3
    return h if possible else 0


def score(candidates,height,width):
    # For each of two distributions of observed votes, explicitly price
    # p=0 and p=1 independently. The counts at a tie are ignored.
    strict=[Counter(),Counter()]
    ties=[Counter(),Counter()]
    delta=[{},{}]
    for (u,v,e,cols),many in candidates.items():
        f=sum(min(x,height-x) for x in cols)
        g=min(sum(2*x>height for x in cols),1+sum(2*x<height for x in cols))
        w=min(u,1+v)
        if f==e:
            continue
        if e<f:
            a,b,d,change,direction=height,width,f-e,w-g,0
            high=e,w
        else:
            a,b,d,change,direction=width,height,e-f,g-w,1
            high=f,g
        if 3*d<=change<11*d:
            eh,wh=high
            if change==3*d:
                require(a*b>=18*d+3 and a+b>=6*d+4 and eh>=4*d+1 and wh>=3*d+1,
                        "tie bound",a,b,d,eh,wh)
                ties[direction][d]+=many
            else:
                require(a*b>=18*d+12 and a+b>=6*d+7 and eh>=4*d+3 and wh>=3*d+2,
                        "strict bound",a,b,d,eh,wh)
                strict[direction][d]+=many
                vals=delta[direction]
                vals[d]=min(vals.get(d,change),change)
    for i,(a,b) in enumerate(((height,width),(width,height))):
        domain=range(1,a*b//2+1)
        expected={d:can(a,b,d) for d in domain if can(a,b,d)}
        require(delta[i]==expected,"strict",a,b,delta[i],expected)
        tie={d for d in domain if can(a,b,d,True)}
        require(set(ties[i])==tie,"ties",a,b,ties[i],tie)
    return sum(map(Counter.total,strict)),sum(map(Counter.total,ties))


def visit(width,last):
    states={(0,0,0,(0,)*width):1}
    for h in range(1,last+1):
        after=Counter()
        for (u,v,e,cols),mass in states.items():
            for nxt,w,c in extend(cols):
                after[u+(2*w>width),v+(2*w<width),e+min(w,width-w),nxt]+=mass*c
        states=after
        if h<width:
            continue
        require(states.total()==1<<(h*width),"incomplete",width,h)
        strict,tie=score(states,h,width)
        yield h*width,width,h,len(states),states.total(),strict,tie
    extend.cache_clear()


def votes(col,a,b):
    v=[sum(col[i*b:(i+1)*b]) for i in range(a)]
    u=[sum(col[j::b]) for j in range(b)]
    def line(xs,n):
        return min(sum(x*2>n for x in xs),1+sum(x*2<n for x in xs)),sum(min(x,n-x) for x in xs)
    return line(v,b),line(u,a)


def optimum(cols,c):
    m=len(cols[0])
    def shape(b):
        a=m//b
        costs=[min((w+c*e,e) for w,e in votes(col,a,b)) for col in cols]
        return 4+9*(a+b)+sum(w for w,e in costs),sum(e for w,e in costs),b
    return min(shape(b) for b in range(2,m) if m%b==0)


def examples():
    for d in range(1,201):
        col=[int(v) for v in "110"*(2*d+1)+"101"*(d+1)+"100"*(d+1)+"000"*(2*d+1)]
        require(votes(col,6*d+4,3)==((3*d+2,4*d+3),(1,5*d+3)),d)
        tie=[int(v) for v in "110"*(2*d+1)+"101"*d+"100"*d+"000"*(2*d)]
        require(votes(tie,6*d+1,3)==((3*d+1,4*d+1),(1,5*d+1)),d)
    for p,f,k in [(7,2,8),(11,2,8),(37,2,8),(71,11,1),(73,11,1),(101,11,1),(211,11,1)]:
        extra=9*(p-1)*(p-f)
        wanted=(extra-1)//(3*f-1)
        left=wanted
        cols=[]
        for _ in range(k):
            col=[]
            for i in range(p):
                for j in range(p):
                    r=(j-i)%p
                    ok=(r<(p-1)//4 if f==2 else r%3==0 and r//3<p//3)
                    bit=int(ok and left>0)
                    left-=bit
                    col.extend([bit]*f)
            cols.append(bytes(col))
        require(left==0)
        cheap,heavy=optimum(cols,3),optimum(cols,11)
        base=4+9*(f+1)*p
        require(cheap[:2]==(base+3*f*wanted,f*wanted) and heavy[:2]==(base+extra+wanted,0),p)
        print("copies",f,"p",p,"rows",p*p*f,"cases",k,"price 3",cheap,
              "reuse",cheap[0]+8*cheap[1],"price 11",heavy)


def main():
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--large",action="store_true")
    args=ap.parse_args()
    limits=[17,10,7,6] if not args.large else [39,27,15,10,7]
    rows=sorted(z for b,h in enumerate(limits,2) for z in visit(b,h))
    print("shapes",len(rows),"states",sum(z[3] for z in rows),"labelled grids",sum(z[4] for z in rows))
    first=min(r for r in rows if r[5])
    first_tie=min(r for r in rows if r[6])
    require(first[0]==30 and first_tie[0]==21,"wrong first",first,first_tie)
    print("first strict",first,"first tie",first_tie)
    examples()


if __name__=="__main__":
    main()
