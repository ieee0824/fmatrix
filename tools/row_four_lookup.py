"""Check storage for two quartet tables and both digit expansion strategies."""
from armprobe.report import require
import row_circle
import row_circle_ten


QUARTETS = ("quartet", "overlap", "quartet-wide", "overlap-wide")
NAMES = ("dense", "match-one", "circle", "vector", *QUARTETS)
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 3 for ref in NAMES[:i]]


def sizes(ref):
    result = row_circle_ten.sizes(ref)
    result["vector"] = result["circle10"]
    for name in QUARTETS:
        n = 464 if name.startswith("overlap") else 336
        result[name] = (10*int(ref["m"])+n*(8 if name.endswith("-wide") else 4), 57856)
    return result


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "quartet roster")
    for key, plan in plans.items():
        expected = sizes(refs[key])
        require(plan == {name: expected[name] for name in NAMES}, key+": quartet storage")


class Pack:
    CORE = tuple("setup-"+x for x in ("circle", "circle10", *QUARTETS))
    NAMES = CORE
    HORIZONS = (1,)
    meta = staticmethod(row_circle.Pack.meta)

    def __init__(self):
        self.PAIRS = [(new, ref) for i, new in enumerate(self.NAMES) if i >= 2 for ref in self.NAMES[:i]]

    @staticmethod
    def check_plans(refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "quartet setup inventory")
        for key, plan in plans.items():
            expected = sizes(refs[key])
            require(plan == {name: expected[name.removeprefix("setup-")]
                             for name in Pack.NAMES}, "quartet setup storage")
