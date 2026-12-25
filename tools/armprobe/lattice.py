"""Test the same optimal cuts with fewer candidate endpoints and grouped runs."""
if __package__:
    from . import share
else:
    import share

c = share.c
FLAG = 134217728
PAIRS = (("lattice-cut", "cut-dp256"), ("lattice-cut-sorted", "cut-sorted"),
         ("lattice-store", "share-256"), ("lattice-sorted", "share-sorted"),
         ("lattice-traffic", "share-traffic"), ("lattice-ordered-traffic", "share-ordered-traffic"))
NAMES = tuple(method for pair in PAIRS for method in pair)
SUITES = share.SUITES
series = share.series

if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
