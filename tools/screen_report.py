"""Summarize the cost of screening, including the first profitable reuse count."""
import argparse
from pathlib import Path

from armprobe.report import require
import contest_arm as arm
import contest_common as cm
import screen_common as sc


def render(stream, refs):
    cases = arm.read(stream, refs, "screen")
    return arm.summarize(cases, sc.TRIALS, sc.screen.NAMES)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cm.RESULTS/"chain-screen")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (args.dir/"unified.csv").open() as stream:
        files = render(stream, sc.archive())
    for name, text in files.items():
        path = args.dir/name
        if args.check:
            require(text == path.read_text(), "different screening totals "+name)
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
