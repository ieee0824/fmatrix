"""Fixed-pitch lookup windows. Check packed lengths and every output on raspi0."""
from argparse import ArgumentParser
from array import array
from hashlib import sha256
from random import Random
from struct import pack_into
import sys

from armprobe.report import require
import factor_inputs
import row_paint
import row_routes
from row_match import FIXTURES
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_zero_arm import inputs_for, DATA
from zeroprobe.build_probe import method_names

ROOT = DATA/"strips"
NAMES = ("dense","direct-or-csr","lut4","lut8","sign-code","room","peak","tight","weave","pair")
PROFILES = {"uniform":[12]*16, "alternating":[240,4]*8, "clustered":[240]*8+[4]*8,
            "spike":[8]*7+[256]+[8]*8,"rising":list(range(16,257,16)),"full":[256]*16}
MASKS = [bytes((v>>b)&1 for b in range(8)) for v in range(256)]


def new_case(name,m):
    seed = 202612270700+100*m+list(PROFILES).index(name)
    rng = Random(seed)
    left = bytearray(m*128)
    for g,num in enumerate(PROFILES[name]):
        used = rng.sample(range(256),num)
        x = used+[rng.choice(used) for _ in range(m-num)]
        rng.shuffle(x)
        for i,key in enumerate(x):
            pos = 128*i+8*g
            left[pos:pos+8] = MASKS[key]
    rhs = array("b",[-128,127,0,1]+[rng.randrange(-128,128) for _ in range(508)])
    return binary_frame(m,left,rhs)


def binary_frame(m,left,rhs):
    require(len(left)==128*m and len(rhs)==512,"binary frame size")
    want = array("i")
    for i in range(m):
        acc = [0]*4
        for j,v in enumerate(left[128*i:128*i+128]):
            if v:
                for lane in range(4):
                    acc[lane] += rhs[4*j+lane]
        want.extend(acc)
    require(want.itemsize==4,"int width")
    if sys.byteorder!="little":
        want.byteswap()
    frame = bytearray(64)
    for part in (left,rhs.tobytes(),want.tobytes()):
        frame.extend(part)
        frame.extend(bytes(-len(frame)%32))
    pack_into("<3I",frame,0,0x314d4d50,len(frame),1)
    pack_into("<4I",frame,32,len(frame)-32,m,128,4)
    return frame


def inspect(key,profile,frame,m):
    left = frame[64:64+m*128]
    require(len(left)==m*128 and max(left)<=1,"binary source")
    # Count observed tuples directly, keeping zeros and original coordinates.
    def supports(width):
        return [len({bytes(left[i+j:i+j+width]) for i in range(0,len(left),128)})
                for j in range(0,128,width)]
    q,pairs = supports(8),supports(16)
    degree = [sum(left[i:i+128]) for i in range(0,len(left),128)]
    if profile!="prior":
        require(q==PROFILES[profile],"support generation")
    row = dict(case=key,profile=profile,m=m,k=128,n=4,degree=0,minimum=min(degree),maximum=max(degree),
               nnz=sum(degree),sizes=" ".join(map(str,q)),pair_sizes=" ".join(map(str,pairs)),
               inputs=sha256(frame[64:64+128*m+512]).hexdigest(),
               answer=sha256(frame[64+128*m+512:64+128*m+512+16*m]).hexdigest())
    factor_inputs.check(frame,row)
    return row


def cases(write):
    old = inputs_for("layout",False)
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
        if any(not (FIXTURES/(n+".pmm1")).exists() for n in old):
            row_paint.archive(True)
            row_routes.archive(True)
    known = {r["case"]:r for r in read(ROOT/"cases.csv")} if not write else {}
    for key,(_,r) in old.items():
        if write:
            yield inspect(key,"prior",(FIXTURES/(key+".pmm1")).read_bytes(),int(r["m"]))
        else:
            require(known[key]["profile"]=="prior" and int(known[key]["m"])==int(r["m"]),"prior shape")
            yield known[key]
    for m in (509,4093,12289):
        for name in PROFILES:
            key = f"strips-{name}-{m}"
            frame = new_case(name,m)
            row = inspect(key,name,frame,m)
            if write:
                dest = FIXTURES/(key+".pmm1")
                if not dest.exists():
                    dest.write_bytes(frame)
                require(dest.read_bytes()==frame,"fixture changed "+key)
            yield row


