"""Compare just the packing pass, then the in-workspace alignment step."""
import argparse
import csv
from pathlib import Path
from statistics import median

if __package__:
    from . import pairs_report as pr
else:
    import pairs_report as pr

require,lp = pr.require,pr.lp
DEFAULT = pr.DEFAULT.parent/"chain-pairs-aligned"


def load(folder,tiny=False):
    with (folder/"unified.csv").open() as f:
        data = pr.read(f,tiny=tiny)
    return {(s,name,t):pr.summarize(v) for (s,name),g in data.items() for t,v in g.items()}


def equal(prev,curr):
    require(prev.keys()==curr.keys(),"missing stage")
    for key,x in prev.items():
        y = curr[key]
        require(all(x[t]==y[t] for t in pr.INFO if t not in ("arena_B","phase")),
                f"changed operand, case, or representation {key}")


def pack(before,direct):
    equal(before,direct)
    changes = []
    for key,r in sorted(direct.items()):
        s,name,t = key
        x = before[key]
        if t!="local-pairs" or s=="ragged" and r["b_skew"]:
            continue
        group = s+("-shuffle" if s!="shuffle" and name.endswith("-shuffle") else "")
        base = before[s,name,"local-chain"]
        changes.append(dict(suite=group,case=name,layout=r["layout"],retained_B=r["retained_B"],
                            chain_arena_B=base["arena_B"],previous_arena_B=x["arena_B"],
                            direct_arena_B=r["arena_B"],saved_B=x["arena_B"]-r["arena_B"],
                            old_stream_B=base["records"]*4,
                            chain_left=base["left_insns"],previous_left=x["left_insns"],
                            direct_left=r["left_insns"],previous_fresh=x["fresh_insns"],
                            direct_fresh=r["fresh_insns"]))
    return changes


def skew(direct,aligned):
    equal(direct,aligned)
    trials = []
    for key,r in sorted(aligned.items()):
        s,name,t = key
        x = direct[key]
        require(x["arena_B"]==r["arena_B"],"right alignment changed allocation")
        if s not in ("tiny","ragged"):
            continue
        zero = s,name[:-1]+"0",t
        trials.append(dict(suite=s,case=name,method=t,k=r["k"],n=r["n"],layout=r["layout"],
                           b_skew=r["b_skew"],work_B=r["work_B"],
                           prev_insns=x["fresh_insns"],curr_insns=r["fresh_insns"],
                           delta=r["fresh_insns"]-x["fresh_insns"],
                           ratio=f"{r['fresh_insns']/x['fresh_insns']:.8f}",
                           prev_penalty=x["fresh_insns"]-direct[zero]["fresh_insns"],
                           curr_penalty=r["fresh_insns"]-aligned[zero]["fresh_insns"],
                           delta_reads=r["read_B"]-x["read_B"],delta_writes=r["write_B"]-x["write_B"]))
    return trials


def render(root):
    before = load(root/"chain-pairs")
    direct = load(root/"chain-pairs-direct")
    aligned = load(root/"chain-pairs-aligned")
    pack_rows = pack(before,direct)
    skew_rows = skew(direct,aligned)+skew(load(root/"chain-pairs-tiny",True),
                                         load(root/"chain-pairs-tiny-aligned",True))
    pack_groups = []
    for s in sorted({r["suite"] for r in pack_rows}):
        rows = [v for v in pack_rows if v["suite"]==s]
        result = dict(suite=s,cases=len(rows))
        for quantity in ("arena_B","left","fresh"):
            for source in (("previous","chain") if quantity!="fresh" else ("previous",)):
                key = quantity+"_vs_"+source
                vals = [r["direct_"+quantity]/r[source+"_"+quantity] for r in rows]
                result[key+"_ratio"] = f"{median(vals):.8f}"
                result[key+"_wins"] = sum(x<1 for x in vals)
                result[key+"_losses"] = sum(x>1 for x in vals)
        pack_groups.append(result)
    skew_groups = []
    for s,n in (("ragged",4),("ragged",7),("tiny",4)):
        for t in lp.NAMES:
            for shifted in (False,True):
                rows = [r for r in skew_rows if (r["suite"],r["n"],r["method"],bool(r["b_skew"]))==
                        (s,n,t,shifted)]
                ratios = [r["curr_insns"]/r["prev_insns"] for r in rows]
                skew_groups.append(dict(suite=s,n=n,method=t,shifted=int(shifted),cases=len(rows),
                    wins=sum(x<1 for x in ratios),losses=sum(x>1 for x in ratios),
                    min_ratio=f"{min(ratios):.8f}",median_ratio=f"{median(ratios):.8f}",
                    max_ratio=f"{max(ratios):.8f}",median_previous_penalty=median(r["prev_penalty"] for r in rows),
                    median_current_penalty=median(r["curr_penalty"] for r in rows)))
    return {key+".csv":pr.pr.panel_cost.csv_report(value) for key,value in
            (("packing",pack_rows),("packing_groups",pack_groups),
             ("alignment",skew_rows),("alignment_groups",skew_groups))}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path,default=DEFAULT)
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    for name,text in render(args.dir.parent).items():
        if args.check:
            require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
