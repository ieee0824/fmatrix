"""ARM1176 versions of the 22-column address-extraction experiment."""
from armprobe.report import require
import row_holes
import row_width

ROOT = row_width.ROOT
ARM = ("shape4", "slimdense", "short2", "hole8",
       "wide24", "wide20", "wide19", "fixed18", "class17", "first17",
       "go17", "orbit17", "scale7", "scale6", "block17", "lookup17",
       "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(ARM[2:-2], 2) for b in (*ARM[:i], "direct16", "dense")]
STATIC = {"class17": 114, "first17": 72, "go17": 918, "orbit17": 918,
          "lookup17": 836*2+15652, "block17": 836*2+1995}


def archive(write=False):
    return {name: (None, dict(r, narrow="1")) for name, r in row_width.archive(write).items()
            if int(r["m"]) in row_holes.SIZES[:4]}


def sizes(r):
    out = row_width.costs(r, arm=True)
    out["shape4"] = row_holes.costs(r, arm=True)["shape4"]
    return out


def guest_reads(method, r):
    require(method in ARM[2:-2], "unexpected narrow method")
    if method == "short2":
        return row_holes.guest_reads(method, r)
    return 0, 16
