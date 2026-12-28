"""Bound single-parent expansion and audit cheap local policies on Ribbon.

Inputs are local PMM1 frames and the recorded board measurements. This script
does not time a host, emulate an ARM CPU, or use the device.
"""
import argparse
from collections import Counter, defaultdict
from csv import DictReader
from fractions import Fraction
from itertools import product
from statistics import median

from ribbon_oracle import (Decoder, FIXTURES, LINES, PLAIN, REPEAT, RESULTS,
                           decide, pack, unpack_frame)
from unfold_cost import score


def amount(step):
    return score(step.kind,step.n,step.w)


def narrow(rows,limits):
    """Least scan price on a short window, no repeats."""
    prices=[0]
    for j,t in enumerate(rows,1):
        best=prices[-1]+PLAIN[t].scan
        for i in range(j):
            width=max(rows[i:j])
            if width <= min(limits[i:j]):
                best=min(best,prices[i]+LINES[j-i,width,True].scan)
        prices.append(best)
    return prices[-1]


def exception_rows():
    # The outside neighbor on the side of the short row is full width.
    result=set()
    for w in range(3,8):
        result.add((w,w-2,w))
        if w!=6:
            for inside,outside in ((0,0),(1,0),(0,1)):
                if outside and w not in (3,7):
                    continue
                row=(w,w-2,w-inside,w-outside)
                result.update((row,row[::-1]))
    assert len(result)==25
    return frozenset(result)


EXCEPTIONS=exception_rows()


def second(row,pairs):
    """Tight availability capped at two from at most two selectors."""
    if not row or row[-1]<128:
        return 0
    if len(row)>1 and row[-2]>=128:
        return 2
    return 1+int(pairs[row[-1]-128][1]>=128)


def optional(t,allow):
    """A two-open group uses at least three rows, so at most one can fit."""
    one=[v+1 for v in t]
    best=narrow(t,one)
    for i in range(len(t)):
        for j in range(i+3,len(t)+1):
            group=t[i:j]
            if group in allow:
                left=narrow(t[:i],one[:i])
                right=narrow(t[j:],one[j:])
                best=min(best,left+LINES[j-i,max(group),True].scan+right)
    return best


def minimal_exceptions():
    """Verify necessity one witness at a time, as well as sufficiency."""
    need=set()
    count=0
    for n in range(1,5):
        for t in product(range(1,9),repeat=n):
            width=max(t)
            full=LINES[n,width,True].scan
            baseline=narrow(t,[v+1 for v in t])
            if 83*baseline<=89*full:
                continue
            count+=1
            # For the lower witness it is important the full group is
            # itself an optimal unconstrained choice, with all capacities w.
            assert narrow(t,[width]*n)==full
            valid=set()
            for i in range(n):
                for j in range(i+3,n+1):
                    group=t[i:j]
                    w=max(group)
                    if w-min(group)==2 and (j-i)*w-sum(group)<=j-i-1:
                        if 83*optional(t,{group})<=89*full:
                            valid.add(group)
            assert valid & EXCEPTIONS
            if len(valid)==1:
                need |= valid
    assert count==36 and need==EXCEPTIONS
    assert optional((1,3,1,3),EXCEPTIONS)==89
    assert optional((6,8,8),EXCEPTIONS)==129 > LINES[3,8,True].scan==128
    print("exception witnesses",count,"necessary and sufficient",len(need))


def example(t,cap):
    """Disjoint raw supports and a private binary tree on each short row."""
    width=max(t)
    pairs=[]
    rows=[]
    for j,initial in enumerate(t):
        ids=list(range(width*j,width*(j+1)))
        while len(ids)>initial:
            pairs.append(tuple(ids[:2]))
            ids=ids[2:]+[127+len(pairs)]
        rows.append(bytes(ids))
    assert len(set(rows))==len(t) and len(pairs)<=127
    assert all(second(r,pairs)==min(2,width-len(r)) for r in rows)
    return sum(step.scan for step in decide(rows,[min(width,v+cap) for v in t],"expand"))


