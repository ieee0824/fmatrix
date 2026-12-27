"""Charge conversion to new plans while granting ready-to-use controls."""
from armprobe.report import require
import row_adjacent
import row_compact
import row_series


class Conversion:
    NAMES = ("setup-vector6", "setup-eight", "setup-adjacent", "setup-adjacent-go")
    PAIRS = [("setup-adjacent", ref) for ref in ("setup-vector6", "setup-eight", "setup-adjacent-go")]
    HORIZONS = (1,)
    CORE = NAMES

    @staticmethod
    def meta(method, ref):
        return row_compact.cap(method, ref), 1

    @staticmethod
    def check_plans(refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "adjacent setup inventory")
        for key, plan in plans.items():
            sizes = row_adjacent.sizes(refs[key])
            require(plan == {name: sizes["local6" if name == "setup-vector6" else "eight"]
                             for name in Conversion.NAMES}, "adjacent setup storage")


class Horizon:
    CORE = ("vector6", "eight", "adjacent", "dense-ready", "direct16-ready", "match-one-ready")

    def __init__(self, lengths):
        self.HORIZONS = lengths
        self.NAMES = tuple(f"{name}-{n:02d}" for n in lengths for name in self.CORE)
        self.PAIRS = [(f"{new}-{n:02d}", f"{ref}-{n:02d}") for n in lengths for new in self.CORE[:3]
                      for ref in self.CORE if ref != new and
                      (ref.endswith("-ready") or self.CORE.index(ref) < self.CORE.index(new))]

    @staticmethod
    def meta(method, ref):
        return row_series.cap(method, ref), int(method.rsplit("-", 1)[1])

    def check_plans(self, refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "adjacent series inventory")
        for key, plan in plans.items():
            sizes = row_adjacent.sizes(refs[key])
            sizes["vector6"] = sizes["local6"]
            require(plan == {name: sizes[name.rsplit("-", 1)[0].removesuffix("-ready")]
                             for name in self.NAMES}, "adjacent series storage")


MODES = {"row-adj-pack": Conversion(), "row-adj-short": Horizon((1, 4, 8, 12)),
         "row-adj-gap": Horizon((2, 3, 5, 6, 7)), "row-adj-nine": Horizon((9, 10, 11)),
         "row-adj-long": Horizon((16, 24, 32, 64))}