def placement(sizes,mode):
    # Independent construction. Find the least feasible pitch by search
    # over all strides instead of the interval formula in the Go packer.
    def attempt(order):
        for p in range(max(sizes)+1):
            end = 0
            for j,i in enumerate(order):
                end = max(end,p*j)+sizes[i]
                if end>p*j+256:
                    break
            else:
                return end,p,order
        raise ValueError("no pitch")
    n = len(sizes)
    ids = list(range(n))
    if mode=="room":
        return n*256,256,ids
    if mode=="peak":
        return (n-1)*max(sizes)+sizes[-1],max(sizes),ids
    choices = [attempt(ids)]
    if mode=="weave":
        z = sorted(ids,key=sizes.__getitem__)
        for start in (0,1):
            choices.append(attempt([z[-1-j//2] if j%2==start else z[j//2] for j in ids]))
    return min(choices,key=lambda x:x[:2])


def describe(method,r):
    m = int(r["m"])
    pairs = list(map(int,r["pair_sizes"].split()))
    pair = method=="pair" and max(pairs)<=256
    q = pairs if pair else list(map(int,r["sizes"].split()))
    n = len(q)
    end,p,order = placement(q,method)
    return dict(case=r["case"],method=method,m=m,groups=n,keys=sum(q),pitch=p,words=end,
                gaps=end-sum(q),order=" ".join(map(str,order)),
                left_B=5+3*n+(16//n)*sum(q)+n*m,work_B=8*(end+512//n))


def shape(name,items):
    r = items[1]
    m,z = int(r["m"]),int(r["nnz"])
    direct = z if r["minimum"]==r["maximum"] else 2*z+4*m
    fixed = {"dense":(128*m,1024),"direct-or-csr":(direct,0),"lut4":(16*m,4096),
             "lut8":(16*m,32768),"sign-code":(16*m,32768)}
    if name in fixed:
        return *fixed[name],0,0,0
    row = items[2][name]
    return row["left_B"],row["work_B"],0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"counter coverage")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[case,phase,name]
                for k,expected in (("m",m),("k",128),("left_B",left),("work_B",work),
                                   ("dst_read_B",0),("dst_write_B",16*m if phase=="full" else 0)):
                    require(int(r[k])==expected,f"{case} {name} {k} {r[k]} != {expected}")
                space = int(r["allocated_B"])
                require(int(r["insns"])>0 and (space>=left if phase=="setup" else space==0),"arena")
            if name not in items[2]:
                continue
            d = items[2][name]
            # The small nibble seed tables are rebuilt per group. Each
            # nibble block reads 15 predecessors and defines 16 entries.
            reads = 32*15+d["keys"]*(32//d["groups"])+d["groups"]*m
            actual = (int(r["work_read_B"]),int(r["work_write_B"]))
            require(actual==(8*reads,8*(512+d["keys"])),f"{case} {name} work {actual}")
        for k in ("insns","work_read_B","work_write_B"):
            values = [int(counts[case,"full",v][k]) for v in ("room","peak","tight")]
            require(len(set(values))==1,f"{case} {k} {values}")
        lengths = [items[2][v]["words"] for v in ("room","peak","tight","weave")]
        require(lengths==sorted(lengths,reverse=True),"window guarantee")


def main(args):
    require(not args.offline or args.check,"use --offline with --check")
    require(not args.smoke or not (args.check or args.offline),"smoke uses guest")
    require(tuple(method_names("strips"))==NAMES,"guest order")
    jobs = {}
    for r in cases(not args.offline):
        data = {name:describe(name,r) for name in NAMES[5:]}
        jobs[r["case"]] = (None,r,data)
    require(len(jobs)==48,"input count")
    if args.smoke:
        keys = ("tr-paint-plain-257","strips-uniform-509","strips-full-509","strips-spike-509")
        jobs = {n:jobs[n] for n in keys}
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate record")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="strips",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(v[1] for v in jobs.values()),args.check)
        output(ROOT/"plans.csv",(r for v in jobs.values() for r in v[2].values()),args.check)
        output(dest,counts.values(),args.check)
    print(len(jobs),"inputs,",len(counts)//2,"verified products per boot order")


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--smoke",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--offline",action="store_true")
    main(ap.parse_args())
