"""Verify interval compression, transition ties and an ordered streaming lower bound."""
from itertools import product,groupby
from argparse import ArgumentParser
from armprobe.report import require
from row_switch23_arm import COST, ROOT, solve
from row_order import output

E,P,B = range(3)


def direct(bits,fee):
    # Leave impossible states out entirely. Rank paths by the current
    # cost and, on ties, by staying and then the previous state's label.
    dp = {s:0 for s in range(3)}
    back = []
    for bit in bits:
        next_dp,prev = {},{}
        for j,c in enumerate(COST[bit]):
            if c is not None:
                v,_,prev[j] = min((x+fee*(i!=j),i!=j,i) for i,x in dp.items())
                next_dp[j] = v+c
        back.append(prev)
        dp = next_dp
    j = min(dp,key=lambda i:(dp[i],i))
    path = []
    for prev in back[::-1]:
        path.append(j)
        j = prev[j]
    return path[::-1]


def bridge(i,j,z,fee):
    # Delete the common 74z. Resolve a tie by the final predecessor,
    # then the predecessor at the beginning of the zero run.
    return min(((i!=s)*fee+z*rate+(s!=j)*fee,s!=j,s,s!=i,i)
               for s,rate in enumerate((0,16,2)))


def two(bits,fee):
    spans = [(bit,sum(1 for _ in group)) for bit,group in groupby(bits)]
    if not any(bits):
        return [E]*len(bits)
    start = spans.pop(0)[1] if spans[0][0]==0 else 0
    tail = spans.pop()[1] if spans[-1][0]==0 else 0
    n = spans[0][1]
    # Also remove 90 per positive quartet.
    cost = {P:min(start*16,fee), B:min(start*2,fee)+n*9}
    links = []
    for q in range(1,len(spans),2):
        z,h = spans[q][1],spans[q+1][1]
        after,link = {},{}
        for j in (P,B):
            v,_,s,_,i = min((cost[i]+c,*tie) for i in (P,B)
                             for c,*tie in [bridge(i,j,z,fee)])
            after[j] = v+9*h*(j==B)
            link[j] = (i,s)
        require(link[P][0]<=link[B][0],"reversed predecessors")
        links.append((link,z,h))
        cost = after
    if tail:
        _,s,_,j = min((cost[i]+(s!=i)*fee+tail*r,s,s!=i,i)
                      for i in (P,B) for s,r in enumerate((0,16,2)))
        path = [s]*tail
    else:
        j = min(cost,key=lambda i:(cost[i],i))
        path = []
    for link,z,h in reversed(links):
        nxt,s = link[j]
        path.extend([j]*h+[s]*z)
        j = nxt
    path.extend([j]*n+[j if start*(16 if j==P else 2)<=fee else E]*start)
    return path[::-1]


def compare(bits,fee):
    path = direct(bits,fee)
    require(two(bits,fee)==path and solve(bits,"dp"+str(fee))==path,"different paths")
    switches = shorts = 0
    for i,x in enumerate(path):
        switches += int(i>0 and x!=path[i-1])
        shorts += int(not bits[i] and x!=P)
        if fee>=8:
            require(switches<=shorts,"prefix overrun")
    return path


def hard(scale,n):
    A = [0]*(5*scale)+[1]*(6*scale)
    C = [0]*(14*scale)+[1]*(4*scale)
    seen = set()
    for branch in product((0,1),repeat=n):
        front = [1]*(3*scale)
        for x in branch:
            front.extend(C+A if x else A+C)
        a,b = [1]*scale,[0]*(3*scale)
        u,v = front+a+b,front+b+a
        require(len(u)==len(v)==(29*n+7)*scale and sum(u)==sum(v)==(10*n+4)*scale,"population")
        up,vp = compare(u,32*scale),compare(v,32*scale)
        require(up==u and vp==[B]*len(v),"suffix sensitivity")
        seen.add(bytes(up))
    require(len(seen)==2**n,"distinguishable prefixes")
    return 2*len(seen)


def check():
    for fee in (1,2,3,4,5,6,7,8,9,10,14,16,18,24,32,128,512):
        witness = compare([1,0,1],fee)
        require(witness==([P,E,P] if fee<8 else [P,P,P]),"header threshold")
        total = 0
        for n in range(1,11):
            for bits in product((0,1),repeat=n):
                compare(bits,fee)
                total += 1
        for z in range(1,fee+2):
            c = [bridge(i,j,z,fee)[0] for i in (P,B) for j in (P,B)]
            require(c==[min(16*z,2*fee),min(fee+2*z,2*fee),min(fee+2*z,2*fee),min(2*z,2*fee)],"bridge")
            require(c[0]+c[3]<=c[1]+c[2],"matrix")
        samples = sum(hard(fee//32,n) for n in range(1,6)) if fee>=32 else 0
        yield dict(fee=fee,orders=total,bridges=fee+1,suffix_orders=samples,
                   witness_101="".join("EPB"[j] for j in witness))


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    rows = list(check())
    output(ROOT/"bounds.csv",rows,args.check)
    print(sum(x["orders"] for x in rows),"short orders,",sum(x["suffix_orders"] for x in rows),"suffix tests")
