"""ARMv6 costs and signed final-slot materialization. No timing or guest run."""
from argparse import ArgumentParser
from collections import Counter
from struct import iter_unpack, pack, unpack


def require(ok, message):
    if not ok:
        raise ValueError(message)


def update_cost(d, dual=False):
    require(isinstance(d,int) and 0<=d<2**31, "update count")
    return 10+int(dual)+11*d+2*((d+7)//8) if d else 0


def price(rows, commands, *, source="route", dual=False, slots=256, recipe_bytes=None):
    """rows = (positive, negative, mode, copies). slots is the logical peak."""
    require(source in ("plain","route","ref"), "source")
    require(isinstance(slots,int) and 128<=slots<=512//(1+dual), "logical slots")
    right = (616 if dual else 315)+update_cost(commands,dual)
    recipe = 4*commands if recipe_bytes is None else recipe_bytes
    require(isinstance(recipe,int) and recipe>=0, "recipe bytes")
    m = t = h = g = empty = 0
    for p,n,mode,copies in rows:
        require(isinstance(p,int) and isinstance(n,int) and 0<=p<=128 and 0<=n<=128 and
                (not dual or p+n<=128), "term width")
        require(mode in (0,1,-1) and (source!="plain" or mode==0), "initial mode")
        require(isinstance(copies,int) and copies>=1 and (source=="route" or copies==1), "copies")
        m += copies
        t += p+n
        h += mode!=0
        empty += p+n==0
        g += 1
    require(g>0 and (source!="route" or m<=8192), "row count")
    if source=="plain":
        scan = 4+4*t+(11*m-empty if dual else 15*m)
        extra = 0
    elif source=="route":
        scan = 7+(19 if dual else 22)*g+5*(m-g)+4*t
        extra = 2+2*m
    else:
        scan = 5+(14 if dual else 17)*m+8*h+4*t
        extra = 2*h
    left = recipe+(2-int(dual))*g+extra+2*t
    return dict(right=right,scan=scan,total=right+scan,left=left,table=8*slots*(1+dual),
                terms=t,commands=commands)


def command(x,y,minus,z,dual=False):
    """Input IDs are logical. The encoded fields address physical cells."""
    require(all(0<=v<512//(1+dual) for v in (x,y,z)) and minus in (0,1),"command")
    if dual:
        x,y,minus,z = 2*x,2*y+minus,0,2*z
    return x | (y<<9) | (minus<<19) | (z<<23)


def fields(w):
    """Two shifted ANDs and MOVS #20. The shift carry is bit 19."""
    return (w<<3)&4088, (w>>6)&4088, (w>>19)&1, w>>20


def blocks(count):
    """The leading partial block enters at 8-remaining, then all eight."""
    skip = (-count)&7
    while count > 0:
        yield 8-skip
        count -= 8
        skip = 0


def scalar(sign, a):
    return tuple(sign*x for x in a)


def add(a,b,sign=1):
    out = tuple(x+sign*y for x,y in zip(a,b,strict=True))
    require(all(-32768<=x<=32767 for x in out), "signed halfword bound")
    return out


def program(b, data, peak, dual=False):
    """Use only physical offsets, reading both sources before either write."""
    tab = [None]*(peak*(1+dual))
    for i,row in enumerate(b):
        tab[i*(1+dual)] = row
        if dual:
            tab[2*i+1] = scalar(-1,row)
    for w, in iter_unpack("<I",data):
        x,y,sub,z = fields(w)
        require(not z%8 and (not dual or (not z%16 and not sub)), "store alignment")
        a,other = tab[x//8],tab[y//8]
        require(a is not None and other is not None,"load before definition")
        val = add(a,other,1-2*sub)
        tab[z//8] = val
        if dual:
            require(-32768 not in val, "unrepresentable inverse")
            tab[z//8+1] = scalar(-1,val)
    return tab


def negative_cost(n):
    return 8+6*n+2*((n+7)//8) if n else 0


def replicas(pos, neg, peak, cap):
    """Allocate only requested signs. Unused intermediates can be reclaimed."""
    require(128<=peak<=cap<=512 and all(0<=x<peak for x in pos|neg),"slot range")
    if len(pos)+len(neg)>cap:
        return None
    holes = iter(sorted(set(range(cap))-(pos|neg)))
    inverse = {x:(next(holes) if x in pos else x) for x in sorted(neg)}
    tail = b"".join(pack("<HH",8*x,8*y) for x,y in inverse.items())
    return inverse,tail,max(peak,1+max(inverse.values(),default=-1))


def apply_tail(table, tail):
    for x,y in iter_unpack("<HH",tail):
        require(not (x|y)&7 and table[x//8] is not None, "negation input")
        old = table[x//8]
        require(-32768 not in old,"negation bound")
        table[y//8] = scalar(-1,old)


def best_prefix(r, ops, cap):
    """Track the numbers of live signs after each update of the shared DAG.

    A later command can free a slot, so lack of room for a negative
    replica at a prefix does not rule out subsequent prefixes.
    """
    from trit_joint_basis import operations
    _, match, consume, _ = operations(r,True)
    active = list(r.columns)
    mask = (1<<r.h)-1
    def signs(v):
        return int(bool(v&mask)),int(bool(v>>r.h))
    p,q = map(sum,zip(*map(signs,active)))
    g = len(r.steps)
    m = sum(len(dst) for dst,_ in r.steps)
    t = sum(v.bit_count() for v in active)
    best = None
    for i in range(len(ops)+1):
        if i:
            x,y,minus,z,hits = ops[i-1]
            if max(x,y,z)>=cap:
                break
            a,b = active[x],active[y]
            v = match(a,b,x==y,minus)
            require(v.bit_count()==hits, "DAG mismatch")
            if z==len(active):
                active.append(0)
            for j in {x,y,z}:
                u,w = signs(active[j])
                p,q = p-u,q-w
            active[x],active[y] = consume(a,b,v,x==y,minus)
            require(not active[z],"live slot")
            active[z] = v
            for j in {x,y,z}:
                u,w = signs(active[j])
                p,q = p+u,q+w
            t -= hits
        if p+q<=cap:
            right = 315+update_cost(i)+negative_cost(q)
            scan = 7+19*g+5*(m-g)+4*t
            # Two bytes give the extra count. Both instruction streams
            # precede all halfword metadata and are word aligned.
            left = 4*(i+q)+2+2+2*m+g+2*t
            candidate = (right+scan,left,i,q,t,p)
            best = candidate if best is None else min(best,candidate)
    require(best is not None, "original 128 pairs must fit")
    return best


def replay_final(c,r,trace,cap,selected):
    """Materialize the selected prefix, then check all arithmetic in row order."""
    from trit_joint_basis import materialize
    total,left,d,n,terms,live = selected
    ops = trace[:d]
    lists,peak = materialize(r,ops,True)
    pos = {j for p,_ in lists for j in p}
    neg = {j for _,q in lists for j in q}
    require((len(pos),len(neg))==(live,n),"signed count")
    inv,tail,slots = replicas(pos,neg,peak,cap)
    code = b"".join(pack("<I",command(*op[:4])) for op in ops)
    table = program(c.b,code,slots)
    apply_tail(table,tail)
    counts = []
    last = (0,0,0,0)
    seen = set()
    for (dst,mode),(p,q) in zip(r.steps,lists,strict=True):
        v = scalar(mode,last)
        for j in p:
            v = add(v,table[j])
        for j in q:
            v = add(v,table[inv[j]])
        for i in dst:
            require(i not in seen and c.expected[i]==v,"output")
            seen.add(i)
        last = v
        counts.append((len(p)+len(q),mode,len(dst)))
    from trit_route_words import scan_cost
    require(len(seen)==c.m and sum(t for t,_,_ in counts)==terms,"coverage")
    require(315+update_cost(d)+negative_cost(n)+scan_cost(counts)==total,"cost")
    require(len(code)+len(tail)+4+2*c.m+len(counts)+2*terms==left,"payload")
    return slots


def baseline(r,trace,cap,dual):
    from trit_joint_basis import prefix, materialize
    ops = prefix(trace,cap//(1+dual),dual)
    lists,slots = materialize(r,ops,True)
    rows = [(len(p),len(q),mode,len(dst))
            for (p,q),(dst,mode) in zip(lists,r.steps,strict=True)]
    return price(rows,len(ops),dual=dual,slots=slots)


def compare(c):
    """Return both late-negation plans on the shared mix2 route."""
    from trit_joint_basis import residual, discover
    from trit_joint_review import path
    r = residual(c,path(c))
    trace = discover(r,True)
    out = {}
    for cap in (256,512):
        chosen = best_prefix(r,trace,cap)
        slots = replay_final(c,r,trace,cap,chosen)
        total,left,d,n,terms,live = chosen
        right = 315+update_cost(d)+negative_cost(n)
        out["late"+str(cap//128)] = dict(right=right,scan=total-right,total=total,left=left,
                                        table=8*slots,terms=terms,commands=d,negations=n,
                                        positive_slots=live,groups=len(r.steps))
    return out


def fixtures(verbose=False):
    from trit_joint_basis import residual, discover
    from trit_joint_review import path
    from trit_pilot import cases
    stats = {256:Counter(),512:Counter()}
    for c in cases():
        r = residual(c,path(c))
        trace = discover(r,True)
        for cap,out in stats.items():
            from trit_joint_basis import prefix
            ops = prefix(trace,cap)
            one,two = (baseline(r,trace,cap,dual) for dual in (False,True))
            chosen = best_prefix(r,trace,cap)
            slots = replay_final(c,r,trace,cap,chosen)
            total,left,d,n,terms,live = chosen
            ref = min(one,two,key=lambda q:(q["total"],q["left"]))
            win = total < ref["total"]
            out.update(inputs=1,split=one["total"],dual=two["total"],base=ref["total"],
                       trial=total,left=left,selected=min(ref["total"],total),
                       wins=win,both=win and left<ref["left"],fewer=left<ref["left"],
                       groups=len(r.steps),commands=len(ops),additions=sum(not op[2] for op in ops),
                       first=one["total"]-len(r.steps),small=one["total"]-2*len(r.steps))
            if verbose or win:
                print(c.name,cap,one["total"],two["total"],total,ref["left"],
                      left,d,n,terms,live,slots)
    for cap,values in stats.items():
        require(values["inputs"]==26,"development set")
        print(cap,dict(values))


def listing(source):
    """Assemble from stdin. No generated source or object file is retained."""
    import os
    from subprocess import check_output
    root = check_output(["go","env","GOROOT"],text=True).strip()
    env = dict(os.environ,GOOS="linux",GOARCH="arm",GOARM="6")
    asm = '#include "textflag.h"\n'+source.strip()+"\n"
    out = check_output(["go","tool","asm","-p","fmatrix/internal/indexpanel",
                        "-I",root+"/pkg/include","-S","-o",os.devnull,"/dev/stdin"],
                       input=asm,env=env,text=True)
    data = bytearray()
    for line in out.splitlines():
        parts = line.split()
        if len(parts)<2 or not parts[0].startswith("0x") or len(parts[1])!=2:
            continue
        require(int(parts[0],16)==len(data),"assembly gap")
        for token in parts[1:17]:
            if len(token)!=2 or any(c not in "0123456789abcdef" for c in token):
                break
            data.append(int(token,16))
    return unpack("<%dI"%(len(data)//4),data)


def guard_assembly(kind):
    """The same 127 exit cells catch both unsigned overflows.

    Code sections relative to P use words 0..511 for positive slots, 512
    for the next ADD PC, 516..1023 for exits, and 1024..1535 for negative.
    """
    route = kind!="plain"
    ahead = kind=="ahead"
    end = "RET\n"
    pro = "TEXT ·jointGuard(SB),NOSPLIT,$%d-20\n"%(4 if route else 0)
    args = "MOVW $dst+0(FP),R5\nMOVM.IA (R5),[R0-R4]\nADD R1,R3\n"
    if not route:
        pro += "ADD $2096,R15,R11\n"+args
        header = """row:
MOVBU.W -1(R3),R5
MOVBU.W -1(R3),R12
MOVW $0,R8
MOVW $0,R9
WORD $0xe08ff205
RET
"""
        issue = "MOVHU.P 2(R1),R5\nWORD $0xe18260d5\n"
        plus,minus = "WORD $0xe6188f16\nWORD $0xe6199f17\n","WORD $0xe6188f76\nWORD $0xe6199f77\n"
        jump = "WORD $0xe08bf20c\n"
        emit = """WORD $0xe6bf6078
WORD $0xe6bf7079
MOVW R8->16,R8
MOVW R9->16,R9
MOVM.IA.W [R6-R9],(R0)
SUB.S $1,R4
BNE row
RET
"""
    else:
        if not ahead:
            args = args.replace("MOVM.IA (R5)", "ADD $2112,R15,R8\nMOVM.IA (R5)")
        load = "MOVHU.W -2(R4),R14\n"
        pro += args+"SUB R4,R3,R4\n"+load*ahead
        header = "row:\nMOVHU.P 2(R1),R5\n"+"ADD $2096,R15,R8\n"*ahead+"""MOVBU.W -1(R3),R7
MOVBU.W -1(R3),R9
MOVW.S R5>>15,R6
WORD $0x2616bf7b
WORD $0x2616cf7c
MOVW.NE $0,R11
MOVW.NE $0,R12
WORD $0xe08ff207
RET
"""
        get = "WORD $0xe18260de\n"
        issue = get+load if ahead else load+get
        plus,minus = "WORD $0xe61bbf16\nWORD $0xe61ccf17\n","WORD $0xe61bbf76\nWORD $0xe61ccf77\n"
        jump = "WORD $0xe088f209\n"
        regs = "[R6-R9]" if ahead else "[R6,R7,R9,R14]"
        write = "MOVW.S R5<<19,R5\nADD R5>>15,R0,R5\nMOVM.IA "+regs+",(R5)\n"
        emit = ("WORD $0xe6bf607b\nWORD $0xe6bf707c\n"
                +("MOVW R11->16,R8\nMOVW R12->16,R9\n" if ahead else
                  "MOVW R11->16,R9\nMOVW R12->16,R14\n")
                +write+"BCC next\ncopies:\nMOVHU.P 2(R1),R5\n"+write
                +"BCS copies\nnext:\nCMP R4,R1\n"+("BLS" if ahead else "BLO")+" row\nRET\n")
    # Each reachable invalid instruction is exactly a frame-matched return.
    gap = "WORD $0\n"*3
    return pro+header+(issue+plus)*128+jump+gap+(end+gap)*127+(issue+minus)*128+emit


def guard_check(kind):
    code = listing(guard_assembly(kind))
    plain,ahead = kind=="plain",kind=="ahead"
    start = code.index(0xe08ff205 if plain else 0xe08ff207)+2
    adr = 0 if plain else (7 if ahead else 2)
    require(code[adr]>>12==(0xe28fb if plain else 0xe28f8),"base ADD")
    imm,rotation = code[adr]&255,2*((code[adr]>>8)&15)
    gap = ((imm>>rotation)|(imm<<(32-rotation)))&0xffffffff
    require(gap==(2096 if plain or ahead else 2112),"immediate")
    base = adr+2+gap//4
    require(base==start+516,"shared exit base")
    ret = 0xe28ef000 if plain else 0xe49df008
    require(code[start+512]==(0xe08bf20c if plain else 0xe088f209),"negative jump")
    load,get = 0xe174e0b2,0xe18260de
    issue = (0xe0d150b2,0xe18260d5) if plain else ((get,load) if ahead else (load,get))
    sums = (0xe6188f16,0xe6199f17) if plain else (0xe61bbf16,0xe61ccf17)
    last = start+1536
    require(code[start:start+512] == (issue+sums)*128, "addition cells")
    require(code[start+1024:last] == (issue+tuple(op+0x60 for op in sums))*128,"subtraction cells")
    if not plain:
        require(code[-2]>>24==(0x9a if ahead else 0x3a),"last-position cursor")
        require(code[last+6]==(0xe88503c0 if ahead else 0xe88542c0),"output order")
    valid=0
    for a in range(256):
        first = start+4*a
        for b in range(256):
            second = base+4*b
            if a>128:
                require(code[first]==ret,"positive overflow")
            elif b<127:
                require(code[second]==ret,"negative overflow")
            else:
                p,n = 128-a,255-b
                require(start+512-first==4*p and last-second==4*n,"slot count")
                valid += 1
    require(valid==129**2 and code[-1]==ret,"dispatch coverage")
    row = 4 if plain else 6
    cost = (start-1-row)+1+len(code)-last-1-(0 if plain else 5)
    require(cost==(13 if plain else 21 if ahead else 20),"fixed row cost")
    print("guard",kind,"bytes",len(code)*4,"fixed",row+1,"row",cost,"valid",valid)


def update_assembly(kind):
    """Three ABI0 arguments: table base, instruction base, positive count."""
    code = """TEXT ·jointUpdate(SB),NOSPLIT,$0-12
MOVW $table+0(FP),R3
MOVM.IA (R3),[R0-R2]
"""
    if kind!="tail":
        code += "MOVW $4080,R12\nORR $8,R12\n"
    if kind in ("tail","dual"):
        code += "MOVW $0,R11\n"
    code += "RSB $0,R2,R4\nAND $7,R4\n"
    if kind=="tail":
        code += "ADD R4<<1,R4,R5\nWORD $0xe08ff185\n"
    else:
        code += ("ADD R4<<2,R4,R5\n" if kind=="branch" else "ADD R4<<1,R4,R5\n")
        code += "ADD R4<<3,R5,R5\nWORD $0xe08ff105\n"
    code += "RET\nloop:\n"
    for i in range(8):
        if kind=="tail":
            code += """MOVHU.P 2(R1),R4
MOVHU.P 2(R1),R5
WORD $0xe18060d4
WORD $0xe61b6f76
WORD $0xe61b7f77
WORD $0xe18060f5
"""
            continue
        code += """MOVW.P 4(R1),R3
AND R3<<3,R12,R4
AND R3>>6,R12,R5
WORD $0xe18060d4
WORD $0xe18080d5
"""
        if kind=="dual":
            code += """ADD R3>>20,R0,R4
WORD $0xe6166f18
WORD $0xe6177f19
WORD $0xe61b8f76
WORD $0xe61b9f77
MOVM.IA [R6-R9],(R4)
"""
        else:
            code += "MOVW.S R3>>20,R4\n"
            if kind=="branch":
                code += f"""BCC plus{i}
WORD $0xe6166f78
WORD $0xe6177f79
B store{i}
plus{i}:
WORD $0xe6166f18
WORD $0xe6177f19
store{i}:
"""
            else:
                code += """WORD $0x36166f18
WORD $0x36177f19
WORD $0x26166f78
WORD $0x26177f79
"""
            code += "WORD $0xe18060f4\n"
    return code+"SUB.S $8,R2\nBGT loop\nRET\n"


def update_check(kind):
    code = listing(update_assembly(kind))
    fixed = {"split":10,"dual":11,"tail":8,"branch":10}[kind]
    stride = {"split":11,"dual":11,"tail":6,"branch":13}[kind]
    pc = code.index(0xe08ff185 if kind=="tail" else 0xe08ff105)
    require(pc+2==fixed and len(code)==fixed+1+8*stride+2,"entry length")
    head = (0xe28d3004,0xe8930007)
    if kind!="tail":
        head += (0xe3a0ceff,0xe38cc008)
    if kind in ("tail","dual"):
        head += (0xe3a0b000,)
    head += (0xe2624000,0xe2044007,0xe0845104 if kind=="branch" else 0xe0845084)
    if kind!="tail":
        head += (0xe0855184,)
    require(code[:pc]==head and code[pc+1]==0xe28ef000,"skip encoding")
    start = pc+2
    require(code[-3:]==(0xe2522008,0xcaffffff-(8*stride+2),0xe28ef000),"backedge")
    for i in range(8):
        chunk = code[start+i*stride:start+(i+1)*stride]
        require(chunk==code[start:start+stride],"repeated slot")
        if kind=="tail":
            require(chunk==(0xe0d140b2,0xe0d150b2,0xe18060d4,0xe61b6f76,0xe61b7f77,
                            0xe18060f5),"negation words")
        else:
            require(chunk[:5]==(0xe4913004,0xe00c4183,0xe00c5323,0xe18060d4,0xe18080d5),
                    "both loads before store")
            if kind=="dual":
                require(chunk[5:]==(0xe0804a23,0xe6166f18,0xe6177f19,0xe61b8f76,
                                    0xe61b9f77,0xe88403c0),"dual words")
            else:
                require(chunk[5]==0xe1b04a23 and chunk[-1]==0xe18060f4,"target and write")
                if kind=="branch":
                    require(chunk[6:-1]==(0x3a000002,0xe6166f78,0xe6177f79,0xea000001,
                                           0xe6166f18,0xe6177f19),"add branch")
                else:
                    require(chunk[6:-1]==(0x36166f18,0x36177f19,0x26166f78,0x26177f79),
                            "predicated pair")
    for count in range(1,513):
        r = (-count)&7
        jump = 6*r if kind=="tail" else (5 if kind=="branch" else 3)*r+8*r
        require(pc+2+jump==start+r*stride,"first partial block")
    print("update",kind,"bytes",4*len(code),"fixed",fixed,"slot words",stride)


def ref_check(dual):
    head = """TEXT ·jointBack(SB),NOSPLIT,$0-20
MOVW $dst+0(FP),R5
MOVM.IA (R5),[R0-R4]
ADD R1,R3
MOVW $0,R11
row:
MOVBU.W -1(R3),R5
CMP $128,R5
BHI parent
MOVW $0,R8
MOVW $0,R9
ready:
"""
    guard = "CMP $128,R5\n"
    if not dual:
        guard = "MOVBU.W -1(R3),R12\n"+guard+"CMP.LS $128,R12\n"
    guard += "WORD $0x908ff205\nRET\n"
    slot = "MOVHU.P 2(R1),R5\nWORD $0xe18260d5\n"
    body = (slot+"WORD $0xe6188f16\nWORD $0xe6199f17\n")*128
    if not dual:
        body += "WORD $0xe08ff20c\nRET\n"+(slot+"WORD $0xe6188f76\nWORD $0xe6199f77\n")*128
    more = """WORD $0xe6bf6078
WORD $0xe6bf7079
MOVW R8->16,R8
MOVW R9->16,R9
MOVM.IA.W [R6-R9],(R0)
SUB.S $1,R4
BNE row
RET
parent:
CMP $130,R5
MOVBU.W -1(R3),R6
SUB R6<<4,R0,R6
MOVM.DB (R6),[R6-R9]
WORD $0xe6868818
WORD $0xe6879819
WORD $0x061b8f78
WORD $0x061b9f79
MOVBU.W -1(R3),R5
B ready
"""
    code = listing(head+guard+body+more)
    require(code[:6]==(0xe28d5004,0xe895001f,0xe0833001,0xe3a0b000,0xe5735001,0xe3550080),
            "parent dispatch")
    require(code[6]>>24==0x8a and 8+(code[6]&0xffffff)==len(code)-10, "parent jump")
    require(code[-10:-1]==(0xe3550082,0xe5736001,0xe0406206,0xe91603c0,0xe6868818,
                           0xe6879819,0x061b8f78,0x061b9f79,0xe5735001), "parent load")
    require(code[-1]>>24==0xea and len(code)+1+(code[-1]&0xffffff)-0x1000000==9,"ready")
    require(code.count(0xe18260d5)==128*(2-dual),"reference slots")
    direct = len(code)-10-5-(2-dual)*(512+1)
    for mode in (0,1,-1):
        for t in range(129):
            charge = price([(t,0,mode,1)],0,source="ref",dual=dual)
            require(charge["scan"]==5+direct+(8 if mode else 0)+4*t,"reference charge")
    print("ref", "dual" if dual else "split", "bytes",4*len(code),"direct",direct,"extra",8)


def small():
    from trit_route_words import scan_cost as route
    from trit_split_words import scan_cost as split
    from trit_half_words import scan_cost as half
    from trit_table_words import table_cost
    require((table_cost(0),table_cost(1))==(315,616),"table builder")
    for i in range(513):
        runs = list(blocks(i))
        require(sum(runs)==i and all(1<=k<=8 for k in runs), "block tail")
        require(negative_cost(i)==(8+sum(6*k+2 for k in runs) if i else 0), "negation")
        for dual in (False,True):
            wanted = 10+dual+sum(11*k+2 for k in runs) if i else 0
            require(update_cost(i,dual)==wanted, "update charge")
    for dual in (False,True):
        size = 512//(1+dual)
        for x in range(size):
            for y,z in ((x,x),(size-1-x,x),(0,size-1),(size-1,0)):
                for sub in (0,1):
                    w = command(x,y,sub,z,dual)
                    want = (16*x,16*y+8*sub,0,16*z) if dual else (8*x,8*y,sub,8*z)
                    require(fields(w)==want, "bit fields")
        b = tuple((-128,127,j-64,64-j) for j in range(128))
        ref = list(b)+[None]*(size-len(b))
        trace = ((0,1,True,size-1),(size-1,127,False,127),(127,127,False,127),
                 (126,127,True,126),(126,126,True,0))
        raw = b"".join(pack("<I",command(*op,dual)) for op in trace)
        for x,y,sub,z in trace:
            ref[z] = add(ref[x],ref[y],1-2*sub)
        db = program(b,raw,size,dual)
        require(db[::1+dual]==ref, "aliased update")
        if dual:
            require(all(y==scalar(-1,x) for x,y in zip(db[::2],db[1::2]) if x is not None),
                    "dual update")
    for p in range(129):
        for n in range(129):
            counts = [(p,n,0,1)]
            require(price(counts,0,source="plain")["scan"]==split([(n,p)]),"direct split")
            if p+n<=128:
                require(price(counts,0,source="plain",dual=True)["scan"]==half([(p+n,False)]),
                        "direct dual")
                require(price(counts,0,dual=True)["scan"]==route([(p+n,0,1)]),"route dual")
    for pos in (set(),{2,5},set(range(128))):
        for neg in (set(),{2,4,6},set(range(128))):
            for cap in (128,129,254,255,256):
                a = replicas(pos,neg,128,cap)
                require((a is None)==(len(pos)+len(neg)>cap),"capacity")
                if a is None:
                    continue
                inv,tail,slots = a
                tab = list(b)+[None]*(slots-128)
                apply_tail(tab,tail)
                require(all(tab[x]==b[x] for x in pos),"positive slot")
                require(all(tab[inv[x]]==scalar(-1,b[x]) for x in neg),"negative slot")
    print("physical offsets, overwrite, signed copies, loop tails and scan counts OK")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--verbose",action="store_true")
    cli.add_argument("--asm",action="store_true",help="assemble candidate readers via stdin")
    args = cli.parse_args()
    small()
    if args.asm:
        for kind in ("plain","ahead","route"):
            guard_check(kind)
        for kind in ("split","dual","tail","branch"):
            update_check(kind)
        for dual in (False,True):
            ref_check(dual)
    if args.fixtures:
        fixtures(args.verbose)
