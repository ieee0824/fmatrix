"""Integer verification of optimal signed column pairing including the final partial batch."""
from argparse import ArgumentParser
from base64 import b64decode,b64encode
from collections import Counter
from hashlib import sha256
from itertools import combinations
import gzip
import json
from pathlib import Path
from struct import pack,unpack,unpack_from
import zlib

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output

SPLICE = Path(__file__).resolve().parents[1]/"results/row-order/splice"
ROOT = SPLICE.parent/"tritmatch"
MODES = ("straight","unique","mix2")
EDGES = tuple(combinations(range(128),2))


def frames():
    """Recover exact residuals only from A and verified destination/sign words."""
    plans = {(p["case"],p["method"]):p for p in read(SPLICE/"plans.csv")}
    for case in read(SPLICE/"cases.csv"):
        name = case["case"]
        m = int(case["m"])
        data = (FIXTURES/(name+".pmm1")).read_bytes()
        require(sha256(data).hexdigest()==case["frame"],"local input")
        start = 576+128*m+((16*m+31)&~31)+80
        a = [unpack_from("<128b",data,64+128*i) for i in range(m)]
        for mode in MODES:
            p = plans[name,mode]
            step = next(i for i,t in enumerate(v for c,v in plans if c==name) if t==mode)-2
            off = start+2*m*step
            hints = data[off:off+2*m]
            require(sha256(hints).hexdigest()==p["plan_sha"],"input route")
            prev = (0,)*128
            residuals = []
            more = False
            seen = set()
            for h in unpack(f"<{m}H",hints):
                j = h&8191
                require(j<m and j not in seen and h>>14<3,"permutation")
                seen.add(j)
                if more:
                    require(h>>14==0 and a[j]==prev,"duplicate")
                else:
                    s = (1,-1,0)[h>>14]
                    require(not s or residuals,"first step")
                    delta = tuple(v-s*u for v,u in zip(a[j],prev,strict=True))
                    require(sum(map(abs,delta))<=128,"signed width")
                    residuals.append(delta)
                    prev = a[j]
                more = bool(h&8192)
            require(not more and len(residuals)==int(p["groups"]),"destinations")
            cols = []
            for column in zip(*residuals,strict=True):
                # Two disjoint bits per sign and coordinate give the two
                # unit copies even for differences of magnitude two.
                pos,neg = 0,0
                for v in column:
                    pos = (pos<<2) | (3 if v==2 else int(v==1))
                    neg = (neg<<2) | (3 if v==-2 else int(v==-1))
                cols.append((pos,neg))
            norms = [(x|y).bit_count() for x,y in cols]
            require(sum(norms)==int(p["terms"]),"original term count")
            items = []
            for i,j in EDGES:
                a1,a2 = cols[i]
                b1,b2 = cols[j]
                same = (a1&b1).bit_count()+(a2&b2).bit_count()
                flip = (a1&b2).bit_count()+(a2&b1).bit_count()
                items.append(2*max(same,flip)+int(flip>same))
            raw = pack("<8128H",*items)
            yield name+"-"+mode,dict(case=name,method=mode,norm=norms,
                payload=b64encode(zlib.compress(raw,9)).decode("ascii"),
                sha256=sha256(raw).hexdigest())


def encode(record):
    norm = record["norm"]
    require(len(norm)==128 and all(type(x)==int and 0<=x<=8192 for x in norm),"norm")
    raw = zlib.decompress(b64decode(record["payload"],validate=True))
    require(len(raw)==16256 and sha256(raw).hexdigest()==record["sha256"],"graph")
    vals = unpack("<8128H",raw)
    w = {e:v>>1 for e,v in zip(EDGES,vals,strict=True)}
    require(all(v<=min(norm[a],norm[b]) for (a,b),v in w.items()),"column price")
    return w,{e:1-2*(v&1) for e,v in zip(EDGES,vals,strict=True)}


