"""Verify the header-based choice during preparation in a separate A32 replay."""
if __package__:
    from . import cursor
else:
    import cursor

c = cursor.c
FLAG = 2147483664
NAMES = ("prune-choice", "cursor-merge", "cursor-reg", "cursor-auto")

if __name__ == "__main__":
    c.o.main(cursor.SUITES, cursor.series, names=NAMES, info=c.INFO, flag=FLAG,
             phases=c.PHASES, traffic=c.traffic)
