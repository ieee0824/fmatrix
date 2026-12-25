"""Test shared signed partial products and the same two row-local decoders."""
if __package__:
    from . import rightmost as prev
else:
    import rightmost as prev

o, BASE, PHASES, series = prev.o, prev.BASE, prev.PHASES, prev.series
NAMES = ("words-8", "right-paired-8", "factor-words", "factor-paired")
SUITES = {k: v for k, v in prev.SUITES.items() if not k.endswith("edge")}
FLAG = 65536
INFO = prev.INFO+("classes", "references", "end_words")


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG)
