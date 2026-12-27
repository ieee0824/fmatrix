"""Fast fallback certificates applied to each signed predictor family."""
from argparse import ArgumentParser
from collections import Counter
from statistics import median

from armprobe.report import require
import row_biaxis
import row_compact
from row_order import output
import scan_common

ROOT=row_biaxis.ROOT/"guards"
NAMES=tuple("setup-"+kind+"-"+test for kind in ("single","dual") for test in ("plain","word","rect","both"))
PAIRS=[(a,b) for i,a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY=[(a,b) for a,b in PAIRS if a.split("-")[1]==b.split("-")[1]]


def archive(write=False):
    return row_biaxis.archive(write)


def predictor(method):
    return "ragged" if "single" in method else "dual"


def cap(method,r):
    return row_biaxis.cap(predictor(method),r)


def check_plans(refs,actual):
    require(len(refs)==60 and refs.keys()==actual.keys(),"guard roster")
    for name,r in refs.items():
        sizes=row_biaxis.costs(r)
        require({a:sizes[predictor(a)] for a in NAMES}==actual[name],"guard bytes")


def generate():
    root=scan_common.folder("row-biguard-pack",True)
    read=row_compact.read
    clocks=[read(d/"clock.csv")[0] for d in (root,root/"repeat")]
    extra=any(100*int(r["any_flag"])>=15*int(r["batches"]) for r in clocks)
    require((root/"replication").is_dir()==extra,"guard replication gate")
    cases=archive()
    records=read(root/("four.csv" if extra else "paired.csv"))
    bykey={(r["case"],r["method"],r["reference"]):r for r in records}
    require(len(bykey)==len(records)==len(PAIRS)*len(cases),"pairs")
    for a,b in PRIMARY:
        for level in ("all","inherited","designed","certified","searched","words","rectangles","encoded","fallback"):
            def member(r):
                flags=int(r["guards"])
                return dict(all=True,inherited=r["suite"]!="designed",designed=r["suite"]=="designed",
                            certified=flags!=0,searched=flags==0,words=flags&1,rectangles=flags&2,
                            encoded=int(r[predictor(a)+"_encoded"]),fallback=not int(r[predictor(a)+"_encoded"]))[level]
            chosen=[bykey[name,a,b] for name,r in cases.items() if member(r)]
            if not chosen:
                continue
            decisions=Counter(r["overall" if extra else "decision"] for r in chosen)
            require(set(decisions)<={"faster","slower","unresolved","reversal"},"guard decision")
            row=dict(method=a,reference=b,level=level,cases=len(chosen))
            for i in range(1,5):
                row["speed"+str(i)]=(f"{median(float(r['speed'+str(i)]) for r in chosen):.6f}"
                                     if i<=2 or extra else "")
            for verdict in ("faster","slower","unresolved","reversal"):
                row[verdict]=decisions[verdict]
            yield row


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    args=ap.parse_args()
    output(ROOT/"builders.csv",list(generate()),args.check)