def certificates():
    """Tight worst-case envelope for k permitted extra selectors per row."""
    cases=0
    worst=[(Fraction(1),(),0,0) for _ in range(8)]
    for n in range(1,5):
        for rows in product(range(1,9),repeat=n):
            cases+=1
            w=max(rows)
            full=LINES[n,w,True].scan
            if full>narrow(rows,(w,)*n):
                continue
            for k in range(8):
                alt=narrow(rows,tuple(t+k for t in rows))
                worst[k]=max(worst[k],(Fraction(alt,full),rows,alt,full))
    assert cases==4680
    assert [x[0] for x in worst]==[Fraction(41,33),Fraction(96,83),
        Fraction(161,151),Fraction(158,151),Fraction(153,151),1,1,1]
    for k,(bound,rows,alt,full) in enumerate(worst):
        assert example(rows,k)==alt and example(rows,8)==full
        print("open-limit",k,bound,rows,alt,full)


def code(t,can):
    # Widths 1..8 use bits 7..0. Above 8 the ordinary format is separate.
    return (128+64*int(can))>>(t-1) if 1<=t<=8 else 0


def mask(row):
    return code(len(row),bool(row) and row[-1]>=128)


def first_width(bits):
    return 9-bits.bit_length()


def aligned(n,w,can):
    # For n=4, all widths are fully packed and increasing with w.
    if can and n<4 and w%4==3 and w<127:
        return w+1
    return w


def local(rows):
    """Exact relative-price partition for an isolated compatible window.

    The pair (t,c) represents widths t through t+c with c in {0,1}.
    Ties prefer a longer first part.
    """
    if not rows:
        return 0,0
    best=None
    for i in range(1,len(rows)+1):
        low=max(t for t,c in rows[:i])
        top=min(t+c for t,c in rows[:i])
        for w in range(low,top+1):
            step=PLAIN[w] if i==1 else LINES[i,w,True]
            rest,_=local(rows[i:])
            trial=amount(step)+rest,-i
            if best is None or trial<best:
                best=trial
    return best[0],-best[1]


def short_index(vals,w):
    """In a compatible window, labels are short, exact or extendable."""
    at=0
    for t,c in vals:
        key=2*(t-w)+1+c
        assert 0<=key<3
        at=3*at+key
    return (w-1)*36+(0 if len(vals)==2 else 9)+at


def short_rules():
    entries=bytearray(72)
    cases=Counter()
    for n in (2,3,4):
        for w in range(1,9):
            choices=[(w,0)]
            if w>1:
                choices.append((w-1,1))
            if w<8:
                choices.append((w,1))
            for vals in product(choices,repeat=n):
                if max(t for t,c in vals)!=w:
                    continue
                cases[n]+=1
                common=min(t+c for t,c in vals)
                bestwidth=aligned(n,w,common>w)
                assert amount(LINES[n,bestwidth,True])==min(
                    amount(LINES[n,t,True]) for t in range(w,common+1))
                price,first=local(vals)
                if n==4:
                    split=min(local(vals[:i])[0]+local(vals[i:])[0] for i in range(1,4))
                    assert first==4 and price==amount(LINES[4,w,True]) and split-price>=2
                    continue
                key=short_index(vals,w)
                byte,shift=key//4,2*(key%4)
                assert not (entries[byte]>>shift)&3
                entries[byte]|=first<<shift
    assert cases==Counter({2:55,3:171,4:511})
    return bytes(entries)


RULES=short_rules()


