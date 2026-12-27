"""Repeat every small grid row count with and without a 31-row scalar tail."""
from argparse import ArgumentParser

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_fragments
import row_grid
import row_groups
import row_holdout
import row_match
from row_order import output
import scan_common

ROOT = row_grid.ROOT/"aligned"
NAMES, PAIRS = row_grid.NAMES, row_grid.PAIRS
SAME = ("seed", "suite", "k", "n", "degree", "pairs", "last", "bands", *row_fragments.PLANS)


def generate():
    refs = row_grid.archive(True)
    for m in row_grid.SIZES:
        for suite, seed, p in row_holdout.problems(m, 2026122701, row_grid.SUITES):
            orig = refs[p.case]
            raw, inputs, answer = row_groups.raw_input(p)
            require((inputs, answer) == (orig["inputs"], orig["answer"]), "different original")
            # A duplicate produces no new pair, no new interval and no new distance.
            q = Problem(f"{suite}-{m+1}", m+1, p.k, p.n, p.a+p.a[:p.k], p.b)
            frame, inputs, answer = row_groups.raw_input(q)
            right = 64+m*128
            out = right+512
            require(frame[64:right] == raw[64:right] and frame[right:right+128] == raw[64:192]
                    and frame[right+128:out+128] == raw[right:out]
                    and frame[out+128:-16] == raw[out:out+16*m] and frame[-16:] == raw[out:out+16],
                    "inconsistent left, right or extra output")
            counts = row_match.count(frame, m+1)
            left, work = row_match.layout(m+1, counts["spills"])
            r = dict(suite=suite, case=q.case, seed=seed, m=m+1, k=128, n=4, degree=16,
                     inputs=inputs, answer=answer, **counts, left_B=left, work_B=work)
            r.update(row_fragments.intervals(frame, r))
            require(all(str(r[k]) == orig[k] for k in SAME), "changed lookup positions")
            factor_inputs.check(frame, r)
            (row_match.FIXTURES/(q.case+".pmm1")).write_bytes(frame)
            yield r


def archive(write=False):
    original = row_grid.archive(write)
    rows = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).exists() for r in rows):
        output(ROOT/"inputs.csv", generate(), True)
    refs = dict(original)
    for orig, r in zip(original.values(), rows, strict=True):
        m = int(orig["m"])+1
        name = f'{orig["suite"]}-{m}'
        require(m%32 == 0 and (int(r["m"]), r["case"]) == (m, name)
                and name not in refs and all(orig[k] == r[k] for k in SAME), "unaligned control")
        require(row_match.layout(m, int(r["spills"])) == (int(r["left_B"]), int(r["work_B"])),
                "wrong final block")
        if r["suite"] == "arcperm":
            require(refs[f"arc-{m}"]["answer"] == r["answer"], "permutation changed result")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    return refs


def check_plans(refs, actual):
    require(len(refs) == 48 and refs.keys() == actual.keys(), "alignment roster")
    for rem in (31, 0):
        subset = {k:v for k, v in refs.items() if int(v["m"])%32 == rem}
        row_grid.check_plans(subset, {k:actual[k] for k in subset})


def report(replication=False):
    root = scan_common.folder("row-aligned", True)
    if replication:
        root = root/"replication"
    require((root/"program.sha256").read_bytes() == (scan_common.folder("row-grid", True)/"program.sha256").read_bytes(),
            "different executable in tail control")
    cases = archive()
    results = {(r["case"], r["reference"]):r for r in row_compact.read(root/"paired.csv")
               if r["method"] == "part4"}
    times = [{(r["case"], r["method"]):float(r["time_ns"])
              for r in row_compact.read(path/"timings.csv")} for path in (root, root/"repeat")]
    for name, r in cases.items():
        m = int(r["m"])
        if m%32 == 0:
            continue
        peer = f'{r["suite"]}-{m+1}'
        for ref in ("dense", "match-one"):
            a, b = results[name, ref], results[peer, ref]
            row = dict(suite=r["suite"], case=name, aligned=peer, reference=ref,
                       tail=a["decision"], full=b["decision"])
            for i, data in enumerate(times, 1):
                row[f"tail_speed{i}"] = a[f"speed{i}"]
                row[f"full_speed{i}"] = b[f"speed{i}"]
                for label, method in (("reference", ref), ("part4", "part4")):
                    ratio = data[name, method]/data[peer, method]
                    row[f"{label}_tail_over_full{i}"] = f"{ratio:.8f}"
            yield row


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--report", action="store_true")
    parser.add_argument("--replication", action="store_true", help="also check the replicate pair")
    args = parser.parse_args()
    if args.report:
        output(ROOT/"control.csv", report(), args.check)
        if args.replication:
            output(ROOT/"replication.csv", report(True), args.check)
    else:
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "cases in 24 pairs")
