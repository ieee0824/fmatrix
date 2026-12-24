# 出力を元の大きさに戻す費用

`f2f4484` の同一 ARMv6 ゲストで112入力、850通り、各起動99,126,646要素。答え、方式、計数は順逆で一致した。実行条件は [armprobe](../../tools/armprobe/README.md)、符号化の属性は [半語の比較](../scaled/README.md) と共通。範囲外ではGoによる一般の復元を残している。

```
python3 -B tools/armprobe/run.py --timeout 5400 --methods word-run,word-lift,scaled,scaled-runs,unpacked,position,overlap,point,unit,gap-rows,dense lift-edges scale-edges grid pilot controls limits structure islands points more-points gaps big-tree big-waves big-islands >build/lifts-unified.csv
cmp build/lifts-unified.csv results/lifts/unified.csv
python3 -B tools/armprobe/report.py --dir results/lifts --check
```

| 比較 | 固定した部分 | 変えた部分 |
|---|---|---|
| `word-run` → `word-lift` | 32ビットの積の差、訪問するリスト | 剰余を戻して累積するループ |
| `scaled-runs` → `scaled` | 共通の尺度と補正、状態の格納幅、交代 | 倍率を掛けて累積するループ |
| `unpacked` → `scaled` | 同じ補正とリスト、復元 | 活動中の状態を2語から可能なら1語にし、ARMで積差を取る |

`lift-edges` で1列、奇数列、32ビットの桁上がり、値の片側だけが大きい場合、倍率が $2^{30}$ と $2^{31}$ の場合を含めた。`first_insns` には必要な入力と準備の命令も含める。
