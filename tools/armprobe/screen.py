"""Prune with and without changing the instruction-priced plan, on the same inputs."""
if __package__:
    from . import price
else:
    import price

c = price.c
FLAG = 536870912
PAIRS = (("prune-256", "share-256"), ("prune-a32", "share-a32"), ("prune-choice", "share-choice"))
NAMES = tuple(method for pair in PAIRS for method in pair)+("share-cert",)
SUITES = {k: price.SUITES[k] for k in ("loopedge", "shareedge", "prior6", "heldout", "freshgraph",
                                      "newhb", "variable")}
series = price.series

if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
