"""Check line assignments and replay all 28 panels at the original heights."""
from argparse import ArgumentParser

from armprobe.report import require
import row_shade_cache as check
import row_shade_sets as lines
import row_varied_arm as varied

METHODS = ("profit", "rank", "top2", "raw2", "cycle", "wide")
PAIRS = ("top2/rank top2/profit rank/profit raw2/profit cycle/profit top2/raw2 top2/cycle"
         " top2/wide profit/wide rank/wide").split()


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--plan", action="store_true")
    args = ap.parse_args()
    require(not args.offline or args.check, "offline needs check")
    lines.verify(varied.ROOT, ["profit", *lines.ORDERS[1:]], args.check, args.offline, two_bases=False)
    if not args.plan:
        check.run(args, suite=varied, experiment="varied", methods=METHODS, pairs=PAIRS, reference="wide")


if __name__ == "__main__":
    main()
