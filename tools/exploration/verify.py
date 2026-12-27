"""Run independent numerical and combinatorial checks outside timing sessions."""
import argparse
import csv
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parent


def run(path, cmd, **kw):
    print("checking", path.relative_to(ROOT), flush=True)
    env = dict(os.environ)
    env.pop("PYTHONOPTIMIZE", None)
    return subprocess.run(cmd, cwd=path.parent, env=env, check=True, **kw)


def python_checks(public=False):
    # Each check lives with its own local helper modules. A fresh interpreter
    # avoids sharing module state (especially between check.py and equal.py).
    for group in ("bits", "columns", "streams", "triples", "windows", "rivals"):
        for path in sorted((ROOT/group).rglob("*.py")):
            flags = []
            local = path.relative_to(ROOT).as_posix()
            if local == "rivals/seventeenth/one/check_circuits.py":
                # The unrestricted 36-gate search intentionally ends with two
                # survivors. check_last_two.py verifies the remaining data.
                witness = run(path, [sys.executable, "-B", path.name, "--large", "--budget", "36",
                                     "--classes", "--forest", "--ordered-cone"], stdout=subprocess.PIPE)
                if witness.stdout != path.with_name("circuit36.txt").read_bytes():
                    raise RuntimeError("changed complete circuit search or survivor list")
                simpler = run(path, [sys.executable, "-B", path.name, "--large", "--budget", "36",
                                     "--classes", "--ordered-cone"], stdout=subprocess.PIPE)
                if simpler.stdout.splitlines()[-3:] != witness.stdout.splitlines()[-3:]:
                    raise RuntimeError("forest filter changed surviving histories")
            if local in ("rivals/seventeenth/codec/check_dual.py",
                         "rivals/seventeenth/modes/check_dual.py",
                         "rivals/seventeenth/build/check_dual.py"):
                flags.append("--all")
            if local == "rivals/seventeenth/modes/check_dual.py":
                flags.append("--cell")
            if local == "rivals/seventeenth/modes/check_product.py":
                flags.append("--shift")
            if local == "rivals/seventeenth/codec/check_hard.py":
                flags.append("--square")
            if local == "rivals/seventeenth/pricecheck/check.py":
                flags.append("--large")
            if path.relative_to(ROOT).as_posix() == "rivals/seventeenth/codec/check_cut_pairs.py":
                if not public:
                    continue
                flags.append("--regenerate")
            if path.relative_to(ROOT).as_posix() == "rivals/seventeenth/one/check_equality.py":
                flags.append("--extended")
            if path.relative_to(ROOT).as_posix() == "rivals/seventeenth/modes/check_full.py":
                run(path, [sys.executable, "-B", path.name, "--fixed"])
            if path.relative_to(ROOT).as_posix() == "rivals/seventeenth/cycle/check_bicycle.py":
                flags.append("--offline")
            if path.relative_to(ROOT).as_posix() == "rivals/seventeenth/modes/attached_cert.py":
                targets = ((5, 6, 1365), (6, 4, 1365), (7, 5, 31824), (8, 5, 167960),
                           (9, 6, 1352078), (10, 7, 7726160), (11, 8, 34597290), (12, 9, 129024480))
                for c, k, expected in targets:
                    result = run(path, [sys.executable, "-B", path.name, "13", str(c), str(k), "20000"],
                                 stdout=subprocess.PIPE, text=True)
                    parts = result.stdout.splitlines()[-1].split()
                    if parts[0] != "PASS" or int(parts[-1]) != expected:
                        raise RuntimeError(f"incomplete attached-cycle check for C={c} k={k}")
                continue
            if path.parent == ROOT/"rivals/sixteenth/codec" and path.name in ("expand.py", "compare.py"):
                # Only regenerate public-data views on explicit request.
                # The all-input arithmetic and size audit runs unconditionally.
                if public:
                    runs = [([], "public.csv"), (["--permute"], "permuted.csv")] if path.name == "expand.py" else [([], "fixture-panel.csv")]
                    for args, name in runs:
                        print("checking", path.relative_to(ROOT), name, flush=True)
                        result = subprocess.run([sys.executable, "-B", str(path), *args],
                                                cwd=ROOT.parents[1], stdout=subprocess.PIPE, check=True,
                                                env={k: v for k, v in os.environ.items() if k != "PYTHONOPTIMIZE"})
                        if result.stdout != path.with_name(name).read_bytes():
                            raise RuntimeError("public-data view differs from "+name)
                continue
            if path.relative_to(ROOT).as_posix() == "rivals/fourth/one/audit.py":
                flags.append("--logs")
            if path.relative_to(ROOT).as_posix() == "rivals/fourth/codec/check_more.py":
                flags.append("--18")
            if path.relative_to(ROOT).as_posix() == "rivals/thirteenth/table/windows.py":
                flags.append("--all")
            if path.relative_to(ROOT).as_posix() == "rivals/thirteenth/build/patch_cost.py":
                run(path, [sys.executable, "-B", path.name, "--extended"])
            if path.relative_to(ROOT).as_posix() == "rivals/twelfth/graph/pair_switch.py":
                flags.extend(["--steps", "1"])
            if path.relative_to(ROOT).as_posix() == "rivals/twelfth/modes/cliques.py":
                for seed in ("2", "3"):
                    run(path, [sys.executable, "-B", path.name, seed])
                continue
            if path.relative_to(ROOT).as_posix() == "rivals/twelfth/modes/sparse.py":
                flags.append("1")
            if path.relative_to(ROOT).as_posix() == "rivals/twelfth/modes/atlas.py":
                flags.extend(["1", "4", "1", "120"])
            if path.relative_to(ROOT).as_posix() == "rivals/twelfth/modes/half.py":
                # Re-run the successful bounded searches. The independent
                # check.py verifies both frozen witnesses separately.
                for groups in (4, 8):
                    run(path, [sys.executable, "-B", path.name, str(groups), "1"])
                continue
            run(path, [sys.executable, "-B", path.name, *flags])


