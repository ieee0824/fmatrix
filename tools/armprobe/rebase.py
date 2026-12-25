"""Rebase existing partial results between groups of 8192 columns."""
if __package__:
    from . import scans as s
else:
    import scans as s


if __name__ == "__main__":
    s.o.main({"rebase": 4}, s.series, names=s.REBASE, info=s.INFO,
             flag=s.REBASE_FLAG, phases=s.PHASES, traffic=s.c.traffic)
