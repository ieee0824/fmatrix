"""Validate the additional high-digit tables and all prior comparison arms."""
from math import comb
from armprobe.report import require
import row_eleven

NAMES = row_eleven.NAMES+("ten",)
PAIRS = [("ten", ref) for ref in row_eleven.NAMES]+row_eleven.PAIRS


def check_plans(refs, plans):
    row_eleven.check_plans(refs, {k: {a: b for a, b in v.items() if a != "ten"} for k, v in plans.items()})
    overhead = 2*(512+comb(14, 3)+comb(26, 2))+4*comb(11, 4)
    for name, plan in plans.items():
        require(plan["ten"] == (10*int(refs[name]["m"])+overhead, 12600), name+": ten-byte layout")
