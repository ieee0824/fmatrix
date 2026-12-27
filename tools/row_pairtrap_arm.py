"""Compare immediate savings, graph witnesses and exact third-group extensions."""
from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict
from hashlib import sha256
from itertools import combinations, product
from random import Random

from armprobe.report import require
from row_compact import read
import row_corpus128_arm as corpus
from row_match import FIXTURES
from row_order import output
import row_pair_trap as trap
from row_states_arm import measure
from row_strips_arm import binary_frame, MASKS
import row_trios_arm as trio
import row_widekeys as ref
import row_widekeys_arm as wide
from zeroprobe.build_probe import method_names

ROOT = ref.ROOT.parent/"pairtrap"
NAMES = ("direct-or-csr","fast4","rot8","active3","gain","graph","guard")
PREFIXES = (0,1,2,3,4,5,7)
COPIES = (1,2,8)
PUBLIC = tuple(corpus.ROSTER)
TRAP = tuple("trap-prefix-"+str(j) for j in PREFIXES)
REVERSE = tuple("trap-reverse-"+str(j) for j in COPIES)
SMOKE = ("corpus-uci-balance","corpus-mnist-6",TRAP[-1],REVERSE[1])
CODES = [i for i in range(256) if i.bit_count()==4]


def order(t):
    return [*range(2*t),*range(2*t,14,2),*range(2*t+1,14,2),14,15]


