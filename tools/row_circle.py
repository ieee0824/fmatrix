"""Test the minimum circular table with an unchanged adjacent decoder."""
from armprobe.report import require
import row_adjacent
import row_compact
import row_horizon


NAMES = ("dense", "direct16", "match-one", "local6", "adjacent2", "circle2")
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 4 for ref in NAMES[:i]]


def sizes(ref):
    result = row_adjacent.sizes(ref)
    result["circle"] = result["circle2"] = (12*int(ref["m"]), 7232*8)
    return result


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "circle roster")
    for key, plan in plans.items():
        expected = sizes(refs[key])
        require(plan == {name: expected[name] for name in NAMES}, key+": circle storage")


class Pack:
    NAMES = ("setup-adjacent", "setup-circle", "setup-circle-go")
    PAIRS = [("setup-circle", ref) for ref in ("setup-adjacent", "setup-circle-go")]
    HORIZONS = (1,)
    CORE = NAMES

    @staticmethod
    def meta(method, ref):
        return row_compact.cap(method, ref), 1

    @staticmethod
    def check_plans(refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "circle setup inventory")
        for key, plan in plans.items():
            expected = sizes(refs[key])
            require(plan == {name: expected[name.removeprefix("setup-").removesuffix("-go")]
                             for name in Pack.NAMES}, "circle setup storage")


class Series:
    CORE = ("adjacent", "circle", "dense-ready", "match-one-ready")
    HORIZONS = (1, 2, 3, 6, 9, 16, 64)
    meta = staticmethod(row_horizon.Horizon.meta)

    def __init__(self):
        self.NAMES = tuple(f"{name}-{n:02d}" for n in self.HORIZONS for name in self.CORE)
        self.PAIRS = [(f"{new}-{n:02d}", f"{ref}-{n:02d}") for n in self.HORIZONS
                      for new in self.CORE[:2] for ref in self.CORE if ref.endswith("-ready")
                      or (new == "circle" and ref == "adjacent")]

    def check_plans(self, refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "circle series inventory")
        for key, plan in plans.items():
            expected = sizes(refs[key])
            require(plan == {name: expected[name.rsplit("-", 1)[0].removesuffix("-ready")]
                             for name in self.NAMES}, "circle series storage")
