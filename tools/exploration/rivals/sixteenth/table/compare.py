"""Static plans for repeated subset preparation. Python 3.10+, no packages.

Pass the path to the partner's rectangles.py, or leave the default for
the sibling build directory. No CPU timing is performed here.
"""
from collections import deque
from dataclasses import dataclass
from importlib.util import spec_from_file_location, module_from_spec
from pathlib import Path
import sys


def read_partner():
    here=Path(__file__).resolve().parent
    source = Path(sys.argv[1]) if len(sys.argv)>1 else here.parent/'build'/'rectangles.py'
    if not source.is_file():
        raise SystemExit("python3 -B compare.py path/to/rectangles.py")
    spec=spec_from_file_location("transfer_rectangles",source)
    mod=module_from_spec(spec)
    sys.modules[spec.name]=mod
    spec.loader.exec_module(mod)
    return mod


rect=read_partner()


def pc(x):
    return x.bit_count()


def positions(x):
    while x:
        z=x & -x
        yield z.bit_length()-1
        x^=z


def bfs(vertices,root):
    """Exact one-bit tree. Return edges with each parent before its children."""
    avail=set(vertices)
    avail.remove(root)
    queue=deque([root])
    arcs=[]
    while queue:
        parent=queue.popleft()
        for child in sorted(x for x in avail if pc(x^parent)==1):
            arcs.append((parent,child))
            avail.remove(child)
            queue.append(child)
    assert not avail,(root,avail)
    return arcs


def delta(a,b):
    """Plus/minus masks for target b relative to source a."""
    return (b & ~a, a & ~b)


def cost(t):
    plus,minus=t
    assert (plus or minus) and not plus&minus
    # Start with a positive column if possible. A purely negative
    # expression needs a negation; count it as one arithmetic operation.
    return pc(plus)+pc(minus)-int(bool(plus))


@dataclass(frozen=True)
class Block:
    start:int
    count:int
    first:int
    highs:tuple


def blocks(p,width):
    """Do not cross rectangle boundaries, even for adjacent high masks."""
    at=0
    out=[]
    for low,size,n in p.runs:
        for j in range(max(1,at),at+n,width):
            out.append(Block(low,size,j,p.high[j:min(j+width,at+n)]))
        at+=n
    assert at==len(p.high) and p.runs[0][:2]==(0,len(p.low))
    return out


def plan(p,width):
    """Choose one previously materialized superset interval per batch."""
    used={}
    program=[]
    # A high row is (rank of first allowed low, length, output base, depth).
    materialized=[(0,len(p.low),0,0)]
    dst=len(p.low)
    for b in blocks(p,width):
        choices=[]
        for j,(lo,size,base,depth) in enumerate(materialized):
            if not lo<=b.start or b.start+b.count>lo+size:
                continue
            ds=tuple(delta(p.high[j],h) for h in b.highs)
            newly=[d for d in ds if d not in used]
            # Fewer setup additions first, then fewer physical differences,
            # then a shallower tree. Every new term costs one temporary.
            key=(sum(cost(d) for d in newly),len(newly),depth,
                 sum(pc(a|c) for a,c in ds),j)
            choices.append((key,base+b.start-lo,ds,depth+1))
        key,src,ds,depth=min(choices)
        assert src+b.count<=dst
        codes=tuple(used.setdefault(d,len(used)) for d in ds)
        program.append((src,b.count,codes))
        for h in b.highs:
            materialized.append((b.start,b.count,dst,depth))
            dst+=b.count
    assert dst==len(p.masks) and len(materialized)==len(p.high)
    assert len(used)<256
    return tuple(used),program,max(x[3] for x in materialized)


def vec_add(a,b,negative=False):
    sign=-1 if negative else 1
    return tuple((x+sign*y)&65535 for x,y in zip(a,b))


def linear(x,mask):
    return tuple(sum(x[i][j] for i in positions(mask))&65535 for j in range(4))


def apply_delta(v,x,d):
    return vec_add(vec_add(v,linear(x,d[0])),linear(x,d[1]),True)