def simple(rows,block=32, *, protect=True, credit=True, short_only=False):
    """Fast-path design, at most one split per row. No input beyond the block.

    The table encodes *only* the next width-compatible group length. Scanning
    resumes from its end. Unused bytes from previous groups can pay for
    rounding every member of an otherwise equal-length group up by one.
    """
    if any(len(row)==128 for row in rows):
        return [PLAIN[len(row)] for row in rows]
    steps=[]
    for base in range(0,len(rows),block):
        i,end=base,min(len(rows),base+block)
        left=0
        while i<end:
            t=len(rows[i])
            rep=i+1
            if t<=8:
                while rep<min(i+255,end) and rows[rep]==rows[i]:
                    rep+=1
            if rep>=i+2:
                n=rep-i
                width=aligned(1,t,bool(rows[i]) and rows[i][-1]>=128)
                step=REPEAT[n,width]
                left+=n*(t+1)-2-width
            else:
                common=mask(rows[i])
                j=i+1
                if common:
                    while j<min(i+4,end):
                        merged=common&mask(rows[j])
                        if not merged or (protect and j+1<end and rows[j]==rows[j+1]):
                            break
                        common=merged
                        j+=1
                n=j-i
                if n in (2,3):
                    w=first_width(common)
                    vals=tuple((len(r),int(len(r)<8 and r[-1]>=128)) for r in rows[i:j])
                    u=short_index(vals,w)
                    n=(RULES[u//4]>>(2*(u%4)))&3
                    assert n>=1
                if n==1:
                    w=t
                    can=bool(rows[i]) and rows[i][-1]>=128 and (t<8 or not short_only)
                else:
                    w=max(len(r) for r in rows[i:i+n])
                    can=all(len(r)==w and r[-1]>=128 for r in rows[i:i+n])
                width=aligned(n,w,can and (left>0 or not credit))
                step=PLAIN[width] if n==1 else LINES[n,width,True]
                left+=sum(1+len(r) for r in rows[i:i+n])-(1+n*width)
            assert left>=0 or not credit
            steps.append(step)
            i+=n
    return steps


LIMIT=(0,5,7,7,7,8,8,8,8)


def parent_credits(pairs):
    """One byte per old ID or a 128-byte zero table plus one per rule."""
    credits=bytearray(128)
    for x,y in pairs:
        credits.append(min(5,1+credits[x]+credits[y]))
    return credits


def tail_limit(row,credits):
    t=len(row)
    if not 0<t<8:
        return t
    extra=LIMIT[t]-t
    # Ascending IDs put every singleton before every composite. If
    # composites run farther left than this suffix, it already saturates.
    used=min(extra,t)
    assert used<=3
    return min(LIMIT[t],t+sum(credits[v] for v in row[-used:]))


def tail_proof():
    allowed=defaultdict(set)
    for n in range(1,5):
        for t in product(range(1,9),repeat=n):
            w=max(t)
            single=PLAIN[t[0]].scan if n==1 else 10**6
            alternative=min([single]+[narrow(t[:i],(w,)*i)+narrow(t[i:],(w,)*(n-i))
                                       for i in range(1,n)])
            if LINES[n,w,True].scan<alternative:
                for k in t:
                    allowed[k].add(w)
    assert all(allowed[k]==set(range(k,LIMIT[k]+1)) for k in range(1,9))
    for t in range(1,9):
        count=min(t,LIMIT[t]-t)
        assert count<=3
        # Every useful upper endpoint has a strict witness. Construct a row
        # with at most t composites. Credits above five are indistinguishable.
        for a in range(t+1):
            suffix=min(count,a)
            for costs in product(range(1,6),repeat=suffix):
                support=t+sum(costs)
                if a>suffix:
                    assert support>=LIMIT[t]
    # The first two IDs distinguish rows with the same length and last two
    # IDs. Here the three composites are disjoint pairs.
    pairs=[(0,1),(2,3),(4,5)]
    credits=parent_credits(pairs)
    a,b=bytes([6,128,129,130]),bytes([6,7,129,130])
    assert a[-2:]==b[-2:] and [tail_limit(v,credits) for v in (a,b)]==[7,6]
    side=bytes(range(8,15)),bytes(range(15,22))
    vals=[]
    for row in (a,b):
        rows=[side[0],row,side[1]]
        weights=[7,tail_limit(row,credits),7]
        vals.append(sum(s.scan for s in decide(rows,weights,"expand")))
    assert vals==[122,123]
    print("width ceilings",LIMIT[1:],"two-ID counterexample",vals)


def exact(rows,weights,block=32,cap=128,*,pairs=None,limited=False):
    """Independent command-price path using one 8-bit mask per active row.

    Equal-width groups take their smallest attainable width. The best start
    for a terminal repeat is the earliest feasible one (RIBBON_REVIEW).
    """
    if any(len(row)==128 for row in rows):
        return [PLAIN[len(row)] for row in rows]
    output=[]
    for start in range(0,len(rows),block):
        stop=min(len(rows),start+block)
        cost=[0]
        ending=[]
        possible=[]
        run=0
        for i in range(start,stop):
            t=len(rows[i])
            high=min(weights[i],t+cap)
            allowed=((255>>(t-1))&~(255>>high)) if 1<=t<=8 else 0
            if cap==1:
                assert allowed==mask(rows[i])
            if cap==2:
                assert high==t+second(rows[i],pairs)
            possible.append(allowed)
            step=PLAIN[t]
            best=cost[-1]+step.scan
            for n in range(1,min(4,len(possible))+1):
                allowed &= possible[-n]
                if not allowed:
                    break
                w=first_width(allowed)
                if cap==2 and n>1:
                    span=tuple(map(len,rows[i-n+1:i+1]))
                    if w-min(span)>1:
                        if limited and span not in EXCEPTIONS:
                            continue
                        if w*n-sum(span)>n-1:
                            continue
                line=LINES[n,w,True]
                v=cost[-n]+line.scan
                if v<best:
                    step,best=line,v
            run=min(run+1,255) if i>start and rows[i]==rows[i-1] else 1
            if run>=2 and t<=8:
                rep=REPEAT[run,t]
                v=cost[-run]+rep.scan
                if v<best:
                    step,best=rep,v
            assert best>=cost[-1]+3
            cost.append(best)
            ending.append(step)
        j=len(ending)
        back=[]
        while j:
            step=ending[j-1]
            back.append(step)
            j-=step.n
        output.extend(reversed(back))
    return output


def bank_plan(rows,free,one,block=32):
    """Replay cumulative budget with one-open repair on selected blocks."""
    sources=tuple(map(iter,(free,one)))
    answer=[]
    spare=retries=0
    for start in range(0,len(rows),block):
        part=rows[start:start+block]
        available=spare+len(part)+sum(map(len,part))
        for i,source in enumerate(sources):
            n=cost=0
            moves=[]
            while n<len(part):
                s=next(source)
                moves.append(s)
                n+=s.n
                cost+=2+s.w if s.kind=="repeat" else 1+s.n*s.w
            assert n==len(part)
            if i==0:
                repair=cost>available
                retries+=repair
            else:
                assert cost<=available
            if i==int(repair):
                spare=available-cost
                answer.extend(moves)
    assert all(next(s,None) is None for s in sources)
    return answer,retries


def counterexamples():
    # Realizable nonempty rows have three leaves each and private parents.
    h=(2,3,1,3)
    t=(h+(0,))*4+h+(1,3,1,3)
    rows=[]
    pairs=[]
    for i,k in enumerate(t):
        ids=list(range(3*i,3*i+3)) if k else []
        while len(ids)>k:
            pairs.append(tuple(ids[:2]))
            ids=ids[2:]+[127+len(pairs)]
        rows.append(bytes(ids))
    weights=[3 if v else 0 for v in t]
    free=exact(rows,weights)
    one=exact(rows,weights,cap=1)
    bank,retries=bank_plan(rows,free,one)
    assert retries==1 and bank==one
    assert [sum(s.scan for s in v) for v in (bank,free)]==[624,550]
    assert sum(1+s.n*s.w for s in free)==1+len(t)+sum(t)
    # A maximal compatible window can hide a better subsequent one, even
    # with a table that solves each isolated four-row problem exactly.
    rows=[bytes(ids) for ids in ((0,1,2,3),(4,5,128),(8,9,129),(12,13,130),(16,17,18))]
    theirs=(PLAIN[4],LINES[4,3,True])
    ours=simple(rows)
    assert [sum(map(amount,z)) for z in (ours,theirs)]==[214,175]
    assert all(sum(1+s.n*s.w for s in z)<=len(rows)+sum(map(len,rows))
               for z in (ours,theirs))
    print("bank witness",624,550,"five-row table counterexample",214,175)


def metrics(p,steps):
    bill=scan=amount_open=groups=repeat=words=tails=long=0
    i=0
    for step in steps:
        n,w=step.n,step.w
        groups+=1
        count=1 if step.kind=="repeat" else n
        repeat+=int(count<n)
        if step.kind=="cross":
            words+=n*w//4
        else:
            words+=count*(w//4)
            tails+=count*(w%4)
        for j in range(i,i+count):
            t=len(p.rows[j])
            assert t<=w<=p.weights[j] and (t==w or t>0)
            amount_open+=w-t
            long+=int(t>8 and t<w)
        bill+=amount(step)
        scan+=step.scan
        i+=n
    assert i==len(p.rows)
    return Counter(score=bill,scan=scan,left_B=len(p.prefix)+groups+repeat+4*words+tails,
                   opened=amount_open,groups=groups,words=words,tails=tails,long=long)


def fixtures(verbose,verify,rivals):
    if rivals:
        from unfold_bound import blocks
        from unfold_fill import evaluate
        from unfold_online import stream
    with (RESULTS/"sprout/cases.csv").open() as f:
        roster=list(DictReader(f))
    with (RESULTS/"ribbon/plans.csv").open() as f:
        saved={(v["case"],v["method"]):v for v in DictReader(f)}
    assert len(roster)==42
    results=defaultdict(Counter)
    for row in roster:
        case=row["case"]
        p=unpack_frame((FIXTURES/(case+".pmm1")).read_bytes(),row)
        m=len(p.rows)
        budget=len(p.prefix)+m+sum(map(len,p.rows))
        band=row["band"]
        band="piece" if band.startswith("piece") else band if band in ("public","columns") else "other"
        values={}
        credits=parent_credits(p.pairs)
        tail=[tail_limit(v,credits) for v in p.rows]
        assert all(u==(min(LIMIT[len(v)],w) if len(v)<=8 else len(v))
                   for u,v,w in zip(tail,p.rows,p.weights,strict=True))
        global_opt=exact(p.rows,p.weights,m)
        block_opt=exact(p.rows,p.weights)
        assert exact(p.rows,tail,m)==global_opt and exact(p.rows,tail)==block_opt
        one=exact(p.rows,p.weights,cap=1)
        bank,retries=bank_plan(p.rows,block_opt,one)
        variants=[
            ("greedy",decide(p.rows,p.weights,"greedy")),
            ("cross",exact(p.rows,p.weights,m,0)),
            ("expand",global_opt),
            ("one",exact(p.rows,p.weights,m,1)),
            ("free32",block_opt),
            ("one32",one),
            ("bank32",bank),
            ("two32",exact(p.rows,p.weights,cap=2,pairs=p.pairs)),
            ("optional",exact(p.rows,p.weights,cap=2,pairs=p.pairs,limited=True)),
            ("local",simple(p.rows)),
            ("without",simple(p.rows,protect=False)),
            ("open",simple(p.rows,credit=False)),
            ("short",simple(p.rows,short_only=True))]
        if rivals:
            assert bank==blocks(p.rows,p.weights,32,"bank-one")
            variants.append(("regret",list(stream(p.rows,p.weights,"regret"))))
        if verify or rivals:
            decoder=Decoder(p)
        for name,steps in variants:
            q=metrics(p,steps)
            if name=="bank32":
                q.update(retries=retries)
                assert 275*q["scan"]<=312*values["free32"]["scan"]
            if name in ("cross","expand","greedy"):
                source=saved[case,name]
                assert all(int(source[k])==q[k] for k in ("scan","left_B","opened","groups","words","tails"))
            if verify and name in ("expand","one32","bank32","local","optional","open","regret"):
                s,left=pack(p,name,steps)
                decoder.check(left,s)
                assert s["left_B"]==q["left_B"]
                if name=="expand":
                    assert s["sha256"]==source["sha256"]
            if name in ("local","short","without","one32","one","two32","optional","bank32"):
                assert q["left_B"]<=budget
            q.update(over=int(q["left_B"]>budget))
            values[name]=q
        for win in ("one","one32","free32"):
            assert values[win]["scan"]>=values["expand"]["scan"]
        assert values["one32"]["scan"]>=values["optional"]["scan"]>=values["two32"]["scan"]>=values["free32"]["scan"]
        assert 83*values["optional"]["scan"]<=89*values["free32"]["scan"]
        assert 83*values["one"]["scan"]<=96*values["expand"]["scan"]
        if rivals:
            assert values["regret"]["left_B"]<=budget
            assert 49*values["regret"]["scan"]<=61*values["expand"]["scan"]
            for method in ("carry","tiny"):
                v=evaluate(p,method,decoder)
                sig=("score","scan","left_B","groups","filled","work")
                values[method]=Counter({k:v[k] for k in sig})
                values[method].update(saved=int(v["work"]<values["expand"]["scan"]),
                                      spent=int(v["work"]>values["expand"]["scan"]))
        for name,q in values.items():
            q.update(wins=int(q["score"]<values["expand"]["score"]),
                     losses=int(q["score"]>values["expand"]["score"]))
            for tag in (band,"all"):
                results[tag,name].update(q)
        if verbose:
            print("input",case,dict(values["local"]),dict(values["expand"]))
    assert (results["all","bank32"]["scan"],results["all","bank32"]["retries"])==(13745159,12)
    for (tag,name),q in results.items():
        print(tag,name,dict(q))


def allowance():
    """If the product stayed at expand's measured time, how much setup fits?

    This is an algebraic test using both saved series, not the paired raw
    sample verdict. No current setup or product time is supplied here.
    """
    zero=RESULTS.parent/"zero-ram/ribbon"
    with (zero/"timings.csv").open() as f:
        times={(r["case"],r["method"]):r for r in DictReader(f)}
    with (RESULTS/"sprout/cases.csv").open() as f:
        public=[r["case"] for r in DictReader(f) if r["band"]=="public"]
    assert len(public)==14
    for baseline in ("sized","greedy","cross"):
        for r in (1,16,32,64,128):
            headroom=[]
            for key in public:
                ref,exp=times[key,baseline],times[key,"expand"]
                margins=[]
                for i in ("1","2"):
                    setup=1000*float(ref["setup_us"+i])
                    product_r=float(ref["stable_ns"+i])
                    product_e=float(exp["stable_ns"+i])
                    margins.append(((setup+r*product_r)/1.05-r*product_e)/setup)
                headroom.append(min(margins))
            print("allowance",baseline,r,round(median(headroom),5),sum(v>1 for v in headroom))


def trimming():
    # Removing the last row may destroy a group's byte guarantee. Cover its
    # remainder afresh with <=1 extra item per row instead of truncating it.
    gaps={2:[],3:[],4:[]}
    for n in gaps:
        for t in product(range(1,9),repeat=n):
            w=max(t)
            if w-min(t)>2 or n*w-sum(t)>n-1:
                continue
            prior=narrow(t[:-1],[min(w,v+1) for v in t[:-1]])
            gaps[n].append(LINES[n,w,True].scan-prior)
    assert [min(v) for v in gaps.values()]==[12,11,8]


def check():
    certificates()
    tail_proof()
    minimal_exceptions()
    trimming()
    counterexamples()
    for t in range(129):
        for w in range(t,min(t+1,128)+1):
            if t==0 and w:
                continue
            values=sum(1<<(8-v) for v in range(max(t,1),min(w,8)+1))
            assert code(t,w>t)==values
    print("short-rules",len(RULES),"bytes",RULES.hex())


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--verify",action="store_true")
    parser.add_argument("--verbose",action="store_true")
    parser.add_argument("--rivals",action="store_true",help="also compare prefix budget, short lookahead, zero padding")
    args=parser.parse_args()
    if args.check or not args.fixtures:
        check()
    if args.fixtures:
        allowance()
        fixtures(args.verbose,args.verify,args.rivals)
