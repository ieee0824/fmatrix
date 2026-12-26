# 符号係数を2行で使い、さらに隣の組と重ねる

[同じ36入力](../row-order/groups/quota/union/inputs.csv)に対して、左は28または32列から16列を選び、右は128行4列。Apple M2の1スレッド、右表の構築込み。倍率は基準時間を候補時間で割り、入力ごとに求めた値の中央値。判定は[各2回の照合](paired.csv)。保留には「差がない」と断定できない場合を含む。

[計画](../../experiments/2026-12-27-rounded.md) · [導出とサイズ](../../docs/SIGNED_SCANS.md) · [左変換](../chain-row-rounded-pack-native/paired.csv) · [変換の回収](../row-order/groups/quota/rounded/recovery.csv)

| 候補と基準 | 1回目 | 2回目 | 速い / 保留 / 遅い |
|---|---:|---:|---:|
| `rdm3` / `linear3` | 1.117 | 1.126 | 27 / 9 / 0 |
| `rdm3` / `round3` | 1.006 | 1.006 | 0 / 36 / 0 |
| `twins3` / `rdm3` | 1.123 | 1.119 | 24 / 12 / 0 |
| `twins4` / `rdm4` | 1.116 | 1.116 | 24 / 12 / 0 |
| `twins5` / `rdm5` | 1.090 | 1.089 | 24 / 9 / 3 |
| `ring3` / `twins3` | 0.997 | 0.997 | 0 / 36 / 0 |
| `ring4` / `twins4` | 0.999 | 0.999 | 0 / 36 / 0 |
| `ring5` / `twins5` | 1.000 | 0.999 | 0 / 36 / 0 |
| `ring3` / `dense` | 4.428 | 4.433 | 30 / 0 / 6 |
| `ring3` / `slimdense` | 1.759 | 1.756 | 24 / 4 / 8 |
| `ring3` / `pivot3` | 0.903 | 0.890 | 0 / 7 / 29 |

加算つきの丸めに替えても、3表で速度差を判定できた入力は0件だった。2行にまとめて係数を読むと時間を短くできた。さらに同じ2行用の係数表で読出し範囲を重ねると、3、4、5表の順に128→38、1,024→142、4,096→526 Bになった。ここでの3組とも全件保留である。

32列、98,317行の `full32` を例にすると、基準列だけを省く `pivot3` の右表は32,768 B、`ring3` は20,480 B。左はそれぞれ393,300 B、393,338 Bである。1積は順に[52.167、54.737 µs](timings.csv)、[51.117、53.733 µs](repeat/timings.csv)。右表が小さくなる利点と時間の負担を交換する結果だった。全入力を見ても `ring3` は `pivot3` への変換費の差を2回とも取り戻せる例がなかった。

`twins3` が `rdm3` より積で速い24件について、左の準備を含め候補が以後ずっと得になる最初の回数を[両測定](../row-order/groups/quota/rounded/recovery.csv)の大きい方で見ると12〜19回、中央値14.5回。`ring3` が `slimdense` より速い24件では11〜28回、中央値13回。同じ右を繰り返すことを想定していない。二つの単独測定を足す点推定である。

積は各43,200バッチ中[516](clock.csv)と[106](repeat/clock.csv)、左変換は各34,560バッチ中[204](../chain-row-rounded-pack-native/clock.csv)と[159](../chain-row-rounded-pack-native/repeat/clock.csv)に負荷等の注意印。印による除外なし。各実行ファイルの一致は [SHA-256](program.sha256) で確認する。乗算と加算の実際の重なり具合は測定対象外。

~~~sh
python3 -B tools/row_rounded_asm.py --check --clang clang
python3 -B tools/row_repeat.py --mode row-rounded --dir results/chain-row-rounded-native --check
python3 -B tools/row_repeat.py --mode row-rounded-pack --dir results/chain-row-rounded-pack-native --check
python3 -B tools/row_rounded.py --check
~~~
