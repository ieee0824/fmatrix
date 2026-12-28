"""Independent model for internal/trittail. Synthetic panels only, no execution timings."""
from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from functools import lru_cache
from hashlib import sha256
from pathlib import Path
from struct import pack
from subprocess import check_call, check_output, run
from tempfile import TemporaryDirectory
import os
import re


ROOT = Path(__file__).resolve().parents[1]
METHODS = ("direct","masks","four","five")
TRI = (0,12,26,47,106,270)
BIN = (0,12,20,28,37)


@dataclass(frozen=True)
class Group:
    first: int
    width: int
    offset: int
    origin: int
    mask: bool = False
    shared: bool = False

    @property
    def length(self):
        return (2 if self.mask else 3)**self.width


@lru_cache(maxsize=None)
def partition(k,tableBytes,mode):
    assert 1<=k<=127 and tableBytes in (2048,4096) and mode in METHODS
    width = 5 if mode=="five" else 4
    if mode=="direct":
        return (tuple(Group(j,min(4,k-j),0,0) for j in range(0,k,4)),)
    passes = []
    groups = []
    free = 0
    # Try one group at a time. Only the very last may share an arbitrary
    # origin and switch from ternary to two binary subset reads.
    col = 0
    while col<k:
        n = min(width,k-col)
        binary = mode=="masks"
        share = mode=="four" and len(groups)%3!=0
        start = free-int(share)
        origin = groups[-1].origin if share else start
        g = Group(col,n,start,origin,binary)
        if 8*(g.offset+g.length)>tableBytes:
            if col+n==k and n<=4 and not binary and 8*(free-1+2**n)<=tableBytes:
                g = Group(col,n,free-1,free-1,True,True)
            else:
                assert groups
                passes.append(tuple(groups))
                groups,free = [],0
                continue
        assert g.offset+g.length-g.origin<=256
        groups.append(g)
        free = g.offset+g.length
        col += n
    return tuple(passes+[tuple(groups)])


def stage_cost(mode,n,previous,final,mixed):
    """Return dispatch including RET, then positions per row."""
    if mode=="masks":
        return 10,10*n+8+2*previous+2*final
    order = (3,6,1,2) if mixed else (3,6,1,2,4,5,7)
    dispatch = 2*min(order.index(n)+1,len(order)-1)
    setup = 15+2*(mode=="five")+mixed+dispatch
    check = 1+int(not mixed and n in (1,2,3,6))
    reads = 3*n-1+7*mixed
    return setup+check+1, reads+2*previous+(2 if final else 1)+2


