"""列置換後の panel-four を同じ列順で再評価する。実データと比較CSVを変更しない。"""
import csv
from pathlib import Path
from random import Random
from statistics import median
import struct
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(Path.cwd()/"tools"))
from row_categories import DATA, matrices
from row_public import panels
from armprobe.product_cases import Problem, frame


def read(name):
    with (HERE / name).open() as f:
        return {(r["case"], r["mode"]): r for r in csv.DictReader(f)}


def table_bytes(p):
    g, s = panels(p)
    return 66*g + 16*((p.m+31)//32)*s


def fixtures(original):
    """row_public.archive が生成済みなら、検証用の小さなPMM1だけを読む。"""
    for (name, mode), ref in original.items():
        if mode != "three":
            continue
        path = Path.cwd()/"build"/"row-public-inputs"/(name+".pmm1")
        raw = path.read_bytes()
        assert struct.unpack_from("<3I", raw) == (0x314d4d50, len(raw), 1)
        n, m, k, lanes = struct.unpack_from("<4I", raw, 32)
        assert 32+n == len(raw) and lanes == 4
        av = raw[64:64+m*k]
        start = 64 + ((m*k+31)//32)*32
        bv = struct.unpack_from(f"<{4*k}b", raw, start)
        p = Problem(name, m, k, 4, av, bv)
        buf, ih, ah = frame(p)
        assert ih == ref["inputs"] and ah == ref["answer"] and buf == raw[32:]
        yield ref, p, buf


def main():
    original = read("public.csv")
    swapped = read("permuted.csv")
    assert len(original) == len(swapped) == 120
    rows = []
    items = (fixtures(original) if "--fixtures" in sys.argv
             else (record for ds in DATA for record in matrices(ds)))
    for meta, p, buf in items:
        m, k = p.m, p.k
        order = list(range(k))
        Random(71267 + k).shuffle(order)
        a = [p.a[i*k+j] for i in range(m) for j in order]
        b = [p.b[4*j+t] for j in order for t in range(4)]
        q = Problem(p.case, m, k, 4, a, b)
        bbuf, h, answer = frame(q)
        assert answer == meta["answer"] and bbuf[-16*m:] == buf[-16*m:]
        x, y = table_bytes(p), table_bytes(q)
        out = dict(case=p.case, source_inputs=meta["inputs"], permuted_inputs=h, answer=answer,
                   panel_original=x, panel_permuted=y)
        for label, data in (("original", original), ("permuted", swapped)):
            for mode in ("natural3", "three", "few", "short3", "short"):
                r = data[p.case, mode]
                assert meta["inputs"] == r["inputs"] and answer == r["answer"]
                assert int(r["panel4"]) == x and int(r["direct8"]) == sum(a)
                out[label+"_"+mode] = int(r["total_B"])
            assert out[label+"_three"] == out[label+"_short3"]
            assert out[label+"_few"] == out[label+"_short"]
        rows.append(out)
    assert len(rows) == 24
    w = csv.DictWriter(sys.stdout, list(rows[0]), lineterminator="\n")
    w.writeheader()
    w.writerows(rows)
    for label in ("original", "permuted"):
        for mode in ("natural3", "three", "few"):
            ratios = [r[label+"_"+mode]/r["panel_"+label] for r in rows]
            print(label, mode, "smaller than own panel", sum(t < 1 for t in ratios),
                  "tied", ratios.count(1), "median", round(median(ratios), 6), file=sys.stderr)


if __name__ == "__main__":
    main()
