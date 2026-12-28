"""R25 archival checks. No measurement, benchmark binary, or model files.

Run with python3 -B tools/trit_review_25.py. All ratios are time(B)/time(A).
"""
from collections import Counter, defaultdict
from itertools import product
from statistics import median
import csv
import gzip

from trit_review_23 import LABELS, signed, ROOT, load, medians, rate, runs, summary, verify
from trit_review_24 import against_both, five, restore5, restore6, s8

PREVIOUS = {"duets": 44, "spans": 75, "edge3": 90}
BATCHES = {"carry": 75, "carrylong": 75}
CPAIRS = (("mul",3,8), ("pack",2,6))


def spec(suite):
    if suite == "carry":
        cells = [(m,128) for m in (9,10,11,16,19,20,21,30,40,80,160,320,509,510,512,
                                  1020,1024,1530,1536,2040,2048,3070,3072,4090,4096)]
    else:
        cells = list(product((30,80,509,2040,4090), (256,384,1024,4096)))
        cells += [(m,1024) for m in (16380,65530,131070)] + [(20,65408), (80,65408)]
    return {(m,k,n) for m,k in cells for n in (1,2,4)}


def clocks(row):
    return "%.6f" % row


def frames(suite):
    folder = ROOT / suite
    count = (BATCHES | PREVIOUS)[suite]
    live = suite in BATCHES
    hashes, sizes, groups, total = {}, {}, defaultdict(list), Counter()
    for phase, series, reps in CPAIRS:
        if suite == "edge3" and phase == "pack":
            continue
        for i in range(1, series+1):
            run, rows, counts = runs(folder, phase, i, count, reps, hashes, sizes)
            total["intervals"] += rows
            total.update(counts)
            for case,g in run.items():
                shape = tuple(map(int, case.split("-")[-1].split("x")))
                groups[phase,shape].append(g)
    assert len(hashes)==count
    if not live:
        return hashes, groups, sizes
    assert set(hashes) == spec(suite)
    for shape in hashes:
        m,k,n = shape
        q,r = divmod(m,10)
        assert sizes[shape,"carry"] == (2*q*k+r*(k//4), n*k if n>1 and q else 0)
        assert sizes[shape,"alias"] == sizes[shape,"auto"]
        methods = {"alias","auto","carry","dense",second(shape)}
        other = "span" if n==4 else "balanced" if k==128 else None
        if other:
            methods.add(other)
            assert sizes[shape,other] == (m*k//4, 4*k if n==4 else 0)
        for phase,series,_ in CPAIRS:
            assert len(groups[phase,shape])==series
            assert all(methods==set(g[0,0]) for g in groups[phase,shape])
    def source(row):
        shape = tuple(map(int,row["case"].split("-")[-1].split("x")))
        return shape, groups[row["phase"],shape]
    for tab in ("times", "comparisons", "paired"):
        seen = set()
        for row in load(folder,tab):
            shape, batch = source(row)
            phase = row["phase"]
            verify(row, case="%s-%dx%dx%d" % (suite,*shape))
            if tab=="paired":
                a,b = row["method"],row["reference"]
                key = phase,shape,a,b
                verify(row, **rate(batch,a,b))
            else:
                i = int(row["series"])
                g = batch[i-1]
                if tab=="times":
                    a = row["method"]
                    obs = [z[a] for z in g.values()]
                    t = ["%.4f" % median(col) for col in zip(*(s for _,s in obs))]
                    key = phase,shape,i,a
                    left,work = sizes[shape,a]
                    verify(row, left_B=left, work_B=work, samples=len(obs),
                           flags=sum(x for x,_ in obs), wall_ns=t[0], thread_ns=t[1], cpu_ns=t[2])
                else:
                    b = row["reference"]
                    raw, clean, pairs = medians(g,"auto",b)
                    key = phase,shape,i,b
                    verify(row,candidate="auto",clean_pairs=pairs)
                    for j,clock in enumerate(("wall","thread","cpu")):
                        verify(row, **{clock:clocks(raw[j]),
                                       clock+"_clean":clocks(clean[j]) if pairs else ""})
            assert key not in seen
            seen.add(key)
            total[tab] += 1
    contrasts = defaultdict(list)
    for row in load(folder,"paired"):
        contrasts[row["phase"],row["n"],row["method"],row["reference"]].append(row)
    for tab in ("summary","matched"):
        keys = set()
        for row in load(folder,tab):
            key = row["phase"],row["n"],row["method"],row["reference"]
            assert key in contrasts and key not in keys
            keys.add(key)
            cells = contrasts[key]
            raw, kept, clean, *labels = summary(cells).split()
            verify(row,cases=len(cells),all_wall=raw,clean_wall=clean,
                   **dict(zip(LABELS,labels)))
            if tab=="matched":
                verify(row,matched_cases=len(cells)-int(labels[-1]),matched_wall=kept)
            total[tab] += 1
        assert keys == set(contrasts)
    print(suite,dict(total))
    return hashes,groups,sizes


def second(shape):
    _,k,n=shape
    return ("pinned" if k==128 else "vec8") if n==1 else "tile8"


def raw_veto(groups,a,b):
    # A failed all-observation test cannot be repaired by filtering.
    return any(min(medians(g,a,b)[0])<=1.05 for g in groups)


def bench(suite, data):
    _, groups, sizes = data
    for n in (1,2,4):
        subset = {shape:g for (ph,shape),g in groups.items() if ph=="mul" and shape[2]==n}
        refs = ("dense", second(next(iter(subset))))
        assert len(subset)==25
        print(suite,n)
        for ref in (*refs, "auto", "span" if n==4 else "balanced"):
            if ref not in next(iter(subset.values()))[0][0,0]:
                continue
            scores = {key:rate(g,"carry",ref) for key,g in subset.items()}
            whole = [t for (m,k,n),t in scores.items() if m%10==0]
            print(" ",ref,summary(list(scores.values())),"bulk",summary(whole))
        wins, joint, unvetoed, eligible = [], [], [], []
        for shape,g in sorted(subset.items()):
            labels = [rate(g,"carry",b)["result"] for b in refs]
            if all(t=="faster" for t in labels):
                wins.append(shape[:2])
            if "insufficient" not in labels:
                eligible.append(shape[:2])
            if not any(raw_veto(g,"carry",b) for b in refs):
                unvetoed.append(shape[:2])
            joint.append((shape[:2],against_both(g,"carry",refs)))
        print("  both",wins, "eligible", len(eligible),"raw intact", unvetoed)
        print("  paired",summary([v for _,v in joint]),[k for k,v in joint if v["result"]=="faster"])


def overlap(new,old):
    lines, timings = [], []
    for (newname,(hh,g,s)),(oldname,(h0,g0,s0)) in product(new.items(),old.items()):
        shared = sorted(set(hh)&set(h0))
        if not shared:
            continue
        print(newname,oldname,len(shared))
        for shape in shared:
            assert hh[shape] == h0[shape]
            k = ("mul",shape)
            common = set(g[k][0][0,0]) & set(g0[k][0][0,0])
            assert all(s[shape,a]==s0[shape,a] for a in common)
            cand = "span" if shape[-1] == 4 else "balanced"
            for method in (cand,"dense",second(shape)):
                def wall(records):
                    return median(median(x[method][1][0] for x in batch.values())
                                  for batch in records)
                timings.append(wall(g[k])/wall(g0[k]))
            for ref in ("dense",second(shape)):
                r1,r2 = rate(g0[k],cand,ref),rate(g[k],cand,ref)
                lines.append((shape,ref,r1,r2))
    print("pairs",len(lines),Counter((r["result"],t["result"]) for _,_,r,t in lines))
    print("Shared per-implementation R24/R23 median time",len(timings),
          min(timings),median(timings),max(timings),sum(x>1.05 for x in timings))
    assert len(lines)==52
    delta=[max(float(x["raw"])/float(y["raw"]),float(y["raw"])/float(x["raw"]))-1 for _,_,x,y in lines]
    print("Overlap relative difference median and maximum",median(delta),max(delta))
    print("Changed decisions",[(shape,b,x["raw"],y["raw"]) for shape,b,x,y in lines
          if x["clean"] and y["clean"] and x["result"]!=y["result"]])


def bounds(suite, phase, series):
    """Clock agreement and the two control observations from each interval."""
    out = defaultdict(lambda:defaultdict(dict))
    with gzip.open(ROOT/suite/f"{phase}{series}.csv.gz","rt") as f:
        for r in csv.DictReader(f):
            shape = tuple(int(r[h]) for h in ("m","k","n"))
            pair,d = int(r["pair"]),int(r["pass"])
            u,v = sorted(int(r[h]) for h in ("pre_ns","post_ns"))
            ok = all(95*int(r["wall_ns"]) <= 100*int(r[h]) <= 105*int(r["wall_ns"])
                     for h in ("thread_ns","cpu_ns"))
            out[shape][pair,d][r["method"]] = (u,v,int(r["probe_reps"]),ok)
    return out


def flags(g, check, methods):
    """Evaluate an entire two-method or three-method reversed pair at once."""
    for j in range(len(g)//2):
        touched = [(d,a) for d in (0,1) for a in methods]
        group = [check[j,d][a] for d,a in touched]
        assert len({x[2] for x in group}) == 1  # common probe repetitions
        lo = min(x[0] for x in group)
        hi = max(x[1] for x in group)
        local = all(x[3] for x in group) and 10*hi <= 11*lo
        absolute = not any(g[j,d][a][0] for d,a in touched)
        yield absolute,local


def filtered(batch, checks, a, refs):
    keys = (a,*refs)
    kept, joint, dist = [], [], Counter()
    for g,check in zip(batch,checks):
        labels = list(flags(g,check,keys))
        dist.update(labels)
        kept.append({order:{name:(not labels[order[0]][1], values)
                           for name,(_,values) in row.items()} for order,row in g.items()})
        joint.append({order:{name:(not all(labels[order[0]]), values)
                            for name,(_,values) in row.items()} for order,row in g.items()})
    return (against_both(batch,a,refs),against_both(kept,a,refs),
            against_both(joint,a,refs),dist)


def sensitivity(suite, data):
    by_n = defaultdict(list)
    checks = defaultdict(list)
    for phase, series, _ in CPAIRS:
        for i in range(1,series+1):
            for shape,table in bounds(suite,phase,i).items():
                checks[phase,shape].append(table)
    for (phase,shape),g in data[1].items():
        m,k,n = shape
        for a,refs in [("alias",("auto",)), ("carry",("dense",second(shape)))] + [
                ("carry",(b,)) for b in ("auto","dense",second(shape),"balanced","span")
                if b in g[0][0,0]]:
            by_n[phase, n, a, "+".join(refs)].append((shape,filtered(g,checks[phase,shape],a,refs)))
    return by_n



def local_report(suite,data):
    lm=sensitivity(suite,data)
    for phase in ("mul","pack"):
        for idx,scope in enumerate(("original","local","intersection")):
            neg=[v[idx] for (p,n,a,b),items in lm.items() if p==phase and a=="alias"
                 for shape,v in items]
            print(suite,phase,"alias",scope,summary(neg))
    for (phase,n,a,ref),records in sorted(lm.items()):
        if phase!="mul" or a=="alias":
            continue
        v=[vals for _,vals in records]
        common=[r for r in v if r[0]["clean"] and r[1]["clean"]]
        counts=sum((z[3] for z in v),Counter())
        assert sum(counts.values())==600
        same=[clocks(median(float(r[i]["clean"]) for r in common)) for i in range(2)]
        print(suite,n,ref,"eligible",*[sum(bool(r[i]["clean"]) for r in v) for i in range(3)],
              "same shapes",len(common),*same,"L",summary([r[1] for r in v]),
              "pairs both/global/local/neither",*[counts[i] for i in product([True,False],repeat=2)])
        if "+" in ref:
            print("   joint local wins",sorted(t[:2] for t,r in records if r[1]["result"]=="faster"))
    if suite=="carrylong":
        target=(2040,384,2)
        old,loc,_,dist=dict(lm["mul",2,"alias","auto"])[target]
        assert old["result"]=="insufficient" and loc["result"]=="slower"
        g=data[1]["mul",target]
        s=[(row["alias"][1][0],row["auto"][1][0]) for group in g for row in group.values()]
        assert sum(x>y for x,y in s)==47
        assert all(group[i,0]["alias"][1][0]*group[i,1]["alias"][1][0]>
                   group[i,0]["auto"][1][0]*group[i,1]["auto"][1][0]
                   for group in g for i in range(8))
        print("Alias exceptional shape",target,old,loc,dist)



def carry84(a):
    p = sum(v*w for v,w in zip(a,(1,3,9,27,84)))
    x,y = s8(-3*p),s8(85*p)
    h = (x+y)//2
    j = (h-p)//2
    z = j//4
    return p,x,y,s8(y+83*z),s8(z+3*x)


def restore84(v):
    p,x,b,c,d = v
    h,j = (x+b)//2, ((x+b)//2-p)//2
    z = j//4
    assert (x+b,h-p,j)==(2*h,2*j,4*z)
    return tuple(signed(t)>>8 for t in (p+3*b,z-h-3*c,c-3*d,d-z-3*x,x+3*p))


def projections():
    words = set()
    for a in product((-1,0,1),repeat=5):
        values = carry84(a)
        words.add(values[0])
        for t in (*range(-128,128),-128*65408,127*65408):
            assert restore84([v*t for v in values]) == tuple(v*t for v in a)
    assert len(words)==243 and max(map(abs,words))==124


def six(a):
    x=sum(v*w for v,w in zip(a,(81,27,9,3,1)))
    z=-((256*x+121)//243)
    return [s8(z*3**d) for d in range(6)]


def overlap_rows():
    # Distinct synthetic rows. Replay the last ten rows at the high end
    # in a fresh even/odd grouping, reusing the original packed right.
    for m,n in product((18,19,28,29),(4,6,8)):
        k=128
        a=[[((i+31)*(j+17)**2//23+i+j)%3-1 for j in range(k)] for i in range(m)]
        b=[[s8(-128+37*j+71*h) for h in range(n)] for j in range(k)]
        w=[b[t+j][h] for t in range(0,k,8) for h in range(n) for j in range(8)]
        goal=[[sum(v*y for v,y in zip(row,col)) for col in zip(*b)] for row in a]
        for project, back in ((five,lambda v:restore5(v,False)),
                              (six,lambda v:restore6(v,False)),(carry84,restore84)):
            out=[[None]*n for _ in range(m)]
            hits=0
            for start in [*range(0,m//10*10,10),m-10]:
                for side in range(2):
                    seq=[project([a[start+side+2*d][t] for d in range(5)]) for t in range(k)]
                    for h in range(n):
                        v=[sum(s*w[(t&~7)*n+8*h+(t&7)] for t,s in enumerate(col))
                           for col in zip(*seq)]
                        for j,value in enumerate(back(v)):
                            i=start+side+2*j
                            if out[i][h] is not None:
                                assert out[i][h]==value
                                hits+=1
                            out[i][h]=value
            assert out==goal and hits==(10-m%10)*n


def wide():
    from trit_wide_five import price as five_price
    from trit_wide_six import price as six_price
    from trit_wide_short import price as short_price
    from trit_wide_pack import price as prepare
    from trit_vector import price as four
    from trit_vector_one import price as two
    projections()
    overlap_rows()
    # Distinguish extraction and MACs, left and right loads, and the loop.
    for m,k,n in product((*range(1,42),79,80,81,509), (128,256,1024,65408), (4,6,8)):
        g,r=divmod(m,10)
        q,h=n//2,k//32
        a,b=five_price(m,k,n),six_price(m,k,n)
        short=short_price(m,k,n)
        assert short["total"]-a["total"] == int(g>0) + g*h*int(n==8)
        for key in ("a_read","b_read","write","table","left","b_load"):
            assert a[key]==b[key]==short[key]
        assert a["left"]==2*g*k+r*k//4 and a["table"]==n*k*bool(g)
        assert (a["a_read"],a["b_read"],a["write"])==(2*k*g,n*k*g,40*n*g)
        if not g:
            assert a["total"]==b["total"]==0
            continue
        for prices,factor,body,outer in (
                (a,5,7,10+20*q), (b,6,5,{4:41,6:58,8:74}[n])):
            loads=prices["a_load"]+prices["b_load"]
            fixed=9 if factor==5 else {4:12,6:11,8:8}[n]
            assert prices["mac"]==factor*q*4*h*g
            assert prices["total"]==fixed+g*(outer+h*(4*body+2))+loads+prices["mac"]
        delta = (3-9*g if n==4 else 2+g*(4*h-12) if n==6 else -1+g*(11*h-16))
        assert b["total"]-a["total"]==delta
        f,s=prepare(g*10,k,n,True),prepare(g*10,k,n,False)
        assert f["right"]==s["right"]
        assert s["pack"]-f["pack"]==2+20*g*h
    from trit_span_wide import price as span
    for n in (4,6,8):
        m,k=80,128
        a,b,c=five_price(m,k,n),six_price(m,k,n),span(m,k,n)
        rhs=prepare(m,k,n)["right"]
        delta=a["a_read"]+a["b_read"]-c["a_read"]-c["b_read"]
        assert delta=={4:8,6:14,8:-20}[n]*k
        print("m80 k128 n",n,"P87,6,span",a["total"]+rhs,b["total"]+rhs,c["total"],
              "array byte difference",delta)
    for n,r in product((4,6,8),(8,9)):
        def end(k):
            v=four(r)["total"]
            if n==6:
                v+=two(r,2)["total"]
            if n==8:
                v*=2
            return (v*(k//128),five_price(10,k,n)["total"],six_price(10,k,n)["total"],short_price(10,k,n)["total"])
        for k in range(128,65409,128):
            native,x,y,z=end(k)
            assert (max(x,y,z)<native)==((n,r,k)!=(4,8,128))
        print("Tail n,r",n,r,"old,new5,new6,new84 at K=128 and 1024",end(128),end(1024))


def main():
    wide()
    new={s:frames(s) for s in BATCHES}
    for name,data in new.items():
        bench(name,data)
        local_report(name,data)
    overlap(new,{s:frames(s) for s in PREVIOUS})


if __name__ == "__main__":
    main()
