"""Check each possible size of a smallest counterexample for a prescribed circumference."""
from argparse import ArgumentParser
import csv
import io
from pathlib import Path
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parent
TOP = ROOT.parents[4]


def rows(binary, extents, high):
    for length in extents:
        bound = max(14*length-14, 8*length+13)
        end = bound if high is None else min(bound, high)
        proc = subprocess.Popen([str(binary), "-length", str(length), "-lo", "6", "-hi", str(end),
                                 "-minimum", "6"], stdout=subprocess.PIPE, text=True)
        with proc:
            for r in range(6, end+1):
                line = proc.stdout.readline()
                parts = line.strip().split()
                if len(parts) != 12 or parts[-1] != "-":
                    raise RuntimeError((length, r, "inspect witness or solver failure", line))
                rec = dict(x.split("=") for x in parts[:-1])
                expected = dict(request=str(length), minimum="6", r=str(r), n=str(3*r), threshold=str(2*r-2), feasible="false",
                                steps="-1", cycle="0")
                if not expected.items() <= rec.items():
                    raise ValueError(line)
                print(length, r, rec["tries"], flush=True)
                yield dict(circumference=length, r=r, n=3*r, limit=bound, target=2*r-2,
                           found=0, tried=int(rec["tries"]), rejected_before_merge=int(rec["bound"]),
                           dominated=int(rec["dominated"]))
            if proc.stdout.readline() or proc.wait() != 0:
                raise RuntimeError("unexpected solver output")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--lengths", nargs="+", type=int, default=[4, 5, 6, 7])
    parser.add_argument("--hi", type=int)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if not set(args.lengths) <= set(range(4, 13)) or (args.hi is not None and args.hi < 6):
        parser.error("length 4..12, upper red count at least six")
    if max(args.lengths) > 7 and (args.hi is None or args.hi > 84):
        parser.error("exploratory lengths above seven require --hi <= 84")
    if args.out is None and (args.hi is not None or args.lengths != [4, 5, 6, 7]):
        parser.error("specify --out for a subset")
    (TOP/"build").mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=TOP/"build") as tmp:
        exe = Path(tmp)/"limited"
        subprocess.run(["go", "build", "-o", exe, "."], cwd=ROOT, check=True)
        result = list(rows(exe, args.lengths, args.hi))
    buf = io.StringIO()
    writer = csv.DictWriter(buf, fieldnames=result[0].keys(), lineterminator="\n")
    writer.writeheader()
    writer.writerows(result)
    path = args.out or (ROOT/"limited.csv")
    if args.check:
        if buf.getvalue() != path.read_text():
            raise ValueError("changed fixed-cycle census")
    else:
        path.write_text(buf.getvalue())
