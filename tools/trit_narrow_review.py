"""R19: compare trit kernels with a bounded row and an explicit output-traffic price.

No target execution, time samples, or inputs outside the development 26.
"""
from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from fractions import Fraction
from hashlib import sha256
from itertools import combinations
from struct import iter_unpack, pack

import trit_block_review as prior
from trit_book_review import cost, grouped, tables
from trit_pilot import cases, make, require

BYTE = dict(byte2="plain2", bytedual2="pdual2", byte4="plain4", bytedual4="pdual4")
CAPS = (2048,4096)


def dictionary(c,program,dual,slots):
    """Rebuild row masks and symbolic signed supports from physical R16 updates."""
    refs = [(sum((x==1)<<i for i,x in enumerate(col)),
             sum((x==-1)<<i for i,x in enumerate(col))) for col in zip(*c.rows)]
    atoms = [(1<<j,0) for j in range(128)]
    tab = list(c.b)
    refs.extend([(0,0)]*(slots-128))
    for word, in iter_unpack("<I",program):
        x,y,z,sub = word&511,(word>>9)&511,word>>23,(word>>19)&1
        if dual:
            require(not x&1 and not z&1 and not sub,"dual destinations")
            x,y,z,sub = x//2,y//2,z//2,y&1
        require(not word&(1<<18|7<<20),"reserved bits")
        require(x!=y and max(x,y)<len(atoms) and z<slots and z<=len(atoms),"operands")
        px,nx = refs[x]
        py,ny = refs[y][::1-2*sub]
        pos,neg = px&py,nx&ny
        refs[x] = px^pos,nx^neg
        refs[y] = (py^pos,ny^neg)[::1-2*sub]
        require(not any(refs[z]) and (pos|neg),"dead destination")
        refs[z] = pos,neg
        u,v = atoms[x]
        p,n = atoms[y][::1-2*sub]
        require(not (u|v)&(p|n),"disjoint update")
        atom = u|p,v|n
        value = tuple(a+(1-2*sub)*b for a,b in zip(tab[x],tab[y]))
        require(max(map(abs,value))<=16384,"table lanes")
        if z==len(atoms):
            atoms.append(atom)
            tab.append(value)
        else:
            atoms[z],tab[z] = atom,value
    require(len(tab)==slots,"peak slots")
    nlists = (1 if dual else 2)*(1+(slots*(1+dual)>256))
    rows = [[bytearray() for _ in range(nlists)] for _ in range(c.m)]
    for j,masks in enumerate(refs):
        for sign,bits in enumerate(masks):
            addr = (2*j+sign) if dual else j
            group = addr//256 if dual else 2*(addr//256)+sign
            while bits:
                low = bits&-bits
                rows[low.bit_length()-1][group].append(addr&255)
                bits ^= low
    return rows,atoms,tab


def fallback_packet(a,rows):
    """Keep compact row lists. When too long, use a direct two-bit mask."""
    packet = bytearray()
    for row,lists in zip(a,rows,strict=True):
        if len(lists)+sum(map(len,lists))>32:
            for j in range(0,128,4):
                packet.append(sum(1<<(2*h+(x<0)) for h,x in enumerate(row[j:j+4]) if x))
        else:
            for k,part in enumerate(lists):
                packet.append((192 if not k else 0) | (31-len(part)))
                packet.extend(part)
    return bytes(packet)


