"""Check conversion-only and shared-table horizons of the packed quartet encoder."""
from armprobe.report import require
import row_circle
import row_four_lookup


class Pack:
    NAMES = ("setup-circle", "setup-overlap-wide", "setup-lookup-go", "setup-lookup-first", "setup-lookup")
    CORE = NAMES
    HORIZONS = (1,)
    meta = staticmethod(row_circle.Pack.meta)

    def __init__(self):
        self.PAIRS = [(new, ref) for i, new in enumerate(self.NAMES) if i >= 2 for ref in self.NAMES[:i]]

    @staticmethod
    def check_plans(refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "rank setup inventory")
        for key, plan in plans.items():
            expected = row_four_lookup.sizes(refs[key])
            require(plan == {name: expected["circle" if i == 0 else "overlap-wide"]
                             for i, name in enumerate(Pack.NAMES)}, "rank setup layout")


class Series(row_circle.Series):
    CORE = ("circle", "lookup", "dense-ready", "match-one-ready")
    HORIZONS = (1, 4, 16, 32, 64)

    def __init__(self):
        self.NAMES = tuple(f"{name}-{n:02d}" for n in self.HORIZONS for name in self.CORE)
        self.PAIRS = [(f"{new}-{n:02d}", f"{ref}-{n:02d}") for n in self.HORIZONS
                      for new in self.CORE[:2] for ref in self.CORE if ref.endswith("-ready")
                      or (new == "lookup" and ref == "circle")]

    def check_plans(self, refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "rank series inventory")
        for key, plan in plans.items():
            expected = row_four_lookup.sizes(refs[key])
            expected["lookup"] = expected["overlap-wide"]
            require(plan == {name: expected[name.rsplit("-", 1)[0].removesuffix("-ready")]
                             for name in self.NAMES}, "rank series layout")
