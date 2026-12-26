"""Check identical cyclic ranks and storage for four transfer schedules."""
from armprobe.report import require
import row_circle_ten

NAMES = ("dense", "match-one", "circle", "circle10", "wide", "vector", "integer")
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 3 for ref in NAMES[:i]]


def check_plans(refs, plans, names=NAMES):
    require(refs.keys() == plans.keys() and len(refs) == 15, "register transfer roster")
    for key, plan in plans.items():
        costs = row_circle_ten.sizes(refs[key])
        require(plan == {name: costs[name if i < 3 else "circle10"]
                         for i, name in enumerate(names)}, key+": transfer storage")


class Dual:
    NAMES = ("dense", "match-one", "circle", "circle10", "vector", "dual", "dual-alt")

    def __init__(self):
        self.PAIRS = [(new, ref) for i, new in enumerate(self.NAMES) if i >= 3 for ref in self.NAMES[:i]]

    def check_plans(self, refs, plans):
        check_plans(refs, plans, self.NAMES)
