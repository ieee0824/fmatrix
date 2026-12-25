"""Isolate the cost of gathering the same four-lane partials with fewer instructions."""
if __package__:
    from . import factor_report as fr, gather as s
else:
    import factor_report as fr
    import gather as s

DEFAULT = fr.DEFAULT.parent/"chain-gather"
EXTRA = ((4, 2), (5, 3), (4, 0), (5, 1), (5, 4), (5, 0))


def render(stream, verify=False):
    return fr.render(stream, verify, study=s, comparisons=fr.COMPARISONS+EXTRA)


if __name__ == "__main__":
    fr.base.main(DEFAULT, render)
