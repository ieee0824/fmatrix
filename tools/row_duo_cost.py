"""Account for the two dispatch paths, one odd tail and the measured RHS cost."""
from argparse import ArgumentParser
from armprobe.report import require
from row_compact import read
from row_duo_arm import ROOT, MODES, NAMES
from row_order import output


# Relative to the two fixed costs of the earlier margin experiment.
# Fitted after QEMU, prior to hardware. Not a blind instruction prediction.
FIXED2 = dict(zip(MODES,(2,4,6,10,19,20),strict=True))
FIXED4 = dict(zip(MODES,(4,5,7,11,16,17),strict=True))


def cost(mode,n,m,parity,q):
    if n==2:
        setup = (105684 if parity else 88648) + FIXED2[mode]
        if mode in ("word","early"):
            return setup + 25*(m//2) + 15*(m%2)
        return setup + (22 if mode=="base" else 15)*m
    setup = (68992 if parity else 64958+25*q) + FIXED4[mode]
    return setup + (34 if mode=="base" else 23 if mode in ("word","early") else 25)*m


def regimes():
    for label in ("q28","q38","q136","parity"):
        parity = label=="parity"
        q = 0 if parity else int(label[1:])
        for mode in MODES:
            delta = lambda m:cost(mode,4,m,parity,q)-cost(mode,2,m,parity,q)
            # The smallest one-row gain is 23 - 15 = 8 in the word loop.
            # Check consecutive parities and use a discrete monotone search.
            require(min(delta(i+1)-delta(i) for i in (2,3))>=8,"monotonicity")
            lo,hi = 768,16384
            require(delta(lo)<=0<delta(hi),"bracket")
            while lo+1<hi:
                mid = (lo+hi)//2
                if delta(mid)>0:
                    hi = mid
                else:
                    lo = mid
            yield dict(order=label,mode=mode,first=hi,preceding=delta(lo),at=delta(hi),next=delta(hi+1))


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    data = read(ROOT/"arm/counts.csv")
    full = {(r["case"],r["method"]):int(r["insns"]) for r in data if r["phase"]=="full"}
    keys = {(r["case"],r["method"]):int(r["keys"]) for r in read(ROOT/"arm/work.csv")}
    cases = read(ROOT/"cases.csv")
    require(len(cases)==58 and len(full)==len(cases)*len(NAMES)==len(data)//2,"roster")
    for r in cases:
        c = r["case"]
        parity = r["shape"]=="parity"
        q = keys[c,"base4"]-512
        for label in NAMES:
            expect = cost(label[:-1], int(label[-1]), int(r["m"]), parity,q)
            require(full[c,label]==expect,f"{c} {label}: {full[c,label]} vs {expect}")
    output(ROOT/"thresholds.csv",list(regimes()),args.check)
    print("matched",len(full),"costs; 24 discrete thresholds")


if __name__=="__main__":
    main()
