"""Reproduce file products. Only 'run' communicates with the attached Pi.

  python3 tools/products.py plan ram square
  python3 tools/products.py run ram square --out build/first
  python3 tools/products.py run panels scaled --out build/paired

Build fmfiles and fmctl first. Redirect stdout to a new JSONL file. The
input byte hashes are checked before opening the device. No SD updates.
"""
import argparse
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import random
import subprocess
import sys
import time
from tempfile import TemporaryDirectory


@dataclass(frozen=True)
class Case:
    directory: str
    kind: str
    seed: int
    dims: tuple
    formats: tuple
    rounds: int = 1


IMAGES = ("packed", "packed+return", "affine8-slab+return", "csr8+return", "tile8-128+return",
          "pair8+return")

MATCH = ("pair8+return", "pair8-match+return")
CASES = {
    "ram": Case("ram-8192", "blocks", 271, (8192, 8192, 1024), ("combined",)),
    "square": Case("square-4096", "blocks", 271, (4096, 4096, 4096), ("combined",)),
    "row16": Case("ram-8192", "blocks", 271, (8192, 8192, 1024), ("row16-combined+return",)),
    "axes": Case("axes-8192", "axes", 167, (8192, 8192, 1024), ("scaled8-slab",)),
    "chess": Case("chess-3196", "chess", 31, (3196, 36, 3196), ("signs+return",)),
    "output": Case("return-1024", "blocks", 271, (1024, 1024, 1024),
                   ("row16-combined", "row16-combined+return"), 6),
    "output-random": Case("random-512", "random", 31, (512, 512, 512),
                          ("packed", "packed+return"), 6),
    "panels": Case("random-512", "random", 31, (512, 512, 512),
                   ("packed", "adaptive", "adaptive24"), 6),
    "scaled": Case("axes-512", "axes", 167, (512, 512, 512),
                   ("packed", "scaled8", "scaled8-slab"), 6),
    "mnist": Case("mnist-1024", "mnist", 701, (1024, 784, 1024), IMAGES, 6),
    "cross": Case("cross-1024", "mnist-cross", 701, (1024, 784, 1024), IMAGES, 6),
    "gram": Case("gram-4096", "mnist", 701, (4096, 784, 4096),
                 ("tile8-128+return", "pair8+return")),
    "match": Case("mnist-1024", "mnist", 701, (1024, 784, 1024), MATCH, 6),
    "match-cross": Case("cross-1024", "mnist-cross", 701, (1024, 784, 1024), MATCH, 6),
    "match-tail": Case("tail-512", "mnist-tail", 701, (512, 784, 512),
                       ("packed+return", "vector4+return", *MATCH), 6),
    "match-gram": Case("gram-4096", "mnist", 701, (4096, 784, 4096), ("pair8-match+return",)),
    "diagonal": Case("diagonal-512", "diagonal", 2011, (512, 512, 512),
                     ("vector4-w32h128+return", "dsp-slab+return", "row16-combined+return",
                      "patch+return", "patch16+return", "patch16-combined+return"), 6),
    "normal": Case("normal-512", "normal", 2047, (512, 512, 512),
                   ("vector4-w32h128", "vector4-w32h128-24", "panel4", "panel4-24"), 6),
    "diagonal-large": Case("diagonal-8192", "diagonal", 2011, (8192, 8192, 1024),
                           ("row16-combined+return", "patch16-combined+return")),
}


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def inputs(case, generator="build/fmfiles"):
    folder = Path("build") / case.directory
    m, k, n = map(str, case.dims)
    shape = ["-m", m, "-k", k, "-n", n]
    if not folder.exists():
        subprocess.run([generator, "-dir", folder, "-seed", str(case.seed),
                        "-kind", case.kind, *shape], check=True, stdout=sys.stderr)
    a, b = folder / "a.f32", folder / "b.f32"
    expected = {}
    for row in Path("results/files.sha256").read_text().splitlines():
        checksum, file = row.split()
        expected[Path(file)] = checksum
    for path in a, b:
        if digest(path) != expected[path]:
            raise ValueError(f"wrong input bytes in {path}")
    return [*shape, "-a", a, "-b", b, "-stream", "-json"]


