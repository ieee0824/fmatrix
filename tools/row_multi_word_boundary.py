"""One-bit capacity witnesses for L fixed lookups, with unequal table sizes."""
from argparse import ArgumentParser
from collections import Counter
from functools import reduce
from itertools import combinations
from math import comb, isqrt
from operator import or_

from row_word_boundary import require


def first_divisor(n):
    return next((i for i in range(2,isqrt(n)+1) if n%i==0),n)


def rank(rows, width, prime):
    # The special rows are small. Work in a prime field only for a
    # lower bound, independently of the exact integer product below.
    a = [[(x>>j)&1 for j in range(width)] for x in rows]
    i = 0
    for j in range(width):
        t = next((t for t in range(i,len(rows)) if a[t][j]),None)
        if t is None:
            continue
        a[t],a[i] = a[i],a[t]
        inv = pow(a[i][j],-1,prime)
        for t in range(i+1,len(a)):
            multiple = inv*a[t][j]%prime
            a[t] = [(x-multiple*y)%prime for x,y in zip(a[t],a[i],strict=True)]
        i += 1
    return i


def markers(n,l,p):
    require(p>=2*l+1 and first_divisor(p)==p and n<=(p-1)*p*p,"marker field")
    values = []
    for i in range(n):
        a,b,c = i%(p-1),i//(p-1)%p,i//((p-1)*p)
        h = sum(1<<(x*p-int(x>0)+(a+x*b+x*x*c)%p) for x in range(2*l+1))
        require(h.bit_count()==2*l+1 and h.bit_length()<=(2*l+1)*p-1,"weight")
        values.append(h)
    require(all((a&b).bit_count()<=2 for a,b in combinations(values,2)),"intersection")
    return values


def instance(sizes, p, model, changed):
    total,l = sum(sizes),len(sizes)
    require(l>=2 and min(sizes)>=2 and total-l-max(sizes)+1>=2,"table sizes")
    n = total-l-int(model=="shared")
    offset = p*(2*l+1)-1
    w = l+1 if model=="free" else 1
    m = l+int(model=="shared")
    core = [((1<<w)-1)<<(offset+i*w) for i in range(m)]
    flag = 1<<(offset+m*w)
    marks = markers(n,l,p)
    marks[0] |= flag
    ids = []
    if model=="shared":
        # Each core row misses one distinct unit. Ordinary rows use
        # the first l-1 ones plus their own marker.
        book = core+marks
        for i in range(n):
            ids.append(list(range(l-1))+[m+i])
        for i in range(m):
            ids.append([j for j in range(m) if j!=i])
        if changed:
            ids[-1][0] = total
            book.append(core[0]|flag)
        tables = [book]*l
    else:
        # -1 denotes a free empty at any address when allowed.
        free = model=="free"
        require(free or model=="separate","model")
        tables = [[x] for x in core]
        for t,k in enumerate(sizes):
            for j in range(1,k):
                tables[t].append(marks[len(ids)])
                a = [-1 if free else 0]*l
                a[t] = j
                ids.append(a)
        if free:
            for t in range(l):
                ids.append([0 if j==t else -1 for j in range(l)])
        ids.append([0]*l)
        if changed:
            ids[-1][0] = sizes[0]
            tables[0].append(core[0]|flag)
        require([len(t) for t in tables]==[sizes[0]+int(changed),*sizes[1:]],"separate sizes")
    paid = tables[0] if model=="shared" else sum(tables,[])
    require(len(set(paid))==len(paid)==total+int(changed),"paid words")
    outputs = []
    used = set()
    for row in ids:
        value = 0
        for book,j in zip(tables,row,strict=True):
            if j<0:
                require(model=="free" and j==-1,"no bypass")
                continue
            require(not value&book[j],"overlap")
            used.add(book[j])
            value |= book[j]
        outputs.append(value)
    require(used==set(paid),"dead words")
    require(0 not in outputs and len(set(outputs))==len(outputs),"distinct rows")
    require([x&((1<<offset)-1) for x in outputs]==
            [h&~flag for h in marks]+[0]*(len(outputs)-n),"private supports")
    return outputs,n,flag,core


def check(sizes,p,model):
    old,n,flag,core = instance(sizes,p,model,False)
    new,n1,flag1,core1 = instance(sizes,p,model,True)
    require((n,flag,core)==(n1,flag1,core1),"same input")
    total,l = sum(sizes),len(sizes)
    require(len(old)=={"separate":total-l+1,"shared":total,"free":total+1}[model],"threshold")
    require(old[:-1]==new[:-1] and not old[-1]&flag and old[-1]^new[-1]==flag,"one bit")
    require(reduce(or_,old)==reduce(or_,new),"already active column")
    if min(sizes)==max(sizes)==256:
        require(reduce(or_,old)==2*flag-1,"every column used")
    if model=="separate":
        freq = sum(bool(row&flag) for row in new)
        require(freq==2 and all(len(new)-k+1>freq for k in sizes),"frequency")
        require(n==total-l and new[-1]==sum(core)+flag,"single special row")
    elif model=="shared":
        p0 = first_divisor(l)
        require(n==total-l-1 and l%p0==0,"pool")
        require((rank(old[n:],flag.bit_length(),p0),rank(new[n:],flag.bit_length(),p0))==
                (l,l+1),"rank change")
    else:
        require(n==total-l and new[n:-1]==core,"free operands")
        require(all(x.bit_count()==l+1 for x in core) and
                all(not x&y for x,y in combinations(core,2)),"private cores")
        require(new[-1]==sum(core)+flag and all(not x&flag for x in core),"extra operand")
    return len(new),flag.bit_length()


def check_log_bound(n,l):
    # At each step fewer than n words forbid, by a union bound,
    # strictly less than the full alphabet power.
    d = n.bit_length()
    q,t = 6*l,l*d+1
    require(n*comb(t,d+1)<q**(d+1),"greedy marker bound")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    totals = Counter()
    for sizes,p in [((3,3),5),((2,2,2),7),((3,6,2,4),11),((2,3,2,7,5),11),
                    ((2,)*6,13),((3,)*7,17),((2,)*8,17),((256,256),11),
                    ((256,)*3,11),((256,)*4,11)]:
        fields = []
        for model in ("separate","shared","free"):
            rows,width = check(sizes,p,model)
            fields.append(f"{model}={rows}x{width}")
            totals[model] += rows
        print(sizes,*fields)
    for l in range(2,65):
        for n in (1,2,3,256,512,65536,10**9,2**128):
            check_log_bound(n,l)
    print("rows per state",dict(totals),"log bounds",63*8)