def verify_bound(w,penalty,proof):
    """Verify the objective from a feasible matching and a rounded upper bound."""
    unit = proof["scale"]
    vertex = proof["vertex"]
    n = len(vertex)
    require(type(unit)==int and unit>0 and n==128 and
            all(type(v)==int and v>=0 for v in vertex),"vertex prices")
    upper = sum(vertex)
    additional = Counter()
    for part,price in proof["odd"]:
        require(type(price)==int and price>0 and 3<=len(part)<=n and len(part)%2 and
                all(type(i)==int and 0<=i<n for i in part) and part==sorted(set(part)),"odd set")
        upper += price*(len(part)//2)
        for edge in combinations(part,2):
            additional[edge] += price
    for (a,b),v in w.items():
        require(vertex[a]+vertex[b]+additional[a,b]>=unit*(4*v-penalty),"edge uncovered")
    edges = [tuple(e) for e in proof["pairs"]]
    require(all(e in w and all(type(v)==int for v in e) for e in edges)
            and len({i for e in edges for i in e})==2*len(edges),"edge overlap")
    price = sum(4*w[e]-penalty for e in edges)
    require(price==upper//unit,"inexact integer objective")
    return set(edges)


def changes(lo,hi):
    """Each component has at most one more edge of one matching."""
    extra = lo^hi
    while extra:
        component = {min(extra)}
        while True:
            inside = {v for e in component for v in e}
            more = {e for e in extra-component if set(e)&inside}
            if not more:
                break
            component.update(more)
        extra -= component
        yield component


def optimal(w,lo,hi):
    bump = []
    for part in changes(lo,hi):
        a,b = part&lo,part&hi
        d = len(a)-len(b)
        v = sum(w[e] for e in a)-sum(w[e] for e in b)
        require(d in (0,1) and v==3*d,"two-price exchange")
        if d:
            bump.append(part)
    if len(lo)%8==1 and bump:
        return lo^bump[0]
    return lo


def score(w,pairs,dual=False):
    if not pairs:
        return 0
    n = len(pairs)
    return 4*sum(w[e] for e in pairs)-11*n-2*((n+7)//8)-10-int(dual)


def greedy(w):
    used = set()
    order = []
    for e in sorted(w,key=lambda e:(-w[e],e)):
        if not used.intersection(e):
            order.append(e)
            used.update(e)
    return order


def validate(job,dual=False):
    rec = job["graph"]
    w,sign = encode(rec)
    t = sum(rec["norm"])
    lo,hi = (verify_bound(w,k,job[str(k)]) for k in (11,13))
    pairs = optimal(w,lo,hi)
    opt = max((set(),pairs),key=lambda p:score(w,p,dual))
    order = greedy(w)
    chosen = max((order[:j] for j in range(len(order)+1)),key=lambda p:score(w,p,dual))
    a,b = (4*t-score(w,p,dual) for p in (chosen,opt))
    require(0<=b<=a and 3*a<=4*b,"greedy comparison")
    return dict(case=rec["case"],method=rec["method"],dual=int(dual),terms=t,
                low=len(lo),high=len(hi),swap=int(pairs!=lo),greedy_pairs=len(chosen),optimal_pairs=len(opt),
                greedy_terms=t-sum(w[e] for e in chosen),optimal_terms=t-sum(w[e] for e in opt),
                greedy=a,optimal=b,gap=a-b,opposite=sum(sign[e]<0 for e in opt),
                longest=max((len(part) for part in changes(lo,hi)),default=0))


def roster():
    index = {(p["case"],p["method"]):int(p["terms"]) for p in read(SPLICE/"plans.csv")}
    for case in read(SPLICE/"cases.csv"):
        for mode in MODES:
            key = case["case"],mode
            yield key,index[key]


def replay(args):
    dest = ROOT/"proofs.jsonl.gz"
    if args.from_folder is not None:
        records = []
        for (name,mode),_ in roster():
            p = args.from_folder/(name+"-"+mode+".json")
            records.append(json.loads(p.read_bytes()))
    else:
        with gzip.open(dest,"rb") as f:
            records = [json.loads(line) for line in f]
    require(len(records)==78,"full proof count")
    if args.frames:
        for job,(key,graph) in zip(records,frames(),strict=True):
            saved = job["graph"]
            require(encode(saved)==encode(graph) and saved["norm"]==graph["norm"] and
                    saved["case"]+"-"+saved["method"]==key,"source comparison")
    rows = []
    for job,((name,mode),t) in zip(records,roster(),strict=True):
        rec = job["graph"]
        require(rec["case"]==name and rec["method"]==mode and sum(rec["norm"])==t,"input and route")
        rows.extend(validate(job,d) for d in (False,True))
    if args.from_folder is not None:
        encoded = b"".join(json.dumps(r,separators=(",",":"),sort_keys=True).encode()+b"\n" for r in records)
        dest.parent.mkdir(parents=True,exist_ok=True)
        if not dest.exists():
            with dest.open("xb") as f:
                f.write(gzip.compress(encoded,compresslevel=9,mtime=0))
        require(gzip.decompress(dest.read_bytes())==encoded,"changed proofs")
    output(ROOT/"costs.csv",rows,args.check)
    print(len(records),"graphs,",2*len(records),"matching certificates, both starting prices")
    for name in MODES:
        selected = [r for r in rows if r["method"]==name and not r["dual"]]
        print(name,*(sum(r[k] for r in selected) for k in ("greedy","optimal","gap")),
              "tied",sum(r["gap"]==0 for r in selected),"swaps",sum(r["swap"] for r in selected))


def small():
    from itertools import product
    from random import Random
    def check(w,sets):
        # 'sets' can be just one best matching at each cardinality.
        raw = [(s,4*sum(w[e] for e in s)) for s in sets]
        solve = lambda p: max(raw,key=lambda x:x[1]-p*len(x[0]))[0]
        l,h = solve(11),solve(13)
        got = optimal(w,l,h)
        for dual in (False,True):
            value = max(score(w,m,dual) for m in sets)
            require(value==max(0,score(w,got,dual)),"nonlinear maximum")
        return l,h,got

    edges = tuple(combinations(range(4),2))
    sets = [set()]+[{e} for e in edges]+[{a,b} for a,b in combinations(edges,2) if not set(a)&set(b)]
    for vals in product((0,2,3,4,9),repeat=6):
        check(dict(zip(edges,vals,strict=True)),sets)

    def path(w):
        prev,cur = [set()],[set()]
        for e in w:
            new = cur.copy()
            for j,s in enumerate(prev,1):
                opt = s|{e}
                if j==len(new):
                    new.append(opt)
                elif sum(w[b] for b in opt)>sum(w[b] for b in new[j]):
                    new[j] = opt
            prev,cur = cur,new
        return check(w,cur)
    edges = {(i,i+1):11+i%2 for i in range(17)}
    lo,hi,result = path(edges)
    require(len(lo)==9 and len(hi)==8 and result==hi and len(lo^hi)==17
            and score(edges,hi)==284 and score(edges,lo)==283,"long exchange")
    rng = Random(20261228)
    for _ in range(500):
        path({(i,i+1):rng.randint(0,8) for i in range(rng.randrange(1,128))})

    # One triangle with an objective that needs an odd-set price.
    import copy
    graph = {(0,1):5,(0,2):5,(1,2):5}
    good = dict(vertex=[0]*128,odd=[[[0,1,2],9]],pairs=[[0,1]],scale=1)
    verify_bound(graph,11,good)
    for patch in ({"odd":[]},{"odd":[[[0,1,2],8]]},{"odd":[[[0,1,2],10]]},
                  {"pairs":[[0,1],[0,2]]},{"odd":[[[0,1,2,3],9]]},{"scale":0},
                  {"vertex":[-1]*128},{"odd":[[[0,0,1],9]]},{"pairs":[]}):
        broken = copy.deepcopy(good)
        broken.update(patch)
        try:
            verify_bound(graph,11,broken)
        except ValueError:
            continue
        raise ValueError("accepted a corrupted proof")
    print("15625 complete weighted graphs, 501 weighted paths, 9 invalid certificates")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    cli.add_argument("--selftest",action="store_true")
    cli.add_argument("--from-folder",type=Path)
    opts = cli.parse_args()
    if opts.selftest:
        small()
    if opts.check or opts.from_folder is not None:
        replay(opts)
    elif not opts.selftest:
        cli.error("select --check, --selftest or --from-folder")
