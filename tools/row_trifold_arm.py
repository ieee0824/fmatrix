"""Check the three 43+43+42 sweeps against one, two, and four sweeps."""
import row_reflected_arm as reflected
import row_sign_arm_common as shared
import sign_trifold
from row_signbands_plan import read, require
from row_trit_arm import shape

ROOT = reflected.ROOT.parent/"trifold"
NAMES = tuple("signs44 rawpass lane4 full16 mirror16 tri21 copy21 lane1 lane2".split())
SIZES = (32,48,56,58,59,60,61,63,64,65,70,71,72,73,80,96,128,192,256,512,1024,2048,4096)
SMOKE = ("independent-32","eight-61","changes-70","independent-512","changes-4096")


def metadata(name,m):
    if name in ("tri21","copy21"):
        p = sign_trifold.price(m)
        return dict(method=name,mode=0,height=4096,planes=1,blocks=1,
                    left_B=p["left"],work_B=p["table"],kernel=p["total"],
                    read=p["read"],write=p["write"],table_read=p["table_read"],
                    table_write=p["table_write"])
    alias = {"lane1":"signs44","lane2":"rawpass"}.get(name,name)
    return dict(reflected.metadata(alias,m),method=name)


def encodings(c):
    before = reflected.encodings(c)
    tri = sign_trifold.encode(c.rows)
    return (*before[:4],before[6],tri,tri,*before[:2])


def jobs_for(smoke=False,offline=False,saved=False,frames=False):
    equal = (("tri21","copy21"),("signs44","lane1"),("rawpass","lane2"))
    return shared.cases(ROOT,NAMES,SIZES,SMOKE,metadata,encodings,equal,smoke,offline,saved,frames)


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES), "trace size")
    for case,items in jobs.items():
        plans,row = items
        m = int(row["m"])
        for name,p in plans.items():
            tag = case+" "+name
            left,work = shape(name,items)[:2]
            a,x = (counts[case,phase,name] for phase in ("setup","full"))
            for y in (a,x):
                require(tuple(int(y[h]) for h in ("m","k","left_B","work_B"))==(m,128,left,work)
                        and int(y["insns"])>0,"shape "+tag)
            require(int(a["allocated_B"])==16*m+(16 if name in ("tri21","copy21","mirror16") else 24) and not int(x["allocated_B"])
                    and not int(a["dst_read_B"]) and not int(a["dst_write_B"]), "memory "+tag)
            for h,other in (("dst_read_B","read"),("dst_write_B","write"),
                            ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[h])==int(p[other]), h+" "+tag)
            if name in ("mirror16","tri21","copy21"):
                # Go Mul4 shape and alignment checks plus caller.
                wrapper = 110 if name=="mirror16" else 112
            elif name=="full16":
                wrapper = 119+2*int(m==512)
            else:
                wrapper = {"signs44":115,"rawpass":112,"lane1":115,"lane2":112}.get(name,117)
            require(int(x["insns"])==int(p["kernel"])+wrapper, f"instruction count {tag}, wrapper {int(x['insns'])-int(p['kernel'])}")
        for a,b in [("copy21","tri21"),("lane1","signs44"),("lane2","rawpass")]:
            for key in ("insns","loads","stores","dst_read_B","dst_write_B","work_read_B","work_write_B"):
                require(counts[case,"full",a][key]==counts[case,"full",b][key],"copy "+case)
    return len(jobs)*len(NAMES)


if __name__ == "__main__":
    shared.run(ROOT,NAMES,__doc__,jobs_for,verify)
