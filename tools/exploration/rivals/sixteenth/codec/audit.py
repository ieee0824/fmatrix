"""2本のCSVから行順不変性、独立幅、バイト数の式と報告値を再検査する。"""
import csv
from pathlib import Path
from statistics import median

base = Path(__file__).parent
for file in ("public.csv", "permuted.csv"):
    with (base/file).open() as f:
        rows = list(csv.DictReader(f))
    table = {(v["case"], v["mode"]): v for v in rows}
    assert len(table) == len(rows) == 120
    for v in rows:
        counts = list(map(int, v["entries"].split("/")))
        width = sum((c-1).bit_length() for c in counts)
        m = int(v["m"])
        assert width == int(v["bits"])
        assert int(v["row_B"]) == (width*m+7)//8
        assert int(v["row_B"]) + int(v["header_B"]) == int(v["bytes"])
        assert int(v["work_B"]) == 8*sum(counts)
        assert int(v["total_B"]) == int(v["bytes"]) + int(v["work_B"])
        assert int(v["reads"]) == m*len(counts) and int(v["peak"]) == max(counts)
        assert int(v["build_adds"]) >= sum(counts)-len(counts)
        assert int(v["build_writes"]) - int(v["build_states"]) == sum(counts)-len(counts)
        d = (int(v["direct8"])+m-1)//m
        if file == "public.csv" and v["mode"] == "few":
            # plans.csv の mushroom 128 だけは 93 個の二値対クラスを使って下限を強化。
            live_lower = max(d, 62 if v["case"].startswith("mushroom-128-") else 0)
            assert int(v["total_B"]) < 66*((live_lower+15)//16) + 16*((m+31)//32)*d
        alt = table[v["case"].replace("-sorted", "-shuffle"), v["mode"]]
        for k in ("order", "entries", "bits", "total_B", "build_adds"):
            assert alt[k] == v[k]
        if v["mode"] in ("few", "three"):
            match = table[v["case"], "short" if v["mode"] == "few" else "short3"]
            assert v["total_B"] == match["total_B"]
    for mode in ("natural3", "three", "few"):
        selected = [v for v in rows if v["mode"] == mode]
        assert len(selected) == 24
        count = 0
        for v in selected:
            m = int(v["m"])
            d = (int(v["direct8"])+m-1)//m
            count += int(v["total_B"]) < 66*((int(v["k"])+15)//16) + 16*((m+31)//32)*d
        print(file, mode, "below any order panel-four bound", count)
        metrics = ["direct8"] + (["panel4", "selected"] if file == "public.csv" else [])
        for key in metrics:
            ratios = [int(v["total_B"])/int(v[key]) for v in selected]
            print(file, mode, key, sum(x < 1 for x in ratios), f"{median(ratios):.6f}")
