"""Count mirrored sign tables and direct controls before measuring the board."""
import row_sign_arm_common as shared

import row_bytepasses_arm as plain
import sign_mirror
import sign_bytepasses
import sign_passes
import sign_seams
import trit_signs
from row_signbands_plan import KINDS, digest, output, read, require
from row_states_arm import measure
from row_trit_arm import shape

ROOT = plain.ROOT.parent/"reflected"
NAMES = tuple("signs44 rawpass lane4 full16 pair16 fit16 mirror16 copy16".split())
SIZES = (32,64,65,96,120,121,127,128,151,152,153,192,256,384,511,512,513,768,1024,2048,4096)
SMOKE = ("independent-32","eight-121","changes-511","independent-512","changes-4096")


def metadata(name,m):
    if name in ("mirror16","copy16"):
        p = sign_mirror.price(m)
        return dict(method=name,mode=0,height=4096,planes=1,blocks=1,
                    left_B=p["left"],work_B=p["table"],kernel=p["total"],
                    read=p["read"],write=p["write"],table_read=p["table_read"],
                    table_write=p["table_write"])
    if name=="fit16":
        return dict(plain.metadata("tail16" if m>=512 else "pair16",m),method=name)
    return plain.metadata(name,m)


def encodings(c):
    a = c.rows
    octets = sign_bytepasses.encode(a)
    half = sign_mirror.encode(a)
    return (trit_signs.encode(a,1),sign_passes.encode(a,1),sign_seams.encode(a),
            octets,octets,octets,half,half)


def jobs_for(smoke=False,offline=False,saved=False,frames=False):
    equal = (("mirror16","copy16"),("full16","pair16","fit16"))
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
            require(int(a["allocated_B"])==16*m+(16 if name in ("copy16","mirror16") else 24) and not int(x["allocated_B"])
                    and not int(a["dst_read_B"]) and not int(a["dst_write_B"]), "memory "+tag)
            for h,other in (("dst_read_B","read"),("dst_write_B","write"),
                            ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[h])==int(p[other]), h+" "+tag)
            if name in ("mirror16","copy16"):
                # Go Mul4 shape and alignment checks plus caller.
                wrapper = 110
            elif name in ("full16","pair16","fit16"):
                wrapper = 118+int(name=="full16")+2*int(m==512)
            else:
                wrapper = {"signs44":115,"rawpass":112}.get(name,117)
            require(int(x["insns"])==int(p["kernel"])+wrapper, "instruction count "+tag)
        for a,b in [("copy16","mirror16")]+([("pair16","fit16")] if m<512 else []):
            for key in ("insns","loads","stores","dst_read_B","dst_write_B","work_read_B","work_write_B"):
                require(counts[case,"full",a][key]==counts[case,"full",b][key],"copy "+case)
    return len(jobs)*len(NAMES)


if __name__ == "__main__":
    shared.run(ROOT,NAMES,__doc__,jobs_for,verify)
