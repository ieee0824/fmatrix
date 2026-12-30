"""Audit 48+48+32 sweeps with pair translations and full endpoint chains."""
import row_trifold_arm as trifold
import row_sign_arm_common as shared
import sign_shift48
from row_signbands_plan import read, require
from row_trit_arm import shape

ROOT = trifold.ROOT.parent/"shift48"
NAMES = tuple("lane1 lane2 lane4 tri21 shift48 chain48 copychain go48".split())
SIZES = (32,40,43,44,45,46,47,48,56,60,64,72,80,96,128,140,141,142,143,146,147,148,149,150,152,192,256,512,1024,2048,4096)
SMOKE = ("independent-32","eight-45","changes-141","independent-512","changes-4096")


def metadata(name,m):
    if name in NAMES[:4]:
        return trifold.metadata(name,m)
    p = sign_shift48.price(m, name in ("chain48","copychain"))
    return dict(method=name,mode=0,height=4096,planes=1,blocks=1,
                left_B=p["left"],work_B=p["table"],kernel=p["total"],
                read=p["read"],write=p["write"],table_read=p["table_read"],
                table_write=p["table_write"])


def encodings(c):
    old = trifold.encodings(c)
    data = sign_shift48.encode(c.rows)
    return (old[7],old[8],old[2],old[5],data,data,data,data)


def jobs_for(smoke=False,offline=False,saved=False,frames=False):
    return shared.cases(ROOT,NAMES,SIZES,SMOKE,metadata,encodings,[NAMES[4:]],
                        smoke,offline,saved,frames)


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
            require(int(a["allocated_B"])==16*m+(24 if name in NAMES[:3] else 16)
                    and not int(x["allocated_B"]) and not int(a["dst_read_B"])
                    and not int(a["dst_write_B"]), "memory "+tag)
            for h,other in (("dst_read_B","read"),("dst_write_B","write"),
                            ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[h])==int(p[other]),h+" "+tag)
            wrapper = {"lane1":115,"lane4":117,"chain48":111,"copychain":111,
                       "shift48":110,"go48":110}.get(name,112)
            require(int(x["insns"])==int(p["kernel"])+wrapper,
                    f"instruction count {tag}, wrapper {int(x['insns'])-int(p['kernel'])}")
        for a,b in [("go48","shift48"),("copychain","chain48")]:
            for key in ("insns","loads","stores","dst_read_B","dst_write_B","work_read_B","work_write_B"):
                require(counts[case,"full",a][key]==counts[case,"full",b][key],"copy "+case)
    return len(jobs)*len(NAMES)


if __name__ == "__main__":
    shared.run(ROOT,NAMES,__doc__,jobs_for,verify)
