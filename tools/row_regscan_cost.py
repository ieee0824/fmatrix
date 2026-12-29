"""Separate the analytical row costs from measured call/dispatch overhead."""
from math import gcd

from armprobe.report import require
from row_compact import read
from row_regscan_arm import ROOT


def loop(g):
    # Two and four are the previously measured duo kernels. Elsewhere,
    # one LDRD initializes the accumulator and G-1 need two SADD16 each.
    byte = 3*g+2*(g-1)+7+((g-1) if g>4 else 0)
    span = 4//gcd(g,4)
    word = byte-3*g/4-2+2/span+(g==4)
    if not 5<=g<=10:
        return span,byte,word,word,word,0,0
    # A turn block must finish on the same side of all table boundaries.
    block = max(span,2)
    hops = (g-1)//4
    # A word straddling a row boundary may be fetched twice. Count runs
    # of word numbers along each address-order walk independently.
    seq = [(i*g+j)//4 for i in range(block)
           for j in (range(g) if i%2==0 else reversed(range(g)))]
    loads = 1+sum(a!=b for a,b in zip(seq,seq[1:]))
    extra = loads*4/block-g
    stack = hops*4+4/block
    turn = 2*g+2*(g-1)+5+(g-4)+hops+(loads+3)/block
    # Ten lookups, nine packed additions, three words, mask change,
    # store, one marker test and branch per two rows.
    wide = (20+18+3+1+5+1) if g==10 else turn
    return span,byte,word,turn,wide,extra,stack


def model(g,m):
    span,byte,word,turn,wide,extra,stack = loop(g)
    def rows(n,price):
        return (m-m%n)*price+m%n*byte
    block = max(span,2) if 5<=g<=10 else span
    orig = (6*g+10)*m
    costs = dict(original=orig,bytes=byte*m,pad=byte*m,word=rows(span,word),
                 turn=rows(block,turn),wide=m*wide if g==10 else rows(block,wide))
    return costs,extra*(m-m%block),stack*(m-m%block)


def overhead(g,m):
    # Differences in entry/return, switch arms, masks and tail calls
    # fitted to this one compiled guest. These are NOT ISA constants.
    first = [0,10,4,11,3,6,6,8,-5,21,21,21,21,21,21,23,13][g]
    pad = first+4
    def tail(span):
        return (30 if g==1 else 35 if g==3 else 24+2*g) if m%span else 0
    span = 4//gcd(g,4)
    if g in (2,4):
        word = turn = wide = pad+(11 if g==2 else 7)
    else:
        main = pad+68+5*(span==2)
        word = main+tail(span)
        if 5<=g<=10:
            turn = main+{1:15,2:10,4:12}[span]+tail(max(2,span))
        else:
            turn = word+(2 if g<=3 else 5)
        wide = 10+2*(m%2) if g==10 else turn+2
    return dict(original=0,bytes=first,pad=pad,word=word,turn=turn,wide=wide)


def verify():
    plans = [p for p in read(ROOT/"plans.csv") if p["method"]=="prefix16"]
    data = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
    seen = set()
    for p in plans:
        c,g,m = p["case"],int(p["parts"]),int(p["m"])
        seen.add(g)
        def diff(a,b,key):
            return int(data[c,a][key])-int(data[c,b][key])
        costs,extra,stack = model(g,m)
        fixed = overhead(g,m)
        for name,value in costs.items():
            require(value==int(value),"fractional loop")
            delta = diff(name,"original","insns")
            require(delta==value-costs["original"]+fixed[name],f"{c} {name} {delta} instructions")
        # Eight groups use a byte cleanup only in turn when m is odd.
        # This adds a second call and a stack spill relative to word.
        cleanup = 36 if g==8 and m%2 else 0
        require(diff("turn","word","stack_read_B")==stack+cleanup,c+" stack traffic")
        require(diff("turn","word","read_B")==stack+cleanup+extra,c+" total reads")
    require(len(plans)==46 and seen==set(range(1,17)),"coverage")
    print(len(plans),"cases, table counts",min(seen),"through",max(seen))
    print("G,word_span,byte,word,turn,wide,extra_ID_B,extra_stack_B")
    for g in sorted(seen):
        print(g,*loop(g),sep=",")


if __name__=="__main__":
    verify()
