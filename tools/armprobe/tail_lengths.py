"""Derive per-segment tail histograms from signed matrix supports."""
import csv
import io

if __package__:
    from . import fork_cases as fc
    from .report import require
else:
    import fork_cases as fc
    from report import require


sc = fc.sc
KEY = ["suite", "case", "layout"]
BINS = [f"{stem}{r}" for stem in ("small", "large") for r in range(8)]


def target(name):
    return name == "armcsr" or name.startswith(("shared-", "near-", "charge-", "count-"))


def columns(rows, k, width, radius=0):
    for row in rows:
        counts = [0]*((k+width-1)//width)
        prev = -radius-1
        for j in sorted(row):
            segment = j//width
            if j-prev <= radius and prev//width == segment:
                prev = -radius-1
            else:
                counts[segment] += 1
                prev = j
        yield from counts


def shared(rows, name, record):
    pairs = sc.pairing(rows, name.split("-")[1])
    start = {j: i for i, pair in enumerate(pairs) for j in pair if j >= 0}
    slot = record.get("replace_slot", 0)
    if slot:
        require(pairs[-1][1] == -1 and 1 <= slot < len(pairs), "invalid fork slot")
        u, center = pairs[-1][0], record["repeated"]-1
        triple = {*pairs[slot-1], u}
        require(center in triple and len(pairs) <= 16384, "invalid fork center")
        leaves = triple - {center}
    for row in rows:
        occupied = {start[j] for j in row}
        if slot:
            occupied -= {slot-1, len(pairs)-1}
            yield len(occupied)+max(int(center in row), len(row & leaves))
        elif len(pairs) <= 16384:
            if pairs:
                yield len(occupied)
        else:
            count = [0]*((len(pairs)+16383)//16384)
            for index in occupied:
                count[index//16384] += 1
            yield from count


def generate(groups):
    out = io.StringIO()
    writer = csv.writer(out, lineterminator="\n")
    writer.writerow(KEY+BINS)
    for suite in (*fc.SUITES, "edges"):
        for p in (sc.problems(suite) if suite == "edges" else fc.problems(suite)):
            methods = groups[suite, p.name]
            _, meta = p.encode(True, True)
            require(all(methods["natural"]["mul"][k] == v for k, v in meta.items()), "input changed")
            rows = sc.support(p)
            for name, phases in sorted(methods.items()):
                if not target(name):
                    continue
                if name == "armcsr":
                    lengths = columns(rows, p.k, 65536)
                elif name.startswith("near-"):
                    radius = int(name.split("-")[1])
                    lengths = columns(rows, p.k, 16384//radius, radius)
                else:
                    lengths = shared(rows, name, phases["mul"])
                bins = [0]*16
                for n in lengths:
                    bins[(8 if n >= 8 else 0)+(n % 8)] += 1
                writer.writerow([suite, p.name, name]+bins)
    return out.getvalue()


def load(stream):
    reader = csv.DictReader(stream)
    require(reader.fieldnames == KEY+BINS, "histogram columns")
    out = {}
    for row in reader:
        require(None not in row and all(row.values()), "incomplete histogram")
        key = tuple(row[k] for k in KEY)
        require(key not in out and all(row[k].isascii() and row[k].isdecimal() for k in BINS),
                "duplicate or invalid histogram")
        out[key] = tuple(int(row[k]) for k in BINS)
    return out
