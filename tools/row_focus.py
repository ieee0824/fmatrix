"""Short, separate checks of left preparation and a changing-right horizon."""
from armprobe.report import require
import row_locality

PACK = "row-pack"
SERIES = "row-24"


class Focus:
    def __init__(self, mode):
        if mode == PACK:
            self.NAMES = ("setup-quota6", "setup-local6", "setup-vector6")
        elif mode == SERIES:
            self.NAMES = ("dense-24", "direct16-24", "quota6-24", "vector6-24")
        else:
            raise ValueError(mode)
        self.PAIRS = [(a, b) for i, a in enumerate(self.NAMES) for b in self.NAMES[:i]]
        require(set(self.NAMES) <= set(row_locality.NAMES), "unknown locality method")

    def check_plans(self, refs, plans):
        require(refs.keys() == plans.keys() and len(refs) == 2, "focus inventory")
        for key, plan in plans.items():
            m = int(refs[key]["m"])
            expected = {name: ((128*m, 512) if name.startswith("dense-") else
                               (16*m, 0) if name.startswith("direct16-") else (12*m, 12600))
                        for name in self.NAMES}
            require(plan == expected, key+": focus storage")
