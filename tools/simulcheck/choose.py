"""Compare a frozen, two-width estimate with the independent width sweep."""
import argparse
from pathlib import Path
from statistics import median
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs


BASE = pairs.ROOT / "results" / "simulcheck"


def calibrate():
    measurements = pairs.table(BASE / "axis" / "product_times.csv")
    values = {(r["case"], r["method"]): r for r in measurements}
    def per_element(n):
        deltas = []
        for tag in ("", "-a", "-b"):
            key = f"axis-{n}{tag}"
            row, col = values[key, "rows"], values[key, "cols"]
            pairs.require(row["k"] == col["k"] == "512", key)
            for s in ("1", "2"):
                v = float(col["wall"+s]) - float(row["wall"+s])
                deltas.append(v / (int(row["m"]) * int(row["k"])))
        return median(deltas)
    left, right = per_element(64), per_element(192)
    crossing = 64 + 128*left/(left-right)
    pairs.require(abs(crossing-77.3204)<0.0001, (left, right, crossing))
    return crossing


def predictions(threshold):
    comparisons = pairs.table(BASE / "widths" / "product_primary.csv")
    pairs.require(len(comparisons) == 21, "width roster")
    for x in comparisons:
        n = int(x["n"])
        pairs.require(x["method"] == "cols" and x["best1"] == x["best2"] == "rows", x)
        use_columns = n > threshold
        expected = "faster" if use_columns else "slower"
        decision = x["result"]
        r1, r2 = float(x["ratio1"]), float(x["ratio2"])
        # The recorded ratio is T_rows/T_cols.
        cost = max(1.0, 1/r1, 1/r2) if use_columns else max(1.0, r1, r2)
        yield dict(case=x["case"], n=n, threshold=threshold,
                   predicted="cols" if use_columns else "rows", result=decision,
                   assessment="held" if decision == "held" else
                   "hit" if decision == expected else "miss",
                   ratio1=r1, ratio2=r2, worst_relative_time=cost)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    results = list(predictions(calibrate()))
    pairs.emit(results, BASE / "choice.csv", args.check)


if __name__ == "__main__":
    main()
