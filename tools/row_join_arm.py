"""ARM1176 cross-check for the five new layouts and their existing controls."""
from armprobe.report import require
import row_holes
import row_join
import row_width_arm

ROOT = row_join.ROOT
ARM = ("shape4", *row_join.NAMES[2:], "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(ARM[2:-2], 2) for b in (*ARM[:i], "direct16", "dense")]
STATIC = {k: n*2+aux for k, (_, n, aux) in row_join.FRESH.items() if k != "expand17"}


def archive(write=False):
    return {name: (None, dict(v, joined="1")) for name, (_, v) in row_width_arm.archive(write).items()}


def sizes(r):
    costs = row_join.costs(r, arm=True)
    costs["shape4"] = row_holes.costs(r, arm=True)["shape4"]
    return costs


def guest_reads(method, r):
    require(method in ARM[2:-2], "unexpected shared window method")
    if method == "short2":
        return row_holes.guest_reads(method, r)
    return 0, 16
