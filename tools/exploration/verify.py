"""Run independent numerical and combinatorial checks outside timing sessions."""
import argparse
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


def python_checks():
    # Each check lives with its own local helper modules. A fresh interpreter
    # avoids sharing module state (especially between check.py and equal.py).
    for group in ("bits", "columns", "streams", "triples", "windows", "rivals"):
        for path in sorted((ROOT/group).rglob("*.py")):
            run(path, [sys.executable, "-B", path.name])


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
        elif source.name == "minplanes.cpp":
            result = run(source, [program], stdout=subprocess.PIPE, text=True)
            for target in ("n=14 normalized=2496144 sum=36 peak=3 ",
                           "n=16 normalized=1307504 sum=46 peak=3 "):
                if not any(line.startswith(target) for line in result.stdout.splitlines()):
                    raise RuntimeError("different projection minimum for "+target)
        elif source.parent.name == "codec":
            run(source, [program]+(["all"] if all_rotations else []))
        else:
            raise RuntimeError("unregistered C++ check "+str(source))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--cpp", action="store_true", help="include C++17 codes and cycle search")
    p.add_argument("--all-rotations", action="store_true", help="include C++17 and test all 128 rotations")
    p.add_argument("--only-cpp", action="store_true", help="skip Python checks, run C++17")
    p.add_argument("--go", action="store_true", help="also run the stand-alone block decoder checks")
    p.add_argument("--compiler", default=os.environ.get("CXX", "c++"))
    a = p.parse_args()
    if not a.only_cpp:
        python_checks()
    if a.go:
        run(ROOT/"rivals/third/codec/check.go", ["go", "run", "."])
    if a.cpp or a.all_rotations or a.only_cpp:
        with TemporaryDirectory() as td:
            cpp_checks(Path(td), a.compiler, a.all_rotations)
    print("All selected checks passed.")


if __name__ == "__main__":
    main()