def trials(case):
    order = list(case.formats)
    rng = random.Random(223)
    for r in range(case.rounds):
        if r % 2:
            order.reverse()
        else:
            rng.shuffle(order)
        for i, method in enumerate(order):
            yield r, i, method


def options(method):
    fmt = method.split("+")[0]
    return ["-format", fmt] + (["-pack-output"] if "+" in method else [])


def run_case(name, dest, plan_client, client="build/fmctl", generator="build/fmfiles"):
    case = CASES[name]
    args = inputs(case, generator)
    m, k, n = case.dims
    if dest is None:
        for method in case.formats:
            result = subprocess.run([plan_client, *args, *options(method), "plan"],
                                    stdout=subprocess.PIPE, check=True)
            print(json.dumps(dict(case=name, pack_output="+" in method, **json.loads(result.stdout))), flush=True)
        return
    outputs = {}
    # All candidate methods in a case have identical rounding for these
    # fixtures. Keep one copy of each output, compare all repetitions.
    with TemporaryDirectory(dir=dest) as scratch:
        for r, order, method in trials(case):
            print(name, method, r, file=sys.stderr, flush=True)
            path = Path(scratch) / f"{name}-{method}-{r}.f32"
            load_before = os.getloadavg()[0]
            started = time.perf_counter_ns()
            result = subprocess.run([client, *args, *options(method), "-verify",
                                     "-out", path, "mul"], stdout=subprocess.PIPE, check=True)
            wall = time.perf_counter_ns() - started
            record = json.loads(result.stdout)
            record.update(process_ns=wall, load1_before=load_before, load1_after=os.getloadavg()[0])
            if (record["format"] != method.split("+")[0] or record["verified_elements"] != m*n
                    or ("+" in method and record["version"] < 20)
                    or record["output_bytes"] != 4*m*n or path.stat().st_size != 4*m*n
                    or not record["stream"] or not record["fits"]):
                raise ValueError(record)
            if case.kind in ("blocks", "chess", "mnist", "mnist-cross", "mnist-tail", "diagonal") and record["max_normalized_error"] != 0:
                raise ValueError("exact result expected")
            if name == "square" and record["checksum"] != "64465a80":
                raise ValueError("disagreement with independent on-board sweep")
            sha = digest(path)
            if outputs and sha not in outputs.values():
                raise ValueError(f"{name}: result differs from earlier methods")
            if method not in outputs:
                path.rename(dest / f"{name}-{method}.f32")
                outputs[method] = sha
            print(json.dumps(dict(case=name, round=r, order=order, output_sha256=sha, pack_output="+" in method,
                                  **record)), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("op", choices=("plan", "run"))
    parser.add_argument("cases", choices=CASES, nargs="+")
    parser.add_argument("--out", type=Path, help="a new local directory under build/")
    parser.add_argument("--plan-client", default="build/fmctl", help="offline plan executable")
    parser.add_argument("--client", default="build/fmctl", help="USB client used only by run")
    parser.add_argument("--generator", default="build/fmfiles", help="input file generator")
    args = parser.parse_args()
    if len(set(args.cases)) != len(args.cases):
        parser.error("duplicate case")
    if args.op == "run":
        if not args.out or args.out.parent != Path("build") or args.out.name in ("", ".", ".."):
            parser.error("specify --out build/NEW-NAME")
        args.out.mkdir(mode=0o700)
    elif args.out:
        parser.error("plan is offline and needs no output directory")
    for case in args.cases:
        run_case(case, args.out, args.plan_client, args.client, args.generator)


if __name__ == "__main__":
    main()
