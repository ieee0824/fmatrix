"""ARM1176-only comparisons for the verified small-integer plans."""
from armprobe.report import require
import row_projection
import row_union
import row_verified

ROOT = row_verified.ROOT
ARM = ("shape4", "slimdense", "degree3", "quick3", "quickbits3",
       "quick4", "quickbits4", "stream3", "stream4", "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(ARM[2:-2], 2)
         for b in (*ARM[:i], "direct16", "dense")]


def archive(write=False):
    return {name: (None, r) for name, r in row_verified.archive(write).items()
            if int(r["m"]) in row_projection.SIZES[:3]}


def costs(r):
    require(r["proposed"] == "1", "no rational fallback in guest")
    m, n, q, t = (int(r[x]) for x in ("m", "live", "q", "quick_terms"))
    ref = row_union.costs(r, arm=True)
    result = {method: ref[method] for method in ("direct16", "shape4", "dense")}
    stride = 16*((n+15)//16)
    result["slimdense"] = m*stride+n, 8*stride+4*n
    result["degree3"] = (4 if n <= 32 else 5)*m+n, 8*row_union.entries(n-1, 3)
    for method in ARM[3:-2]:
        body = (m*q+7)//8 if method.startswith(("quickbits", "stream")) else 4*m
        result[method] = body+4*t+2*(q+2), 8*row_union.entries(q, int(method[-1]))
    return result


def guest_reads(method, r):
    require(method in ARM[2:-2], "unexpected projection method")
    q = int(r["live"])-1 if method == "degree3" else int(r["q"])
    g = int(method[-1])
    return 8*(row_union.entries(q, g)-g), 8*g