def roots(n,part,p,x,k):
    """Seed the h0 output in its exact final positions, without a low table."""
    base={32:4,36:6,40:5}[n]
    f=(1<<base)-1
    L={l:i for i,l in enumerate(p.low)}
    core=[l for l in p.low if l<=f]
    root=core[0]
    low=[x[i] for i in p.low_bits]
    high=[x[i] for i in p.high_bits]
    out=[None]*len(p.low)
    out[L[root]]=vec_add(k,vec_add(linear(low,root),linear(high,p.high[0])))
    for a,b in bfs(core,root):
        out[L[b]]=apply_delta(out[L[a]],low,delta(a,b))
    seed=pc(root)+pc(p.high[0])-int(part!=0)
    adds=seed+len(core)-1
    reads=0
    if len(core)!=len(p.low):
        assert len(p.low)==len(core)*4 and len(p.low_bits)==base+2
        for weight in sorted(set(map(pc,core))):
            group=[a for a in core if pc(a)==weight]
            for z in range(4):
                ids=[L[l|(z<<base)] for l in group]
                assert ids==list(range(ids[0],ids[0]+len(ids)))
            # One low input expanded to three new outputs. With two entries
            # per SIMD register a scalar tail suffices for odd sizes.
            adds+=3*((len(group)+1)//2)
            reads+=len(group)
            for a in group:
                v=out[L[a]]
                v0=vec_add(v,low[base])
                v1=vec_add(v,low[base+1])
                out[L[a|(1<<base)]]=v0
                out[L[a|(2<<base)]]=v1
                out[L[a|(3<<base)]]=vec_add(v0,low[base+1])
    assert all(v is not None for v in out)
    return out,adds,reads,seed,len(core)


def simulate(n,part,p,width):
    s,program,depth=plan(p,width)
    # Four legal right-hand-side components. The selected pivot differs
    # in sign between lanes. Values include extrema and interior samples.
    count=len(p.low_bits)+len(p.high_bits)
    b=[((-128,127)[j%2], (127,-128)[j%2], (j*79+11)%256-128,
        (j*113+45)%256-128) for j in range(count)]
    pivot=(127,-128,-41,87)
    x=[vec_add(v,pivot,True) for v in b]
    bias=tuple(((16 if part==0 else 0)*v)&65535 for v in pivot)
    out,rootadds,rootread,seed,G=roots(n,part,p,x,bias)
    root=out.copy()
    xh=[x[j] for j in p.high_bits]
    ds=[apply_delta((0,0,0,0),xh,d) for d in s]
    for src,size,ops in program:
        assert 0<=src<=65535 and 0<size<256 and 1<=len(ops)<=width
        assert src+size<=len(out)
        for op in ops:
            out.extend(vec_add(v,ds[op]) for v in out[src:src+size])
    expected=[vec_add(bias,linear(x,m)) for m in p.masks]
    assert out==expected
    # The variant using sparse high shifts gives the same result in order.
    H0=p.high[0]
    shift={H0:(0,0,0,0)}
    for a,b in bfs(p.high,H0):
        shift[b]=apply_delta(shift[a],xh,delta(a,b))
    other=root.copy()
    for block in blocks(p,width):
        for h in block.highs:
            other.extend(vec_add(v,shift[h]) for v in root[block.start:block.start+block.count])
    assert other==expected
    return s,program,depth,rootadds,rootread,seed,G


@dataclass(frozen=True)
class Counts:
    alu:int           # 4/8-lane vector add/sub/neg instructions
    read:int          # 8-byte logical numeric slots (excluding common X input)
    write:int         # same unit; includes the final outputs
    scratch:int       # peak 8-byte slots for one part
    plan:int          # recipe bytes, excluding column IDs and code


def stats(n,part,p,width):
    L,H,N=len(p.low),len(p.high),len(p.masks)
    a,c=len(p.low_bits),len(p.high_bits)
    # The existing prepare() always uses floor(n/2), not the new split.
    m=a+c
    old=(1<<(m//2))+(1<<((m+1)//2))
    lo,hi=1<<a,1<<c
    s=lo+hi
    ds,program,depth,rootadds,rootread,seed,G=simulate(n,part,p,width)
    R=len(p.runs)
    b=blocks(p,width)
    source=sum(t.count for t in b)
    ops=sum(((t.count+1)//2)*len(t.highs) for t in b)
    full=sum(((w+1)//2)*h for _,w,h in p.runs)
    # The direct option batches h0 with the first rectangle's other highs.
    raw_source=sum(w*((h+width-1)//width) for _,w,h in p.runs)
    assert ops+(L+1)//2==full
    q=L+H+3*R
    # Root code can be fixed for the five shapes. The plan bytes in a
    # fully data-driven alternative are reported separately.
    dsum=sum(map(cost,ds))
    counts={
        # pivotBlock on ARM64 uses its seed from a register for the first
        # extension. Each half of length h therefore reads h-2 data slots.
        "current":Counts(old//2+N,old-4+2*N,old+N,old,2*N),
        "both+h0":Counts(s//2+full+H-1,s-4+L+H+source,N+s,s,q),
        "both+ordered":Counts(s//2+full,s-4+H+raw_source,N+s,s,q),
        "low+hi":Counts(rootadds-pc(p.high[0])+hi//2+full,
                       rootread+hi-2+H+raw_source,N+L+hi,L+hi,H+3*R),
        "tree":Counts(rootadds+dsum+ops,
                      rootread+len(p.high)-1+source,N+len(ds),len(ds),
                      2*len(ds)+4*len(program)+H-1),
        # No register-index operation is assumed here. Put the high input
        # columns X in memory for a two-byte signed-mask interpreter.
        "tree+X":Counts(rootadds+dsum+ops,
                        rootread+H-1+source+sum(pc(a|b) for a,b in ds),
                        N+len(ds)+c,len(ds)+c,2*len(ds)+4*len(program)+H-1),
        "sparse":Counts(rootadds+H-1+ops,
                        rootread+H-1+source,N+H-1,H-1,3*R),
    }
    # Upper bounds for additional fixed source operations in the low
    # root tree (one scalar ADD and one fixed STORE per non-root).
    detail=(N,L,H,R,G,seed,rootadds,rootread,len(ds),dsum,len(program),depth)
    return counts,detail


def summary(n,move,width,verbose):
    plans=[rect.make(n,j,move) for j in range(3)]
    group=[]
    for j,p in enumerate(plans):
        counts,detail=stats(n,j,p,width)
        group.append(counts)
        if verbose:
            print("part",n,j,*detail)
    print("n",n,"move",int(move),"bundle",width)
    for name in group[0]:
        vals=[g[name] for g in group]
        print(name,sum(y.alu for y in vals),sum(y.read for y in vals),
              sum(y.write for y in vals),max(y.scratch for y in vals),sum(y.plan for y in vals))


if __name__=="__main__":
    print("part n j N L H runs G seed root-alu root-read deltas delta-alu batches depth")
    print("method ALU read8 write8 scratch8 planB")
    for n in (32,36,40):
        summary(n,True,4,True)
    for n in (32,36,40):
        summary(n,True,1,False)
        summary(n,False,4,False)
    print("OK")
