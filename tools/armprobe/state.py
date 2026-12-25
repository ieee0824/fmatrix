"""Hold the decoder and optimal layout fixed, vary the coefficient search."""
if __package__:
    from . import joint
else:
    import joint

c = joint.c
FLAG = 16777216
NAMES = ("joint-exact", "joint-state", "joint-auto")
SUITES = joint.SUITES
series = joint.series

if __name__ == "__main__":
    c.o.main(SUITES, series, names=NAMES, info=c.INFO, flag=FLAG, phases=c.PHASES, traffic=c.traffic)
