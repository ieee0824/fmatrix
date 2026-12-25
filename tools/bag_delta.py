"""Check all 130 products and the exact difference for ten tail counts."""
import argparse
import csv
import struct

from armprobe import bagdelta as bd
from armprobe.report import require
import bag_common as bg
from chain_native import csv_text
import contest_arm as arm


FOLDER = bg.PATH.parent


def controls():
    data, meta = bd.series("bagdelta")
    refs, pos = {}, 32
    for r in meta:
        n, = struct.unpack_from("<I", data, pos)
        a = bytes(data[pos+32:pos+32+r["m"]*r["k"]])
        size = bg.predict(a, r["m"], r["k"])
        refs[r["case"]] = r | size | bg.rc.predict(a, r["m"], r["k"])
        refs[r["case"]]["pos_B"] = refs[r["case"]]["csr_B"]
        pos += n
    require(pos == len(data), "unexpected trailing PMM1 data")
    return refs


def render(stream):
    rows = arm.read(stream, controls(), "bag")
    result = []
    for t in range(10):
        name = "bag-tails-"+str(t)
        a = rows[name]["bag-sorted"]["fresh"]
        b = rows[name]["bag-runs"]["fresh"]
        expected = 1 + 128*(-52+6*t)
        observed = b["insns"]-a["insns"]
        require(b["retained_B"] == 2*128*49+4+24 == a["retained_B"]-24 and expected == observed,
                "different savings")
        result.append(dict(case=name, t=t, literal_B=a["retained_B"], run_B=b["retained_B"],
                           literal_insns=a["insns"], run_insns=b["insns"],
                           expected=expected, observed=observed))
    require(len({r["literal_insns"] for r in result}) == 1, "literal count changed")
    return csv_text(result)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    with (FOLDER/"delta.csv").open() as f:
        text = render(f)
    path = FOLDER/"tails.csv"
    if args.check:
        require(text == path.read_text(), "tail predictions changed")
    else:
        path.write_text(text)
    print("10 tail counts, 130 products, 66560 signed outputs, exact differences")


if __name__ == "__main__":
    main()