def decode_fallback(c,packet,atoms,tab,dual):
    """Only the dense arm uses the input B. Never read a consumed old slot."""
    physical = len(tab)*(1+dual)
    lists = (1 if dual else 2)*(1+(physical>256))
    at = long = peak = terms = 0
    scan = 4
    for r in range(c.m):
        start = at
        pos = neg = 0
        total = [0]*4
        if packet[at]>=192:
            for k in range(lists):
                head = packet[at]
                n = 31-(head&31)
                require(head>>5==(6 if k==0 else 0),"short length")
                at += 1
                for x in packet[at:at+n]:
                    addr = 256*(k if dual else k//2)+x
                    j,negative = (addr//2,addr%2) if dual else (addr,k%2)
                    p,q = atoms[j][::1-2*negative]
                    require(not (pos|neg)&(p|q),"disjoint final supports")
                    pos |= p
                    neg |= q
                    for u,val in enumerate(tab[j]):
                        total[u] += (1-2*negative)*val
                at += n
                terms += n
            scan += 15+4*(lists-1)+2*(physical>256)+5*(at-start-lists)
        else:
            long += 1
            for j in range(128):
                pair = (packet[at+j//4]>>(2*(j%4)))&3
                require(pair!=3,"ternary escape")
                if pair:
                    pos |= (pair==1)<<j
                    neg |= (pair==2)<<j
                    for u,val in enumerate(c.b[j]):
                        total[u] += (3-2*pair)*val
            scan += 944
            at += 32
        peak = max(peak,at-start)
        require(1<=at-start<=32 and tuple(total)==c.expected[r],"outputs")
        require(all(((pos>>j)&1)-((neg>>j)&1)==x for j,x in enumerate(c.rows[r])),
                "all coefficients")
    require(at==len(packet),"packet end")
    return dict(peak=peak,dense=long,scan=scan,terms=terms)


def book_stream(program,rows,dual):
    """Four complete IDs grow up. Tail IDs follow header bytes at the high end."""
    lo,hi = bytearray(program),bytearray()
    for parts in rows:
        if dual:
            order = range(len(parts))
        else:
            order = (1,3,2,0) if len(parts)==4 else (1,0)
        for k in order:
            body = parts[k]
            end = len(body)//4*4 if len(body)>=8 else 0
            lo.extend(body[:end])
            hi.append((131 if end else 255)-len(body))
            hi.extend(body[end:])
    return bytes(lo+hi[::-1])


def fallback(c,metadata,base,frame,check=None,digest=None):
    out = {}
    for label,old in BYTE.items():
        q,control = metadata[old],base[old]
        dual,slots,t = (int(q[field]) for field in ("dual","slots","terms"))
        prog = frame[old][0]
        rows,atoms,tab = dictionary(c,prog,dual,slots)
        require(sum(sum(map(len,row)) for row in rows)==t,"source widths")
        if digest is not None:
            digest.update(book_stream(prog,rows,dual))
        if check is not None:
            check[label] = byte_form(c,rows,dual,control,len(prog))
        packet = fallback_packet(c.rows,rows)
        v = decode_fallback(c,packet,atoms,tab,dual)
        v.update(left=len(prog)+len(packet),table=control["work_B"],right=control["build"],
                 total=control["build"]+v["scan"],passes=1,read=0,write=16*c.m)
        if v["dense"]<c.m and v["left"]<=32*c.m:
            if not v["dense"]:
                # Same four-instruction guarded list header, even the first
                # one. The dense branch and the extra marker are absent.
                v["scan"] -= 2*c.m
                v["total"] -= 2*c.m
            key = "hybrid-" if v["dense"] else "short-"
            out[key+label] = v
    return out


def source():
    panels,roster = tables()
    by_case = grouped(roster)
    require(len(panels)==26,"development only")
    for c,p in zip(cases(),panels,strict=True):
        require(p["case"]=="book-"+c.name[5:] and int(p["m"])==c.m,"source order")
        items = by_case[p["case"]]
        old = {key:cost(p,items[key]) for key in prior.NAMES}
        frame = prior.compact_frame(p,items)
        yield c,items,old,frame

def byte_form(c,rows,dual,control,program_size):
    """Count instructions independently with the R19 row decomposition."""
    lens = [list(map(len,row)) for row in rows]
    m,lists = c.m,len(lens[0])
    wide = int(control["work_B"]>2048)
    require(lists==(2-dual)*(1+wide),"byte banks")
    t = sum(map(sum,lens))
    q = sum(n//4 for row in lens for n in row if n>=8)
    groups = sum(n>=8 for row in lens for n in row)
    # 5T minus three instructions saved for each group of four.
    scan = 12+(10+3*(1-dual)+2*wide+5*lists)*m+6*groups+5*t-3*q
    build = control["build"]
    return dict(left=program_size+lists*m+t,peak=lists+max(map(sum,lens)),
                table=control["work_B"],terms=t,passes=1,read=0,write=16*m,
                total=scan+build,scan=scan,right=build)


@dataclass(frozen=True)
class Price:
    name: str
    total: int
    left: int
    table: int
    peak: int
    extra: int

    def fits(self,m,cap,policy):
        require(policy in ("free","30","32","strict"),"left budget")
        if self.table>cap:
            return False
        if policy=="free":
            return True
        if self.left>m*(30 if policy=="30" else 32):
            return False
        return policy!="strict" or self.peak<=32


def model(name,v,m):
    p = v["passes"]
    r = v.get("read",8*m*(p-1))
    w = v.get("write",8*m*(p+1))
    require(v["total"]==v["scan"]+v["right"] and min(p,r+1,w-16*m+1)>0,name)
    return Price(name,v["total"],v["left"],v["table"],v["peak"],r+w-16*m)


def old_profiles(c,items,old,local):
    result = []
    for name,q in old.items():
        parent = int(items[name]["refs"]) if name in ("ref2","ref4") else 0
        result.append(Price(name,q["total"],q["left_B"],q["work_B"],local[name],16*parent))
    from trit_block_sparse import compare as skip
    from trit_block_codec import price
    from trit_walk_words import compare as walk
    from trit_mask_words import compare as mask
    for k,v in {**mask(c),**skip(c),**walk(c)}.items():
        if k!="walkbig":
            result.append(model(k,dict(v,peak=32),c.m))
    for k in ("tri2","tri4","delta2","delta4"):
        q = price(k,c.m)
        result.append(model(k,dict(q,peak=q["left"]//c.m),c.m))
    return result


def choose(pool,rate=0):
    """At a positive-rate tie take the smaller traffic (right-hand choice)."""
    if rate is None:
        return min(pool,key=lambda x:(x.extra,x.total,x.left,x.table))
    require(rate>=0,"nonnegative output charge")
    return min(pool,key=lambda x:(x.total+x.extra*rate,
                                  x.extra if rate else 0,x.left,x.table))


def envelope(pool):
    """List (rate, plan) for intervals beginning at rate, excluding isolated ties at 0."""
    ordered = sorted(pool,key=lambda p:(-p.extra,p.total,p.left,p.table))
    hull = []
    for v in ordered:
        if hull and v.extra==hull[-1][1].extra:
            continue
        while hull:
            bound,w = hull[-1]
            x = Fraction(v.total-w.total,w.extra-v.extra)
            if x>bound:
                break
            hull.pop()
        hull.append((x if hull else Fraction(0),v))
    for i,(start,v) in enumerate(hull):
        end = hull[i+1][0] if i+1<len(hull) else None
        require(choose(pool,(start+end)/2 if end else start+1)==v,"hull interior")
        if i:
            require(choose(pool,start)==v,"hull boundary")
    return hull


def eligible(rows,m,cap,policy):
    return [x for x in rows if x.fits(m,cap,policy)]


def scenarios():
    """One order for exact positive rates and the named limiting cases."""
    return 0,Fraction(1,16),Fraction(1,4),Fraction(1,2),1,2,None


def checked(name,v,m,independent):
    for field,val in independent.items():
        require(v[field]==val,f"{name} {field} {v[field]} != {val}")
    return model(name,v,m)

def five_estimate(m,big):
    """R18 four-row schedule of full width five, including the last three trits."""
    q,r = divmod(m,4)
    passes = 13 if big else 26
    saves = 29*m if big else 49*(2*q+r)+6*m
    return 18596+6+102*m+26*(q+r)+saves+passes*(16+2*(q+r))


def escape_estimates(c,hint):
    """Direct, fixed hint and row-by-row tradeoffs for the same proposed parents."""
    direct = ref = old = 0
    left = compact = peak = cpeak = 0
    dense = rdense = 0
    gains = {}
    rows = prior.bitrows(c)
    for i,(d,) in enumerate(iter_unpack("<H",hint)):
        x,y = rows[i]
        count = (x|y).bit_count()
        size = min(32,1+count)
        peak = max(peak,size)
        left += size
        dense += count>31
        row = 16+5*count if count<=31 else 54+7*count
        direct += row
        if d:
            require(1<=d<=min(i,256),"proposed parent")
            a,b = rows[i-d]
            t = (x^a).bit_count()+(y^b).bit_count()
            if t<count and t<=30:
                copy = 10 if not t else 19+5*t
                di = row-copy
                dl = size-2-t
                require(di>0 and dl>=0,"parent tradeoff")
                n,z = gains.get(di,(0,0))
                gains[di] = (n+1,z+dl)
                ref += copy
                old += 23+5*t
                compact += t+2
                cpeak = max(cpeak,t+2)
                continue
        old += (21+5*count) if count<=31 else 813
        ref += row
        compact += size
        cpeak = max(cpeak,size)
        rdense += count>31
    require(len(hint)==2*c.m,"hints")
    def val(left,scan,peak,refs,dense):
        return dict(peak=peak,scan=scan+5,right=616,total=scan+621,passes=1,
                    left=left,table=2048,read=16*refs,write=16*c.m,refs=refs,dense=dense)
    plain = val(left,direct,peak,0,dense)
    refs = sum(n for n,z in gains.values())
    fixed = val(compact,ref,cpeak,refs,rdense)
    # Every available choice fits the strict 32 B limit. Sort by the benefit
    # per 16 output bytes. Parent choices do not change subsequent outputs.
    sweep = []
    for gain,(count,ld) in sorted(gains.items()):
        ref += gain*count
        compact += ld
        refs -= count
        if refs:
            sweep.append(Price(f"adjust-{gain}",621+ref,compact,2048,32,16*refs))
    require((ref,compact,refs)==(direct,left,0),"fixed and manual switches")
    return {"escape":plain,"escaperef":fixed},sweep,old+620


def simple_check():
    # The only long record uses column 0 alone and 31 other columns.
    # The program rewrites slot 0 with 0+1, so dispatching that record
    # through the new slot would add a column that the row never requested.
    a = [(1,1)+(0,)*126,(1,0)+(1,)*31+(0,)*95]
    c = make("hybrid-small","small",a,517)
    prog = pack("<I",1<<9)
    # The update may not consume the first column of the exceptional row.
    # Such a command would have been rejected by the R16 planner.
    try:
        dictionary(c,prog,False,128)
    except ValueError:
        pass
    else:
        raise ValueError("live overwrites must fail")
    # Also consume 0 and 1 in the exceptional row. The dense decoder must
    # still add the original B[0] and B[1], not their sum followed by B[1].
    c = make("hybrid-good","small",[a[0],(1,)*33+(0,)*95],519)
    rows,atoms,tab = dictionary(c,prog,False,128)
    v = decode_fallback(c,fallback_packet(c.rows,rows),atoms,tab,False)
    require(v["dense"]==1 and v["peak"]==32 and v["terms"]==1,"escape dispatch")

    # A one-ID gain never increases left size. Its arithmetic saving is
    # two instructions with the counted parent path and costs 16 read bytes.
    c = make("ref-boundary","small",[(1,)+(0,)*127,(1,1)+(0,)*126],521)
    ref,_,_ = escape_estimates(c,pack("<HH",0,1))
    direct,parent = [model(k,r,c.m) for k,r in ref.items()]
    require(parent.total==direct.total-2 and parent.left==direct.left and
            envelope([parent,direct])==[(0,parent),(Fraction(1,8),direct)],"parent tie")

    # Include parallel lines, collinear corners, three-way ties and
    # solutions that are efficient but do not win for any linear penalty.
    from itertools import product
    lines = tuple(Price(str(i),a,4,2048,2,b) for i,(a,b) in enumerate(product(range(1,4),repeat=2)))
    for subset in combinations(lines,5):
        hull = envelope(subset)
        points = {Fraction(0)}
        for a,b in combinations(subset,2):
            if a.extra!=b.extra:
                q = Fraction(b.total-a.total,a.extra-b.extra)
                if q>0:
                    points.add(q)
        for q in sorted(points):
            line = next(x for r,x in reversed(hull) if q>=r)
            key = lambda x: x.total+q*x.extra
            require(key(line)==min(map(key,subset)),"exact lower envelope")
    separation()
    print("small checks passed")

def five_asm(m,big):
    """Independent R19 stage, eight-row group and tail accounting."""
    q,r = divmod(m,8)
    p = 12 if big else 25
    build = 25*629+73
    fixed = 20+6*(p+1)+p*(8+5+3)+9+4*big
    after_test = (7+2*big)*p+(p if big else 1)
    if q:
        fixed += after_test
    if r:
        fixed += after_test
    bulk = 59+11*79 if big else 24+24*44
    tail = 10+11*13 if big else 6+24*9
    return build+fixed+q*bulk+r*tail+(13+4*big)*m


def sign_asm(m,mixed,big):
    if mixed:
        positions = (102 if big else 116)*m
        fixed = 132 if big else 228
        build = 12*218+8*413
    else:
        positions = (169 if big else 173)*m
        fixed = 25 if big else 47
        build = 32*78
    return build+fixed+positions


def separation():
    """Check the forced lower-hull ordering for every supported m."""
    from trit_signs import price as signs
    from trit_five import price as five
    low,high = 10**9,-10**9
    for m in range(1,4097):
        q,r = divmod(m,8)
        h = int(q!=0)+int(r!=0)
        d2,d4 = 3250+217*m,3210+198*m
        w2,w4 = 7287+204*m,7123+169*m
        f2,f4 = five_asm(m,False),five_asm(m,True)
        require(f2==16383+148*m+87*r+176*h and f4==16101+133*m+37*r+120*h,
                "short 5-trit forms")
        require((f2,f4)==tuple(five(key,m)["total"] for key in ("five2","five4")),"five price")
        require(all(sign_asm(m,k>=2,k%2)==signs(m,k)["total"] for k in range(4)),"sign price")
        low = min(low,7*w2-5*d2-2*f2)
        high = max(high,10*w4-7*d4-3*f4)
    require((low,high)==(752,-109),"traffic separation")
    print("separation",low,high)


def profiles(details=False,mixed=False):
    from trit_bytebook import compare as book, EXPECTED
    from trit_escape import compare as esc
    from trit_five import compare as five
    from trit_signs import compare as signs
    digest = sha256()
    for c,items,base,frame in source():
        local = prior.per_row(c,items,frame)
        old = old_profiles(c,items,base,local)
        generated = {}
        trial = fallback(c,items,base,frame,generated,digest)
        tested = [model(k,v,c.m) for k,v in trial.items()]
        expected = prior.reduced_bytes(c,items,base,local)
        measured = book(c)
        prices = [checked(k,measured[k],c.m,v) for k,v in generated.items()]
        for k,r in BYTE.items():
            if "u8-"+r in expected:
                require(expected["u8-"+r]["left"]==measured[k]["left"] and
                        expected["u8-"+r]["peak"]==measured[k]["peak"],"compaction")
        direct,adjust,prev = escape_estimates(c,frame["ref2"][1])
        act = esc(c)
        prices.extend(checked(k,act[k],c.m,v) for k,v in direct.items())
        for name,v in five(c).items():
            banks = int(name[-1])//2
            prices.append(checked(name,v,c.m,dict(
                left=26*c.m,table=1944*banks,peak=26,terms=26*c.m,total=five_asm(c.m,banks==2),
                passes=26//banks,read=8*c.m*(26//banks-1),write=8*c.m*(26//banks+1))))
        if all(0 not in row for row in c.rows):
            for k,v in signs(c).items():
                is67,big = k.startswith("signs67"),k[-1]=="4"
                passes = (4 if big else 7) if is67 else (1 if big else 2)
                size = 20 if is67 else 16
                prices.append(checked(k,v,c.m,dict(left=size*c.m,peak=size,
                    passes=passes,terms=(20 if is67 else 32)*c.m,total=sign_asm(c.m,is67,big),
                    table=4096 if big else 2048,read=8*c.m*(passes-1),
                    write=8*c.m*(passes+1))))
        predictions = {k:expected["u8-"+r]["total"] for k,r in BYTE.items() if "u8-"+r in expected}
        predictions.update(escaperef=prev,five2=five_estimate(c.m,False),five4=five_estimate(c.m,True))
        if all(0 not in row for row in c.rows):
            for cap in CAPS:
                predictions[f"signs67{cap//1024}"] = prior.signed_design(c.m,cap)[0]
        if details:
            for p in prices:
                print("case",c.name,p.name,p.total,p.left,p.table,p.peak,p.extra,predictions.get(p.name,"-"))
            for p in tested:
                v = trial[p.name]
                print("trial",c.name,p.name,p.total,p.left,p.peak,v["dense"])
        alph = []
        if mixed:
            from trit_alphabet import compare as alphabet
            for k,v in alphabet(c).items():
                if k.startswith("abStrict"):
                    alph.append(model(k,v,c.m))
        yield c.name,c.m,old,prices,tested,adjust,predictions,alph
    print("book digest",digest.hexdigest())
    require(digest.hexdigest()==EXPECTED,"ordered 104 physical byte streams")

def analyze(panels,details=False):
    results = {}
    compare = {}
    switches = Counter()
    def add(key,x):
        z,w = results.setdefault(key,(Counter(),Counter()))
        z.update(total=x.total,left=x.left,extra=x.extra,n=1)
        w[x.name] += 1
    for name,m,old,new,test,adj,predictions,alph in panels:
        for x in new:
            if x.name in predictions:
                a = predictions[x.name]
                compare.setdefault(x.name,Counter()).update(before=a,after=x.total,
                                                           lower=int(a>x.total),cases=1)
        for cap in CAPS:
            for mode in ("free","32","30","strict"):
                base = eligible(old,m,cap,mode)
                pool = base+eligible(new,m,cap,mode)
                prev,now = choose(base),choose(pool)
                require(now.total<=prev.total,"expanded roster")
                add((cap,mode,"R18"),prev)
                add((cap,mode,"R19"),now)
                switches[cap,mode,"changed"] += int(now.total<prev.total)
                switches[cap,mode,"both"] += int(now.total<prev.total and now.left<prev.left)
                if mode!="strict":
                    continue
                brief = pool+eligible([x for x in test if x.name.startswith("short-")],m,cap,mode)
                both = brief+eligible([x for x in test if x.name.startswith("hybrid-")],m,cap,mode)
                add((cap,mode,"short"),choose(brief))
                add((cap,mode,"hybrid"),choose(both))
                h = envelope(pool)
                if name=="trit-uniform-509" and cap==2048:
                    hard = choose([x for x in pool if x.extra<=160*m])
                    require(hard.name=="walk2" and all(x!=hard for _,x in h),"hard vs linear")
                    print("hard",name,hard)
                if details:
                    print("pick",name,cap,prev.name,prev.total,now.name,now.total,now.left,now.extra,
                          choose(brief).name,choose(brief).total,choose(both).name,choose(both).total)
                    if len(h)>1:
                        print("break",name,cap," ".join(f"{l}={v.name}" for l,v in h))
                for rate in scenarios():
                    x = choose(pool,rate)
                    y = choose(pool+adj,rate)
                    add((cap,"charge",str(rate)),x)
                    add((cap,"adjust",str(rate)),y)
                    if alph:
                        z = choose(pool+eligible(alph,m,cap,mode),rate)
                        add((cap,"alphabet",str(rate)),z)
    for k,stat in compare.items():
        print("plan",k,dict(stat))
    for k,(count,win) in sorted(results.items()):
        print("selected",*k,dict(count),dict(win))
    print("versus R18",dict(switches))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--detail",action="store_true")
    cli.add_argument("--alphabet",action="store_true")
    args = cli.parse_args()
    if args.check:
        simple_check()
    if args.fixtures:
        analyze(profiles(args.detail,mixed=args.alphabet),args.detail)
    elif not args.check:
        cli.print_help()
