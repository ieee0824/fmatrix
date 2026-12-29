"""Cross-check board schedules, frozen QEMU receipts and unmodified raw batches."""
from argparse import ArgumentParser
from contextlib import redirect_stdout
from datetime import datetime
from hashlib import sha256
import io
import json

import analyze
from build_probe import NAMES, OUT, SUITES, inventory, require
import effects
import pascal_report
import recipe_cost
import search_envelope
import loop_delta
from row_compact import read
from row_order import output
from schedule import BASE, paths

# Dispatch IDs are append-only. New hypotheses can be measured before
# older queued trials, without weakening the check on the complete roster.
MEASURED_THROUGH = "anchor"
ADDITIONAL = ("octets","alternating","opening","turns","braid","arbor","overlap","shifts","bias","tiles","quads","sprout","ribbon","thread","pairs512","gate","position","compact512","reclaim","unfold","emit","transfer","trit","splice","book","hold","gray","narrow","bipolar","onecol","guardcol","signbands","circuit","passes","seams","lanes","lanebatch","laneonce","lanepair","lanequad","bytepasses","reflected","lanetrio","reflectbatch","trifold","shift48","found","mend","panel32","pairvote","splitvote","jump","affine","shorten","regscan")


def published(through=None):
    initial = NAMES[:NAMES.index(through or MEASURED_THROUGH)+1]
    if through:
        return initial
    require(not set(initial).intersection(ADDITIONAL) and
            tuple(x for x in NAMES if x in ADDITIONAL)==ADDITIONAL,"extra family roster")
    return initial+ADDITIONAL


def digest(p):
    return sha256(p.read_bytes()).hexdigest()


def validate_suite(pins, local):
    require(tuple(pins)==NAMES,"incomplete QEMU pin list")
    for suite,names in SUITES.items():
        out = OUT if suite=="primary" else OUT.with_name("zeroprobe-"+suite)
        book = inventory(suite=suite,offline=not local)
        identity = set()
        if local:
            recorded = json.loads((out/"inputs.json").read_bytes())
            require(recorded==book,"changed fixtures in "+suite)
            image = digest(out/"kernel.img")
            roster = digest(out/"inputs.json")
        for name in names:
            r = pins[name]
            xs = [x for x in book if x["family"]==name]
            for k,size in (("source",40),("sha256",64),("roster",64)):
                require(len(r[k])==size and all(c in "0123456789abcdef" for c in r[k]),"invalid "+k)
            require(r["suite"]==suite and len(xs)==int(r["cases"]) and
                    all(len(x["methods"])==int(r["methods"]) for x in xs) and
                    sum(len(x["methods"]) for x in xs)==int(r["checked"]),"roster width "+name)
            identity.add((r["source"],r["sha256"],r["roster"]))
            if local:
                receipt = json.loads((out/("replay-"+name+".json")).read_bytes())
                expect = dict(family=name,checked=int(r["checked"]),sha256=image,roster=roster)
                require(receipt==expect and image==r["sha256"] and roster==r["roster"],
                        "QEMU image or receipt mismatch "+name)
        require(len(identity)==1,"mixed pin identities "+suite)


def intervals(ordered):
    require(ordered,"no intervals")
    limit = None
    for begin,end,name in sorted(ordered):
        require(begin.tzinfo is not None and end.tzinfo is not None and begin<end and
                (limit is None or begin>=limit),"overlapping or invalid clock "+name)
        limit = end


def results(family, pin, full):
    root = BASE/family
    if full:
        with redirect_stdout(io.StringIO()):
            if family in ("colex","paint"):
                analyze.run(family,True)
            elif family=="pascal":
                pascal_report.main(True)
            else:
                effects.main(family,True)
                if family in recipe_cost.PAIRS:
                    recipe_cost.main(family,True)
                if family in search_envelope.PAIRS:
                    search_envelope.main(family,True)
                if family in loop_delta.CONTRASTS:
                    loop_delta.main(family,True)
                if family=="quads":
                    import quad_cut
                    quad_cut.main(True)
                if family=="gate":
                    import gate_report
                    gate_report.main(True)
                if family=="position":
                    import position_report
                    position_report.main(True)
                if family=="reclaim":
                    import reclaim_report
                    reclaim_report.main(True)
                if family=="unfold":
                    import unfold_report
                    unfold_report.main(True)
                if family in ("book","hold"):
                    import book_report
                    book_report.main(family,True,True)
                    book_report.main(family,True)
                if family in ("gray","narrow","bipolar"):
                    import limits_report
                    limits_report.main(family,True,True)
                    limits_report.main(family,True)
                    import budget_path
                    budget_path.main(family,True)
                    import choice_gap
                    choice_gap.main(family,True)
                if family=="narrow":
                    import calibrate
                    calibrate.main(True)
    clock = read(root/"clock.csv")
    require(len(clock) in (2,4) and (len(clock)==4)==any(int(x["repeat"]) for x in clock[:2]),
            "repeat rule "+family)
    require(len(list(root.glob("run*.json")))==len(clock) and
            len(list(root.glob("run*.csv.gz")))==len(clock) and not list(root.glob("*.partial")),
            "unexpected run files "+family)
    for i,r in enumerate(clock,1):
        raw,path = paths(root,i)
        receipt = json.loads(path.read_bytes())
        require(receipt["family"]==family and receipt["series"]==i==int(r["series"]) and
                receipt["checked"]==int(pin["checked"]) and
                receipt["rows"]==int(r["n"])==receipt["checked"]*16 and
                all(pin[k]==receipt[k] for k in ("sha256","roster")),"receipt mismatch "+str(path))
        yield dict(family=family,series=i,began=receipt["began"],ended=receipt["ended"],
                   batches=int(r["n"]),bad=int(r["bad"]),setup_overflow=int(r["setup_overflow"]),
                   setup_bad=r.get("setup_bad",""),repeat=int(r["repeat"]),midr=r["midr"],cache=r["cache"],
                   median_MHz=r["median_MHz"],raw_sha256=digest(raw),receipt_sha256=digest(path))


def main(args):
    pins = read(BASE/"replays.csv")
    pin = {x["family"]:x for x in pins}
    require(len(pins)==len(pin),"duplicate replay")
    validate_suite(pin,args.images)
    out = []
    for name in published(args.through):
        rows = list(results(name,pin[name],not args.receipts_only))
        out.extend(rows)
        print(name,len(rows),sum(r["batches"] for r in rows),flush=True)
    intervals([(datetime.fromisoformat(r["began"]),datetime.fromisoformat(r["ended"]),
                r["family"]) for r in out])
    require(len({(r["midr"],r["cache"]) for r in out})==1,"CPU identification differs")
    print("replays",sum(int(r["checked"]) for r in pins),"completed series",len(out),
          "batches",sum(r["batches"] for r in out),"flags",sum(r["bad"] for r in out))
    if args.through is None:
        output(BASE/"runs.csv",out,args.check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--images",action="store_true",help="also verify ignored kernels, inputs and QEMU receipts")
    cli.add_argument("--through",choices=NAMES,help="audit an initial subset without writing an index")
    cli.add_argument("--check",action="store_true",help="compare the published runs.csv instead of writing it")
    cli.add_argument("--receipts-only",action="store_true",help="skip full schedule and result recomputation")
    args = cli.parse_args()
    require(not args.receipts_only or args.check or args.through,"a new index needs a full audit")
    main(args)