def cpp_checks(where, compiler, all_rotations):
    for i, source in enumerate(sorted((ROOT/"rivals").rglob("*.cpp"))):
        program = where/str(i)
        adaptive = source.name == "adaptive.cpp"
        flags = ["-DPRINT_SURVIVORS"] if adaptive else []
        run(source, [compiler, "-std=c++17", "-O3", *flags, source.name, "-o", program])
        if source.name == "search.cpp" or adaptive:
            result = run(source, [program, "11", "25", "100000000"],
                         stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
            log = "survivors.log" if adaptive else "run11.log"
            if result.stdout != source.with_name(log).read_bytes():
                raise RuntimeError("cycle search differs from recorded output")
        elif source.parent == ROOT/"rivals/fourth/one":
            jobs = {"pairs.cpp": [([], "pairs.log")], "review.cpp": [([], "review.log")],
                    "verify.cpp": [([str(e), "0"], f"run{e}.log") for e in (26, 27, 28)]}[source.name]
            for args, log in jobs:
                result = run(source, [program, *args], stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
                if result.stdout != source.with_name(log).read_bytes():
                    raise RuntimeError(f"cycle search differs from {log}")
        elif source.name == "tree_frontier.cpp":
            for name, args in [("default", ["2", "10"]), ("more", ["11", "20"]),
                               ("larger", ["21", "26"]), ("plain", ["2", "8", "plain"]),
                               ("exact", ["2", "6", "exact"])]:
                result = run(source, [program, *args], stdout=subprocess.PIPE)
                if result.stdout != source.with_name(name+".log").read_bytes():
                    raise RuntimeError("different tree frontier "+name)
        elif source.name == "minplanes.cpp":
            result = run(source, [program], stdout=subprocess.PIPE, text=True)
            for target in ("n=14 normalized=2496144 sum=36 peak=3 ",
                           "n=16 normalized=1307504 sum=46 peak=3 "):
                if not any(line.startswith(target) for line in result.stdout.splitlines()):
                    raise RuntimeError("different projection minimum for "+target)
        elif source.parent == ROOT/"rivals/fifth/codec":
            run(source, [program])
        elif source.parent.name == "codec":
            run(source, [program]+(["all"] if all_rotations else []))
        else:
            raise RuntimeError("unregistered C++ check "+str(source))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--public", action="store_true", help="also regenerate compressed views from the four pinned UCI archives")
    p.add_argument("--cpp", action="store_true", help="include C++17 codes and cycle search")
    p.add_argument("--all-rotations", action="store_true", help="include C++17 and test all 128 rotations")
    p.add_argument("--only-cpp", action="store_true", help="skip Python checks, run C++17")
    p.add_argument("--full-trees", action="store_true", help="replay through 38 vertices and BFS the 22-column constructions")
    p.add_argument("--full-anchors", action="store_true", help="rerun all coloured cores (also enables Go checks)")
    p.add_argument("--go", action="store_true", help="also run the block decoder and graph checks")
    p.add_argument("--compiler", default=os.environ.get("CXX", "c++"))
    a = p.parse_args()
    if not a.only_cpp:
        python_checks(a.public)
    if a.go or a.full_anchors or a.full_trees:
        if a.public:
            print("checking Go and Python recut byte images", flush=True)
            subprocess.run([sys.executable, "-B", ROOT.parent/"row_recut_wire.py"], check=True)
            subprocess.run([sys.executable, "-B", ROOT.parent/"row_livecut.py", "--go", "--check"], check=True)
        anchor = ROOT/"rivals/seventeenth/anchors/main.go"
        run(anchor, ["go", "test", "-count=1", "."])
        for r, m, q in [(7, 19, 3), (7, 21, 4), (8, 18, 3), (9, 19, 2)]:
            args = ["go", "run", ".", "-red", str(r), "-blue", str(m), "-q", str(q)]
            if not a.full_anchors:
                args += ["-to", "2"]
            measured = run(anchor, args, stdout=subprocess.PIPE, text=True)
            with anchor.with_name(f"r{r}q{q}.csv").open() as f:
                saved = list(csv.DictReader(f))
            budget = r-1+q
            grid = [(budget, 0)]+[(e, h) for e in reversed(range(budget))
                                 for h in range(1, budget-e+1)]
            if [(int(row["red_edges"]), int(row["blue_anchors"])) for row in saved] != grid or \
                    any(int(row["found"]) for row in saved):
                raise RuntimeError(f"missing or positive anchor cells {r},{m},{q}")
            want = saved if a.full_anchors else [row for row in saved if int(row["blue_anchors"]) <= 2]
            if list(csv.DictReader(measured.stdout.splitlines())) != want:
                raise RuntimeError(f"different anchor search {r},{m},{q}")
        run(ROOT/"rivals/third/codec/check.go", ["go", "run", "."])
        run(ROOT/"rivals/seventeenth/leaves/main.go", ["go", "run", "."])
        run(ROOT/"rivals/seventeenth/leaves/defect_test.go", ["go", "test", "-count=1", "."])
        routes = ROOT/"rivals/seventeenth/routes/main.go"
        run(routes, ["go", "test", "-count=1", "."])
        examples = run(routes, ["go", "run", ".", "-examples"], stdout=subprocess.PIPE)
        if examples.stdout != routes.with_name("examples.csv").read_bytes():
            raise SystemExit("route examples changed")
        price = ROOT/"rivals/seventeenth/pricecheck/main.go"
        switches = run(price, ["go", "run", ".", "-max", "22"], stdout=subprocess.PIPE)
        if switches.stdout != price.with_name("switches.txt").read_bytes():
            raise SystemExit("different shape or repair-price switches")
        shared = ROOT/"rivals/seventeenth/sharedcheck/main.go"
        run(shared, ["go", "test", "-count=1", "."])
        witnesses = run(shared, ["go", "run", ".", "-large"], stdout=subprocess.PIPE)
        if witnesses.stdout != shared.with_name("examples.csv").read_bytes():
            raise SystemExit("shared blue counts changed")
        layer = ROOT/"rivals/seventeenth/layercheck/main.go"
        checks = run(layer, ["go", "run", "."], stdout=subprocess.PIPE)
        if checks.stdout != layer.with_name("examples.csv").read_bytes():
            raise SystemExit("layer comparisons changed")
        order = ROOT/"rivals/seventeenth/ordercheck/main.go"
        run(order, ["go", "test", "-count=1", "."])
        depth = run(order, ["go", "run", "."], stdout=subprocess.PIPE)
        if depth != order.with_name("depth.csv").read_bytes():
            raise SystemExit("changed colex interval or depth minima")
        forest = ROOT/"rivals/seventeenth/forestcheck/main.go"
        # Keep the normal test short. The records remain prefixes of the
        # same exact recurrence and legal one-swap breadth first search.
        env = ["env", "FMATRIX_FORESTS=full"] if a.full_trees else []
        run(forest, env+["go", "test", "-count=1", "."])
        high = 38 if a.full_trees else 16
        upper = 22 if a.full_trees else 13
        for filename, n, cmd in (
                ("checked.csv", high, ["-hi", str(high)]),
                ("targets.csv", upper, ["-targets", str(upper)]),
                ("exact.csv", high, ["-hi", str(high), "-table"])):
            expected = forest.with_name(filename).read_bytes().splitlines(keepends=True)
            rows = [line for line in expected[1:] if int(line.split(b",", 1)[0]) <= n]
            actual = run(forest, ["go", "run", ".", *cmd], stdout=subprocess.PIPE)
            if actual.stdout != expected[0]+b"".join(rows):
                raise SystemExit("tree profile mismatch in "+filename)
        dual = ROOT/"rivals/seventeenth/dualcheck/main.go"
        run(dual, ["go", "test", "-count=1", "."])
        rect = ROOT/"rivals/seventeenth/rectcheck/main.go"
        run(rect, ["go", "test", "-count=1", "."])
        if a.public:
            checks = run(rect, ["go", "run", ".", "-root", str(ROOT.parents[1])], stdout=subprocess.PIPE)
            if checks.stdout != rect.with_name("examples.csv").read_bytes():
                raise SystemExit("dual guard certificates changed")
        edge = ROOT/"rivals/seventeenth/edgecheck/main.go"
        states = run(edge, ["go", "run", "."], stdout=subprocess.PIPE)
        if states.stdout != edge.with_name("examples.csv").read_bytes():
            raise SystemExit("blue allocation feasibility changed")
        cycle = ROOT/"rivals/seventeenth/cycle/frontier.go"
        run(cycle, ["go", "test", "-count=1", "."])
        run(ROOT/"rivals/seventeenth/levels/levels.go", ["go", "test", "-count=1", "."])
        if a.all_rotations:
            run(cycle, [sys.executable, "-B", "check_bicycle.py", "--check"])
        high = 10 if a.all_rotations else 7
        rows = run(cycle, ["go", "run", ".", "-hi", str(high)], stdout=subprocess.PIPE, text=True)
        got = [dict(kv.split("=") for kv in line.split() if "=" in kv) for line in rows.stdout.splitlines()]
        with cycle.with_name("checked.csv").open() as f:
            expected = list(csv.DictReader(f))
        if len(expected) != 8 or got != expected[:high-2]:
            raise RuntimeError("different unicyclic frontier")
    if a.cpp or a.all_rotations or a.only_cpp:
        with TemporaryDirectory() as td:
            cpp_checks(Path(td), a.compiler, a.all_rotations)
    print("All selected checks passed.")


if __name__ == "__main__":
    main()
