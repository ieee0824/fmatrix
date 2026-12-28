"""Reuse every frozen signed schedule on new operands without any timing input."""
from argparse import ArgumentParser
from itertools import chain

from armprobe.report import require
from row_book_plan import CONTROLS, NAMES, FIXTURES, book
from row_compact import read
from row_order import output
from row_splice_plan import material as routes
from row_trit_plan import material as simple
from trit_book_review import selections
from trit_hold import ROOT, N, cases
from trit_pilot import summary


def material(c,*,family="hold"):
    info = summary(c)
    controls = {}
    for p,h in chain(simple(c,CONTROLS[:7]),routes(c,CONTROLS[7:])):
        controls[info["inputs"],p["method"]] = p,h
    require(len(controls)==len(CONTROLS),"missing signed control")
    raw,r,plans = book(c,controls,family=family)
    require(all(r[k]==v for k,v in info.items()),"input changed")
    return raw,r,plans


def main(check,frames):
    panels,plans = [],[]
    for c,sample in zip(cases(),read(ROOT/"pilot.csv"),strict=True):
        require({k:str(v) for k,v in summary(c).items()}==sample,"pilot")
        raw,r,rows = material(c)
        if frames:
            f = FIXTURES/(c.name+".pmm1")
            f.parent.mkdir(parents=True,exist_ok=True)
            if not f.exists():
                with f.open("xb") as out:
                    out.write(raw)
            require(f.read_bytes()==raw,"changed input "+c.name)
        panels.append(r)
        plans.extend(rows)
        print(c.name,r["aux_B"],r["frame_B"],flush=True)
    require(len(panels)==N and len(plans)==len(NAMES)*N,"roster")
    output(ROOT/"cases.csv",panels,check)
    output(ROOT/"plans.csv",plans,check)
    output(ROOT/"selected.csv",selections(panels,plans),check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    main(**vars(cli.parse_args()))
