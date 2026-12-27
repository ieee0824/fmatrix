"""Aggregate measured A32 counts at fixed comparisons, without converting them to times."""
from argparse import ArgumentParser
from statistics import median

from armprobe.report import require
from row_a32_arm import ROOT, NAMES, read, output
from row_a32_plan import actual

COMPARISONS = ("sign-one/once","sign-all/proof","sign-all/price","ham-all/once",
               "sign-all/ham-all","sign-all/sign-one","clean/price","sign-all/direct-or-csr")
BANDS = ("public","columns","edge","interior","coverage","all")


def report():
    inputs = read(ROOT/"cases.csv")
    rows = read(ROOT/"arm/counts.csv")
    plans = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
    counts = {(r["case"],r["method"],r["phase"]):r for r in rows}
    require(len(rows)==len(counts)==len(inputs)*len(NAMES)*2==648,"missing ARM traces")
    for r in inputs:
        c = r["case"]
        for key in NAMES[1:]:
            require(int(counts[c,key,"full"]["insns"])==274+actual(r,plans[c,key]),"instruction cost")

    def ins(c,key,phase="full"):
        return int(counts[c,key,phase]["insns"])

    def mem(c,key):
        x = counts[c,key,"full"]
        return int(x["left_B"])+int(x["work_B"])

    for band in BANDS:
        cases = [x["case"] for x in inputs if band in ("all",x["band"])]
        for pair in COMPARISONS:
            a,b = pair.split("/")
            ratios = [ins(c,b)/ins(c,a) for c in cases]
            setup = [ins(c,b,"setup")/ins(c,a,"setup") for c in cases]
            recoup = [max(1,(ins(c,a,"setup")-ins(c,b,"setup"))//(ins(c,b)-ins(c,a))+1)
                      for c in cases if ins(c,a)<ins(c,b)]
            yield dict(band=band,method=a,reference=b,n=len(cases),
                       fewer=sum(x>1 for x in ratios),more=sum(x<1 for x in ratios),
                       equal=ratios.count(1),ratio=f"{median(ratios):.7f}",
                       least=f"{min(ratios):.7f}",most=f"{max(ratios):.7f}",
                       setup_ratio=f"{median(setup):.7f}",
                       saving=sum(ins(c,b)-ins(c,a) for c in cases),
                       left_and_work=sum(mem(c,a) for c in cases),
                       ref_left_and_work=sum(mem(c,b) for c in cases),
                       fewer_bytes=sum(mem(c,a)<mem(c,b) for c in cases),
                       recoup_fewer_median=median(recoup) if recoup else "")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    output(ROOT/"summary.csv",report(),args.check)
