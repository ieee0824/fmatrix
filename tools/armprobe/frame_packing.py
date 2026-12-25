"""Compare the two-pass absolute stream with direct emission in the frame study."""
import argparse
from collections import defaultdict
from pathlib import Path
from statistics import median

if __package__:
    from . import frame_report as fr
else:
    import frame_report as fr

DEFAULT = fr.DEFAULT.parent/"chain-frames-direct"


def load(folder):
    with (folder/"unified.csv").open() as f:
        return fr.read(f)


def render(folder):
    raw,tight = load(folder.parent/"chain-frames"),load(folder)
    fr.require(raw.keys()==tight.keys(),"case list")
    grouped = defaultdict(list)
    rows = []
    for key in sorted(raw):
        s,case = key
        for t in fr.f.NAMES:
            for phase in fr.f.PHASES:
                u,v = raw[key][t][phase],tight[key][t][phase]
                checks = [k for k in fr.FIELDS if k!="arena_B"]
                if phase!="left":
                    checks += ["insns","read_B","write_B","bcc","work_read_B","dst_write_B"]
                fr.require(all(u[k]==v[k] for k in checks),f"changed product {key} {phase} {t}")
        label = s+("-shuffle" if s!="shuffle" and case.endswith("-shuffle") else "")
        x,y = raw[key]["frame-8"]["left"],tight[key]["frame-8"]["left"]
        w = tight[key]["words-8"]["left"]
        group = dict(suite=label,case=case,records=y["records"],groups=y["groups"],
                     retained_B=y["retained_B"],original_B=w["retained_B"],
                     words_B=w["arena_B"],previous_B=x["arena_B"],direct_B=y["arena_B"],
                     saved_B=x["arena_B"]-y["arena_B"],words_left=w["insns"],
                     previous_left=x["insns"],direct_left=y["insns"],
                     words_fresh=tight[key]["words-8"]["fresh"]["insns"],
                     frame_fresh=tight[key]["frame-8"]["fresh"]["insns"])
        rows.append(group)
        grouped[label].append(group)
        if not s.endswith("edge"):
            grouped["regular"].append(group)
    results = []
    for s,items in sorted(grouped.items()):
        d = dict(suite=s,cases=len(items))
        for k in ("B","left"):
            for ref in ("previous","words"):
                field = f"{k}_vs_{ref}"
                ratios = [r["direct_"+k]/r[ref+"_"+k] for r in items]
                d[field+"_median"] = f"{median(ratios):.8f}"
                d[field+"_wins"] = sum(r<1 for r in ratios)
                d[field+"_losses"] = sum(r>1 for r in ratios)
        results.append(d)
    return {name+".csv":fr.base.cr.hr.pr.panel_cost.csv_report(table) for name,table in
            (("packing",rows),("packing_groups",results))}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path,default=DEFAULT)
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    for name,text in render(args.dir).items():
        if args.check:
            fr.require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