def direct_cost(k):
    tail = k%4
    fixed = 17+(0,3,4,7)[tail]
    per_row = 15+24*(k//16)+11*((k>>3)&1)+6*((k>>2)&1)+5*(tail!=0)
    return fixed,per_row


@lru_cache(maxsize=None)
def params(k,tableBytes,mode):
    stages = partition(k,tableBytes,mode)
    stride = sum(map(len,stages))
    build = terms = fixed = per_row = right = slots = mixed = 0
    if mode=="direct":
        fixed,per_row = direct_cost(k)
    else:
        for i,groups in enumerate(stages):
            mix = groups[-1].shared
            mixed += mix
            for g in groups:
                slots = max(slots,g.offset+g.length)
                build += g.length-g.shared
                right += (BIN[g.width]+3*g.shared) if g.mask else TRI[g.width]
                terms += 1+g.mask
            x,y = stage_cost(mode,len(groups)-mix,i>0,i==len(stages)-1,mix)
            fixed += x
            per_row += y
    assert stride<=(k+3)//4 and slots*8<=tableBytes
    return stride,slots,terms,len(stages),build,right,fixed,per_row,mixed


def price(m,k,tableBytes,mode=None):
    """m rows, 1..127 columns, tableBytes in {2048,4096}. Optional forced comparator."""
    assert 1<=m<=4096
    if mode is None:
        def key(x):
            stride,slots,_,_,_,right,fixed,slope,_ = params(k,tableBytes,x)
            return right+fixed+m*slope,stride,slots
        mode = min(METHODS,key=key)
    stride,slots,terms,p,build,right,fixed,slope,mixed = params(k,tableBytes,mode)
    scan = fixed+m*slope
    rhs = k*4 if mode!="direct" else 4*(k%4)+16*(k//4)*m
    return dict(mode=mode,left=m*stride,table=slots*8,terms=terms*m,passes=p,build=build,
                read=8*m*(p-1),write=8*m*(p+1),score=right+scan,mixed=mixed,
                right=right,scan=scan,rhs=rhs,table_read=8*(terms*m+mixed),
                table_write=8*build,peak=stride,total=right+scan)


def symbol(xs,g,mode):
    if mode=="direct":
        return sum((x%4)<<(2*i) for i,x in enumerate(xs))
    if g.mask:
        return sum(1<<(j+4*(x<0)) for j,x in enumerate(xs) if x)
    q = sum((x%3)*3**i for i,x in enumerate(xs))
    return q+g.offset-g.origin if q else 0


def encode(rows,tableBytes,mode=None):
    """Public byte oracle in pass order, row order, then group order."""
    m,k = len(rows),len(rows[0])
    assert all(len(row)==k and set(row)<={-1,0,1} for row in rows)
    mode = mode or price(m,k,tableBytes)["mode"]
    return bytes(symbol(row[g.first:g.first+g.width],g,mode)
                 for groups in partition(k,tableBytes,mode) for row in rows for g in groups)


def dot(xs,b):
    return tuple(sum(x*row[i] for x,row in zip(xs,b,strict=True)) for i in range(4))


def add(x,y,sign=1):
    return tuple(a+sign*b for a,b in zip(x,y,strict=True))


def verify(rows,b,tableBytes,mode=None):
    """Rebuild from the physical word indices, including overwritten temporary zeroes."""
    m,k = len(rows),len(rows[0])
    cost = price(m,k,tableBytes,mode)
    mode = cost["mode"]
    data = encode(rows,tableBytes,mode)
    assert len(data)==cost["left"]<=m*((k+3)//4)
    zero = (0,0,0,0)
    t = [None]*(cost["table"]//8)
    partial = [zero]*m
    cursor = created = lookups = 0
    for groups in partition(k,tableBytes,mode):
        if mode!="direct":
            for g in sorted(reversed(groups),key=lambda x:x.shared):
                r = 2 if g.mask else 3
                seed = t[g.offset] if g.shared else zero
                for j in range(int(g.shared),g.length):
                    weights = tuple((0,1,-1)[(j//(r**d))%r] for d in range(g.width))
                    v = dot(weights,b[g.first:g.first+g.width])
                    t[g.offset+j] = add(v,seed)
                    created += 1
        for i,row in enumerate(rows):
            z = partial[i]
            for g in groups:
                q = data[cursor]
                cursor += 1
                if mode=="direct":
                    xs = tuple((0,1,2,-1)[(q>>(2*j))&3] for j in range(g.width))
                    v = dot(xs,b[g.first:g.first+g.width])
                elif g.mask:
                    v = add(t[g.offset+(q&15)],t[g.offset+(q>>4)],-1)
                    lookups += 2
                else:
                    v = t[g.origin+q]
                    lookups += 1
                z = add(z,v)
                assert max(map(abs,z))<=128*k
            partial[i] = z
    assert (cursor,created,lookups)==(len(data),cost["build"],cost["terms"])
    assert all(x==dot(row,b) for x,row in zip(partial,rows))
    return data


def listing():
    """Read source-level A64 assembly with expanded macros. No target execution."""
    root = Path(check_output(["go","env","GOROOT"],text=True).strip())
    text = check_output(["go","tool","asm","-S","-I",str(root/"pkg/include"),"-o",os.devnull,
                         "internal/trittail/native_arm64.s"],cwd=ROOT,text=True,
                        env=dict(os.environ,GOOS="linux",GOARCH="arm64"))
    code = {}
    for line in text.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            code[name] = []
            continue
        row = re.match(r"\s*0x([0-9a-f]+)\s+\d+\s+\(.+?\)\s+(\S+)\s*(.*)",line)
        if not row or row[2] in ("TEXT","FUNCDATA","PCDATA"):
            continue
        assert int(row[1],16)==4*len(code[name]), (name,row[1])
        code[name].append((row[2],tuple(row[3].split(", "))))
    return code


def trace(code,name,**args):
    """Follow scalar control only; count leaves and operand bytes by source register."""
    reg = Counter()
    counts = Counter()
    pc = 0
    eq = False
    while True:
        op,x = code[name][pc]
        pc += 1
        counts["commands"] += 1
        assert counts["commands"]<100000, "unexpected loop"
        target = False
        if op=="RET":
            break
        if op=="MOVD":
            a,b = x
            if "(FP)" in a:
                reg[b] = args.get(a.split("+")[0].split("(")[0],0)
            else:
                reg[b] = reg[a]
        elif op in ("LSR","AND"):
            a,b,c = x
            v = int(a[1:])
            reg[c] = reg[b] >> v if op=="LSR" else reg[b] & v
        elif op=="CMP":
            eq = reg[x[1]]==int(x[0][1:])
        elif op=="SUBS":
            reg[x[1]] -= int(x[0][1:])
            eq = reg[x[1]]==0
        elif op in ("BEQ","BNE"):
            target = (op=="BEQ")==eq
        elif op in ("CBZ","CBNZ"):
            target = (op=="CBZ")== (reg[x[0]]==0)
        elif op in ("TBZ","TBNZ"):
            target = (op=="TBZ")==((reg[x[1]] & (1<<int(x[0][1:])))==0)
        elif op=="JMP":
            target = True
        elif op in ("MOVBU","MOVBU.P","VLD1R.P"):
            counts["left"] += 1
        elif op in ("FMOVS","MOVWU"):
            counts["rhs"] += 4
        elif op=="FLDPQ.P":
            counts["rhs"] += 32
        elif op in ("FMOVQ","FMOVQ.P","FSTPQ","FSTPQ.P","FSTPD","FMOVD","FMOVD.P"):
            size = {"FMOVD":8,"FMOVQ":16,"FSTPQ":32,"FSTPD":16}[op.split(".")[0]]
            if name=="scan":
                key = "write" if x[0].startswith("F") else (
                    "read" if "(R1)" in x[0] else "table_read")
            elif name=="directRows":
                key = "write" if x[0].startswith("F") else "rhs"
            else:
                key = "table_read" if "(R0)" in x[0] else "table_write"
            counts[key] += size
        else:
            assert op.startswith("V") or op=="ADD", (op,x)
        if target:
            pc = int(x[-1])//4
    return counts


def audit_code():
    code = listing()

    @lru_cache(maxsize=None)
    def cost(name,*params):
        return trace(code,name,**dict(params))

    def add(name,**kw):
        return cost(name,*kw.items())

    variants = set()
    for m in (1,3):
        for k in range(1,128):
            for cap in (2048,4096):
                for mode in METHODS:
                    hist = Counter()
                    stages = partition(k,cap,mode)
                    if mode=="direct":
                        hist += add("directRows",m=m,k=k)
                    else:
                        for p,groups in enumerate(stages):
                            mixed = groups[-1].shared
                            for g in groups:
                                if g.mask:
                                    hist += add("makeSubsets",width=g.width,shared=int(g.shared))
                                else:
                                    hist += add("makeTernary",width=g.width)
                            flags = (int(p>0)+2*(p+1==len(stages))+4*(mode=="five")+8*(mode=="masks"))
                            extra = groups[-1].offset if mixed else 0
                            variants.add((len(groups)-mixed,flags,extra))
                            hist += add("scan",m=m,count=len(groups)-mixed,flags=flags,extra=extra)
                    row = price(m,k,cap,mode)
                    for key in ("left","rhs","read","write","table_write","table_read","commands"):
                        want = row["score" if key=="commands" else key]
                        assert hist[key]==want, (m,k,cap,mode,key,hist[key],want)
    print("A64", {k:len(v) for k,v in code.items()},len(variants),"scan control variants")


def samples(m,k):
    choices = (-1,0,1)
    rows = tuple(tuple(((-1,1,0)[i] if i<3 and m>3 else
                        choices[((i*43+71*j)^(i*j+21))%3]) for j in range(k)) for i in range(m))
    b = tuple((-128,127,(73*j)%256-128,127 if j&1 else -128) for j in range(k))
    return rows,b


def audit_data(go=False):
    payload = bytearray()
    count = 0
    widths = (1,2,3,4,5,14,15,16,27,28,63,64,65,125,126,127)
    shapes = {(17,k) for k in range(1,128)}
    shapes.update((m,k) for m in (1,2,3,511,512,513) for k in widths)
    for m,k in sorted(shapes):
        rows,b = samples(m,k)
        for cap in (2048,4096):
            stats = price(m,k,cap)
            data = verify(rows,b,cap)
            if go:
                payload.extend(pack("<6I",m,k,cap,METHODS.index(stats["mode"]),stats["table"],stats["score"]))
                payload.extend(sha256(data).digest())
                for mat in (rows,b):
                    payload.extend(v&255 for row in mat for v in row)
            count += 1
    print(count,"synthetic panels, selected plans",flush=True)
    if go:
        with TemporaryDirectory() as tmp:
            exe = Path(tmp)/"tail.test"
            check_call(["go","test","-c","-o",str(exe),"./internal/trittail"],cwd=ROOT)
            run([str(exe),"-test.run","^TestOracle$"],input=payload,check=True,
                env=dict(os.environ,FMATRIX_TAIL=str(count)))


def regions(k,cap):
    """Compute all integer breakpoints of four affine scores on m in 1..4096."""
    lines = [(price(1,k,cap,name)["total"],price(2,k,cap,name)["total"]) for name in METHODS]
    changes = {1,4097}
    for i,(a,b) in enumerate(lines):
        for c,d in lines[:i]:
            slope = b-a-d+c
            if slope:
                q = 1+(c-a)//slope
                changes.update(x for x in (q,q+1) if 1<=x<=4096)
    result = []
    for m in sorted(changes-{4097}):
        choice = price(m,k,cap)["mode"]
        if not result or result[-1][1]!=choice:
            result.append((m,choice))
    return result


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--go",action="store_true",help="check digests, sizes, policy and exact products in Go")
    cli.add_argument("--rows",type=int,default=512)
    args = cli.parse_args()
    audit_code()
    for cap in (2048,4096):
        selected = Counter()
        for k in range(1,128):
            starts = regions(k,cap)
            for i,(m,kind) in enumerate(starts):
                stop = starts[i+1][0] if i+1<len(starts) else 4097
                selected[kind] += stop-m
        assert sum(selected.values())==4096*127
        print(cap,"bytes",dict(selected))
        print("k mode left table build passes terms right scan total")
        for k in (1,2,3,4,5,14,15,16,27,28,63,64,65,125,126,127):
            p = price(args.rows,k,cap)
            print(k,*(p[key] for key in "mode left table build passes terms right scan total".split()))
    audit_data(args.go)


if __name__=="__main__":
    main()