def make_fixture(case):
    rng = Random(2026122823)
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    t = int(case.split("-")[-1])
    if case in TRAP:
        ids = order(t)
        vals = bytes(CODES[row[j]] for row in trap.rows() for j in ids)
        rhs = array("b",(v for j in ids for v in rhs[j*32:j*32+32]))
    else:
        values = product(range(4),range(4),range(17),range(3))
        vals = b"".join(bytes(CODES[i] for i in (x,y,z,z+17*d))+bytes(12)
                        for x,y,z,d in values)*t
    left = b"".join(MASKS[b] for b in vals)
    src = binary_frame(len(left)//128,left,rhs)
    path = FIXTURES/(case+".pmm1")
    if not path.exists():
        path.write_bytes(src)
    require(path.read_bytes()==src,"source changed "+case)
    return src


def spec(case):
    if case in TRAP:
        ids = order(int(case.split("-")[-1]))
        side = sum(1<<i for i,j in enumerate(ids) if j%2==0)
        return 5324,list(range(16)),trap_support(side)
    m = 816*int(case.split("-")[-1])
    def reverse(mask):
        return (4**(mask&3).bit_count())*(17 if mask&12 else 1)*(3 if mask&8 else 1)
    return m,list(range(4)),reverse


def trap_support(side):
    def size(mask):
        h = (mask>>14).bit_count()
        if mask.bit_count()<=2:
            return 11**mask.bit_count()*2**h
        return 121*2**h if mask&side in (0,mask) else 1331*2**h
    return size


def charge(m,mask,q):
    return 6*m+(12*mask.bit_count()+1)*q


def choose(n,m,mode,size):
    # Current groups are ordered by the ID of their first member.
    # Only query triples for singleton pairs in immediate-gain order.
    groups = [1<<i for i in range(n)]
    dead = set()
    while True:
        sizes = {s:size(s) for s in groups}
        costs = {s:charge(m,s,q) for s,q in sizes.items()}
        viable = {a|b:q for a,b in combinations(groups,2) if (q:=size(a|b))<=256}
        options = []
        for i,j in combinations(range(len(groups)),2):
            u,v = groups[i],groups[j]
            if u|v in viable:
                delta = charge(m,u|v,viable[u|v])-costs[u]-costs[v]
                if delta<0:
                    options.append((delta,i,j))
        if not options:
            return groups
        options.sort()
        for _,i,j in options:
            u,v = groups[i],groups[j]
            if mode=="gain" or (u|v).bit_count()>2:
                break
            if u|v in dead:
                continue
            if any(u|w in viable and v|w in viable and (mode=="graph" or size(u|v|w)<=256)
                   for w in groups if w!=u and w!=v):
                break
            dead.add(u|v)
        else:
            _,i,j = options[0]
        groups[i] |= groups.pop(j)


def describe(keep,m,groups,lookup):
    cover = [tuple(keep[i] for i in ref.bits(g)) for g in groups]
    require(sorted(i for p in cover for i in p)==keep,"incomplete merge")
    sizes = [lookup(g) for g in groups]
    require(all(1<=x<=256 for x in sizes),"oversized dictionary")
    return dict(parts=len(groups),largest=max(map(len,cover)),
                fee=sum(charge(m,g,x) for g,x in zip(groups,sizes,strict=True)),
                cover=" ".join("+".join(map(str,g)) for g in cover),sizes=" ".join(map(str,sizes)))


def exhaustive():
    counts = Counter()
    for choices in combinations(range(14),7):
        side = (1<<14)|sum(1<<j for j in choices)
        size = trap_support(side)
        for name in NAMES[-3:]:
            groups = choose(16,trap.ROWS,name,size)
            fee = sum(charge(trap.ROWS,g,size(g)) for g in groups)
            counts[name,len(groups),fee] += 1
            if name=="guard":
                require(set(groups)=={side,65535^side},"guard lost a pure side")
    require({(n,f):d for (k,n,f),d in counts.items() if k=="gain"}==
            {(n,f):d for (k,n,f),d in counts.items() if k=="graph"},"graph detected hidden sides")
    return [dict(method=name,groups=n,fee=f,assignments=d) for (name,n,f),d in sorted(counts.items())]

def cases(smoke,offline):
    known = {r["case"]:r for r in read(corpus.ROOT/"cases.csv")}
    fields = ("case","m","k","degree","nnz","minimum","maximum","inputs","answer","active")
    saved = {r["case"]:r for r in read(ROOT/"cases.csv")} if offline else {}
    answers = set()
    for case in SMOKE if smoke else PUBLIC+TRAP+REVERSE:
        if case in PUBLIC:
            r = known[case]
            if not offline:
                src = (FIXTURES/(case+".pmm1")).read_bytes()
                require(sha256(src[64:64+128*int(r["m"])+512]).hexdigest()==r["inputs"],"public input")
        else:
            m,keep,size = spec(case)
            if offline:
                r = saved[case]
            else:
                src = make_fixture(case)
                r = trio.measure_case(case,"synthetic",src,m,128)
                active = [size(1<<i) for i in keep]+[0]*(16-len(keep))
                r["active"] = " ".join(map(str,active))
                for part,v in trio.unpack(r).items():
                    g = sum(1<<j for j in part if j in keep)
                    require(v==min(257,size(g)),"triple projection")
            if case in TRAP:
                answers.add(r["answer"])
            require(corpus.ids(r)==keep and int(r["m"])==m and int(r["k"])==128 and
                    int(r["minimum"])==int(r["maximum"])==4*len(keep) and
                    int(r["nnz"])==m*4*len(keep),"trap shape")
        yield {k:r[k] for k in fields}
    require(len(answers)==1,"order changed the answer")


def plans(rows):
    public = defaultdict(dict)
    for r in read(ref.ROOT/"keys.csv"):
        public[r["case"]][int(r["mask"])] = int(r["q"])
    archived = {(r["case"],int(r["cap"])):r for r in read(ref.ROOT/"plans.csv") if r["mode"]=="ops"}
    for r in rows:
        case,m = r["case"],int(r["m"])
        keep = corpus.ids(r)
        n = len(keep)
        if case in PUBLIC:
            q = public[case]
            base,opt = archived[case,3],archived[case,16]
        else:
            _,_,size = spec(case)
            q = {s:size(s) for s in range(1,1<<n) if size(s)<=256}
            base,opt = (ref.solve(keep,m,q,limit,"ops") for limit in (3,16))
        def lookup(mask):
            return q.get(mask,257)
        methods = {"wide":opt,"active3":base}
        for name in NAMES[-3:]:
            methods[name] = describe(keep,m,choose(n,m,name,lookup),lookup)
        if case in TRAP:
            require(int(methods["guard"]["fee"])==int(opt["fee"])==110836,"recovery")
            require(methods["graph"]==methods["gain"],"unexpected graph difference")
        for k,p in methods.items():
            require(int(p["fee"])>=int(opt["fee"]),"beat exact minimum")
            yield dict(case=case,method=k,m=m,n=n,**{z:p[z] for z in ("parts","largest","fee","cover","sizes")})


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and (args.check or args.plan)),"smoke uses guest")
    require(tuple(method_names("pairtrap"))==NAMES,"guest order")
    FIXTURES.mkdir(exist_ok=True,parents=True)
    rows = list(cases(args.smoke,args.offline))
    allplans = list(plans(rows))
    require(len(rows)==(4 if args.smoke else 24) and len(allplans)==5*len(rows),"plan count")
    if not args.smoke:
        output(ROOT/"cases.csv",rows,args.check)
        output(ROOT/"plans.csv",allplans,args.check)
        output(ROOT/"assignments.csv",exhaustive(),args.check)
    print("checked",len(allplans),"plans",flush=True)
    if args.plan:
        return
    jobs = {r["case"]:(None,r,{p["method"]:wide.schedule(r,p["method"],p) for p in allplans
                            if p["case"]==r["case"] and p["method"] in NAMES}) for r in rows}
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        records = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in records}
        require(len(counts)==len(records),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="pairtrap",roster=NAMES,
                             layout=corpus.signed.shape)
    wide.verify(jobs,counts,NAMES)
    if not args.smoke:
        output(dest.with_name("work.csv"),(p for _,_,plans_ in jobs.values() for p in plans_.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--smoke","--offline","--plan"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
