# 左の行に共通する一次式を探し、選択ビットから直接掛ける

[35入力](../row-order/groups/quota/projection/inputs.csv)で、1行の16位置が選ぶ符号付き8ビット4列の和を計算する。グループ分けは積に教えない。左の行の差が張る空間の次元 q を探し、q 列の選択を保存する。消した列に対応する右の値を、残った列に加減算してから表を作る。答えは全て32ビット整数、近似なし。

[式と制約](../../docs/AFFINE_ROWS.md) · [測定計画](../../experiments/2026-12-27-projection.md) · [左の変換](../chain-row-projection-pack-native/paired.csv) · [回収する回数](../row-order/groups/quota/projection/recovery.csv) · [短時間で式を見つける続き](../../experiments/2026-12-27-verified.md)

## 3回の参照で何が変わるか

Apple M2の1スレッド。積には新しい右表を作る時間を含めた。入力ごとに基準時間を候補時間で割り、下表にその中央値と[両方の測定での比較判定](paired.csv)を記す。`degree3` は各行が必ず16列を選ぶという1式を使う。`pair3` は3群で合計 q ビット必要な部分を4 Bに置き、`fused3` は q ビットだけ詰める。ともに2行ずつ、右の表の番号を直接取り出す。

| 候補 / 基準 | 1回目 | 2回目 | 速い / 保留 / 遅い |
|---|---:|---:|---:|
| `fused3` / `dense` | 5.117 | 5.140 | 29 / 1 / 5 |
| `fused3` / `direct16` | 5.854 | 5.884 | 29 / 2 / 4 |
| `fused3` / `slimdense` | 2.222 | 2.216 | 27 / 1 / 7 |
| `fused3` / `degree3` | 1.081 | 1.080 | 22 / 8 / 5 |
| `pair3` / `degree3` | 1.065 | 1.067 | 21 / 9 / 5 |
| `fused3` / `pair3` | 1.006 | 1.009 | 2 / 33 / 0 |
| `fused3` / `tight3` | 4.249 | 4.253 | 35 / 0 / 0 |
| `pair3` / `coeff3` | 1.112 | 1.113 | 28 / 7 / 0 |
| `coeff2` / `degree3` | 0.398 | 0.398 | 5 / 0 / 30 |
| `pair4` / `degree4` | 0.981 | 0.982 | 5 / 17 / 13 |

4倍を超えたのは**同じ短い左をいったん展開する処理**との比較。元から4 Bで2行ずつ走査できる方法と比べれば、さらにビットを詰めて目立って速くなったのは2件だった。`coeff2` の表は最大1 MiBあり、参照回数を2に減らしても35件中30件で遅い。

### どんな行に使うか

| 入力 | 有効列 | q | `fused3` / `degree3` の中央値2回 | 速い / 保留 / 遅い |
|---|---:|---:|---:|---:|
| `free32` | 32 | 31 | 0.913 / 0.910 | 0 / 2 / 3 |
| `four8` | 32 | 28 | 0.970 / 1.002 | 0 / 3 / 2 |
| `eight4` | 32 | 24 | 1.081 / 1.082 | 5 / 0 / 0 |
| `mix34` | 34 | 29 | 1.045 / 1.045 | 2 / 3 / 0 |
| `grid36` | 36 | 25 | 1.181 / 1.184 | 5 / 0 / 0 |
| `six6` | 36 | 30 | 1.143 / 1.134 | 5 / 0 / 0 |
| `eight5` | 40 | 32 | 2.341 / 2.347 | 5 / 0 / 0 |

各5件。追加の規則がない `free32` では速くなったと判定できたものはない。`eight5` のように40列を32ビットに収められる場合は、右に必要な表も減る。98,321行の[1回目](timings.csv)は左491,645 B、右196,608 B、96.463 µsから左393,640 B、右40,960 B、50.333 µsになった。右を入れ替えながら同じ左を再利用すると、追加の左変換約3.44 msを回収する回数は75、[2回目](repeat/timings.csv)は76。

`degree3` より積が速い22件だけを見ても、左の変換を回収するには両測定で求めた回数の大きい方で **76〜11,173回**、中央値1,029.5回かかる。`slimdense` より速い27件は13〜7,342回、中央値94回。別々に測った変換時間と積を足す点推定である。最初に一度掛ける時間にはこの表の倍率を適用できない。

### 測定の確認

積は各35,280バッチ中[109](clock.csv)と[147](repeat/clock.csv)、左の変換は各21,840バッチ中[88](../chain-row-projection-pack-native/clock.csv)と[155](../chain-row-projection-pack-native/repeat/clock.csv)に時間・負荷の注意印。印による削除なし。同一の[実行ファイル](program.sha256)で順逆両方を測った。

~~~sh
python3 -B tools/row_repeat.py --mode row-projection --dir results/chain-row-projection-native --check
python3 -B tools/row_repeat.py --mode row-projection-pack --dir results/chain-row-projection-pack-native --check
python3 -B tools/row_projection.py --check
~~~
