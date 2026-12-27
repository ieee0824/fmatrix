"""Two full 256-entry tables per base. Check products and traffic on ARM1176."""
from argparse import ArgumentParser
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_hinge_arm as hinge
from row_hinge_arm import numbers
import row_twins_arm as pairs
import row_strips_arm as ref
from zeroprobe.build_probe import method_names

ROOT = hinge.ROOT.parent/"bases"
NAMES = ("direct-or-csr","fast-pair","join","apart","offset","lane256","lanefit")
PROFILES = {"empty":[256]*8,"full":[256]*8,"near":[255]*8,"half":[128]*8,
            "stair":[16,32,48,64,96,128,192,256],"locked":[256]*8}


def additional(m):
    rnd = Random(202612280900+m)
    rhs = array("b",[-128,127]+[rnd.randrange(-128,128) for _ in range(510)])
    for profile,sizes in PROFILES.items():
        raw = bytearray(16*m)
        for g,q in enumerate(sizes):
            if profile!="locked" or g==0:
                xs = [i%q for i in range(m)]
                rnd.shuffle(xs)
            raw[2*g::16] = bytes(xs)
            # Both byte projections are injective. Only 'empty' can give 0,0.
            raw[2*g+1::16] = bytes(x if profile=="empty" else x^(31+26*g) for x in xs)
        frame = ref.binary_frame(m,b"".join(ref.MASKS[x] for x in raw),rhs)
        key = f"bases-{profile}-{m}"
        r = ref.inspect(key,"prior",frame,m)
        r["profile"] = profile
        r["edge"] = pairs.observed(r,frame)
        for step,name in ((1,"active"),(2,"adjacent")):
            supports = [len({bytes(raw[i:i+step]) for i in range(j,len(raw),16)}-{bytes(step)})
                        for j in range(0,16,step)]
            r[name] = " ".join(map(str,supports))
        require(numbers(r,"pair_sizes")==sizes and
                numbers(r,"adjacent")==[x-int(profile=="empty") for x in sizes],"joint keys")
        require(all(len(set(raw[g::16]))==sizes[g//2] for g in range(16)),"byte keys")
        yield r,frame


def records(offline,smoke):
    old = [r for r in read(hinge.ROOT/"cases.csv") if max(numbers(r,"pair_sizes"))<=256]
    require(len(old)==12 and max(max(numbers(r,"adjacent")) for r in old)<256,"prior cases")
    for r in old:
        if smoke and r["case"] not in ("tr-paint-sorted-257","twins-adjacent-509"):
            continue
        if not offline:
            frame = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
            v = ref.inspect(r["case"],"prior",frame,int(r["m"]))
            require(all(str(x)==r[k] for k,x in v.items() if k!="profile"),"prior fixture")
        yield r
    for m in ((509,) if smoke else (509,4093,12289)):
        for r,frame in additional(m):
            if not offline:
                path = FIXTURES/(r["case"]+".pmm1")
                if not path.exists():
                    path.write_bytes(frame)
                require(path.read_bytes()==frame,"changed fixture")
            yield r


def plan(name,r):
    if name in ("fast-pair","join"):
        return hinge.plan(name,r)
    m = int(r["m"])
    q = numbers(r,"pair_sizes")
    require(len(q)==8 and min(q)>0 and max(q)<=256,"width")
    bias = name=="offset"
    if name in ("apart","offset"):
        words,pitch,_,_ = hinge.optimum([s-1 for s in q])
        words += 1 if bias else 4
    else:
        w = 256 if name=="lane256" else 1<<(max(q)-1).bit_length()
        words,pitch = 8*w,2*w
    keys = sum(q)-3*int(bias)
    require(keys<=words,"overlap")
    return dict(case=r["case"],method=name,groups=8,keys=keys,pitch=pitch,words=words,gaps=words-keys,
                left_B=24+8*m+2*sum(q),work_B=512+8*words,
                work_read_B=8*(60*8+4*sum(q)+8*m+(6*4+7*16)*int(bias)),
                work_write_B=8*(64*8+sum(q)+7*16*int(bias)))


def verify(jobs,counts,names=NAMES):
    hinge.verify(jobs,counts,names)
    # A regression check for this instruction schedule, derived from
    # the main set. Tiny widths provide an out-of-sample check.
    for case,(_,r,_) in jobs.items():
        m = int(r["m"])
        q = numbers(r,"pair_sizes")
        depth = min(7,8-(max(q)-1).bit_length())
        expected = {"apart":46*m+5667,"offset":43*m+8112,"lane256":43*m+5646,
                    "lanefit":43*m+5646+2*depth}
        for name,base in expected.items():
            got = int(counts[case,"full",name]["insns"])
            require(got==base+25*sum(q),f"row cost {case} {name} {got} vs {base+25*sum(q)}")


def widths():
    """Exercise every ARM width and both signed extremes outside the timed set."""
    for d in range(9):
        w = 1<<d
        m = 2*w+1
        raw = bytearray(16*m)
        for i in range(m):
            for j in range(8):
                # First row is all ones. Rotate other ranks within each width.
                mask = 65535-((i*(2*j+1))%w)
                raw[16*i+2*j:16*i+2*j+2] = mask.to_bytes(2,"little")
        rhs = array("b",[-128,127,0,-1]*128)
        frame = ref.binary_frame(m,b"".join(ref.MASKS[x] for x in raw),rhs)
        key = f"bases-width-{w}"
        r = ref.inspect(key,"prior",frame,m)
        require(numbers(r,"pair_sizes")==[w]*8,"test width")
        path = FIXTURES/(key+".pmm1")
        if not path.exists():
            path.write_bytes(frame)
        require(path.read_bytes()==frame,"changed width fixture")
        yield r


def main(args):
    if args.widths:
        require(not (args.check or args.smoke or args.offline),"width tests use guest")
        require(tuple(method_names("bases"))==NAMES,"guest methods")
        jobs = {r["case"]:(None,r,{name:plan(name,r) for name in NAMES[3:]}) for r in widths()}
        counts,_,_ = measure(jobs,methods=NAMES[3:],replay=False,experiment="bases",
                             roster=NAMES,layout=hinge.shape)
        verify(jobs,counts,NAMES[3:])
        print("checked",len(counts)//2,"extreme products per direction")
        return
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("bases"))==NAMES,"guest methods")
    jobs = {r["case"]:(None,r,{name:plan(name,r) for name in NAMES[1:]}) for r in records(args.offline,args.smoke)}
    require(len(jobs)==(8 if args.smoke else 30),"cases")
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="bases",roster=NAMES,layout=hinge.shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for _,_,plans in jobs.values() for p in plans.values()),args.check)
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke","--widths"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
