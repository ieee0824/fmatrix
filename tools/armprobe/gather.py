"""Hold the factorization fixed while replacing only the final four-column sum."""
if __package__:
    from . import factors as f
else:
    import factors as f

o, BASE, PHASES, INFO = f.o, f.BASE, f.PHASES, f.INFO
SUITES, series = f.SUITES, f.series
NAMES = f.NAMES+("gather-words", "gather-paired")
FLAG = 131072


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG)
