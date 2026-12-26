"""Validate fixed-width ten-byte left plans and identical circular work."""
from armprobe.report import require
import row_circle


NAMES = ("dense", "direct16", "match-one", "local6", "ten", "circle", "circle2", "circle10")
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 4 for ref in NAMES[:i]]


def sizes(ref):
    out = row_circle.sizes(ref)
    m = int(ref["m"])
    out["ten"] = (10*m+3722, 12600)
    out["circle10"] = (10*m+4*463, 8*7232)
    return out


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "compact circle roster")
    for key, plan in plans.items():
        expected = sizes(refs[key])
        require(plan == {name: expected[name] for name in NAMES}, key+": compact circle storage")


class Pack:
    NAMES = ("setup-ten", "setup-circle", "setup-circle-go", "setup-circle10")
    PAIRS = [("setup-circle10", ref) for ref in NAMES[:-1]]
    HORIZONS = (1,)
    CORE = NAMES
    meta = staticmethod(row_circle.Pack.meta)

    @staticmethod
    def check_plans(refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "compact circle setup inventory")
        for key, plan in plans.items():
            expected = sizes(refs[key])
            require(plan == {name: expected[name.removeprefix("setup-").removesuffix("-go")]
                             for name in Pack.NAMES}, "compact circle setup storage")
