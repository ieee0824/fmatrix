"""Blocked ARM1176 comparisons of output layout, issue order and PLD targets."""
import re

from kernel_trial import MODES, REF, Trial, main
from usbcheck import PATCH30

MODES.update({name:61+i for i,name in enumerate(PATCH30)})
STATUS=re.compile(r"SD=1 slot=0 generation=5 app=58656 CRC=0b071e98 sd_error=00000000 USB=1")
# All comparisons are within one input width and one instance of bench.
# Use precisely the data of the v29 controls and sweep, including the
# wider references required by two of the previous fixtures.
SAMPLES={
    "small":("diagonal",2011,"128,255x257x259,512,768"),
    "tall":("diagonal",3041,"513x768x385,1024,4096x1024x192,8192x1024x96"),
    "depth":("diagonal",3049,"2048x2048x256,4096x4096x96"),
    "deep":("diagonal",3049,"8192x8192x24"),
    "noisy":("noisy",2017,"512"),
}


def variants(bits,experiment):
    stem=f"patch{bits}"
    rows=(stem+"-combined" if bits==8 else stem+"-pipe",
          stem+"-scalar" if bits==8 else stem+"-combined",stem+"-vector",stem+"-nop")
    panels=(stem+"-panel",stem+"-panel-scalar",stem+"-panel-vector",stem+"-panel-nop")
    if experiment=="issue":
        return rows+panels
    if experiment=="hint":
        return tuple(stem+p+"-"+h for p in ("","-panel")
                     for h in ("nop","pld-c","pld-ref","pld-both"))
    raise ValueError(experiment)


def make_cases():
    cases={"before":REF}
    for i,(name,t) in enumerate(SAMPLES.items()):
        for experiment in ("issue","hint") if i%2==0 else ("hint","issue"):
            for width in ((16,) if name in ("noisy","deep") else (8,16) if i%2==0 else (16,8)):
                key=f"{name}-{experiment}-{width}"
                cases[key]=(*t,variants(width,experiment))
    cases["after"]=REF
    return cases


CACHE30=Trial(30,"cache",make_cases(),STATUS)

if __name__=="__main__":
    main(CACHE30)
