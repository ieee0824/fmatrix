# 使う列だけを数えたとき、1行3回の参照が得になる範囲

[測定計画](../../experiments/2026-12-26-active-columns.md) · [入力18対](../row-order/groups/quota/union/inputs.csv) · [全比較](paired.csv) · [変換の回収](../row-order/groups/quota/union/recovery.csv) · [ARMv6](../row-order/groups/quota/union/armv6.csv)

128列中16点が1の左行列と、符号付き8ビット4列の右行列を掛ける。出力は符号付き32ビット4列で、入力の行順を保つ。行列全体の有効列は28列か32列。各行の16点を近くに寄せた `local28` と、16点を一様に取った `full28`、`full32` の3系列に行数を6種類用意した。列を離しても積が変わらないように両行列を並べ替え、各入力に `gap` 版を加えた。同じ積を持つ2件を独立な標本とは考えない。

## 各行を32ビットで持つ

[有効列の集合](../../internal/indexpanel/union.go)を元の番号順に3〜5群に分ける。各群で選択できる点の組ごとに右の和を表にする。行は全列のうちどれを選んだかを1ビットずつ並べたものであり、その一部分を切り出せば群の表の番号になる。群内で全て0のときも表を引く。n列、m行なら左は列番号込みで4m+n B。右は有効列を集める4n Bと、幅 w の群ごとに 8×2^w B。群を増やすと表は小さくなるが、行ごとに読む数は増える。

Apple M2 の1スレッドで、左の変換後、右の準備から出力までを測った。基準の `dense` は128列、`slimdense` は有効列を抽出した密な整数積で、行の長さは16の倍数に切り上げる。`direct16` は各行の16点を順番に足す。[順序と判定](../chain-row-rivals-native/README.md)は以前と同じで、入力ごとに比較対象の時間を候補の時間で割った対の中央値を取り、さらに36入力の中央値を取った。

| 候補 | 比較対象 | 1回目 | 2回目 | 速い | 遅い | 保留 |
|---|---|---:|---:|---:|---:|---:|
| slimdense | dense | 2.523 | 2.524 | 36 | 0 | 0 |
| union3 | dense | 4.831 | 4.773 | 30 | 6 | 0 |
| union3 | direct16 | 5.492 | 5.419 | 30 | 2 | 4 |
| union3 | shape4 | 1.903 | 1.904 | 28 | 8 | 0 |
| union3 | slimdense | 1.912 | 1.888 | 28 | 8 | 0 |
| union4 | slimdense | 1.714 | 1.712 | 30 | 6 | 0 |
| union5 | slimdense | 1.478 | 1.481 | 30 | 6 | 0 |

### 小さい行列に対する反例

[初回](timings.csv)の `full28-113` は `union3` が0.392 µs、`slimdense` が0.173 µs。32列の `full32-113` では0.938 µsと0.176 µsだった。2回とも7方式の表示時間の最短は `slimdense` が6件、`union5` が2件、`union4` が6件、`union3` が22件。行数だけで最適な群数が決まるわけではない。

[初回](timings.csv)の `full28-98317` と[再測定](repeat/timings.csv)では、`union3` が52.66、52.70 µs、`slimdense` が116.70、116.70 µs。左と右作業領域の合計は409,792 Bと3,146,412 B。ここでは左の変換も `union3` の方が約313、298 µs短かった。元の密と直接は入力そのものを測るため、この変換時間比較に含めていない。

QEMUのARM1176向け計数では24件中、積の命令数の最少は `union3` が10件、`union4` が8件、`shape4` が6件。`full28-8203` で `union3` は216,849命令、`slimdense` は985,672命令。実機での速度比はここから推定できない。

積の各12,096バッチ中[252件](clock.csv)と[295件](repeat/clock.csv)、左の変換の各8,640バッチ中[50件](../chain-row-union-pack-native/clock.csv)と[96件](../chain-row-union-pack-native/repeat/clock.csv)に印があり、全件を残した。積は追加の測定条件15%に達しなかった。

~~~sh
python3 -B tools/row_union.py --check
python3 -B tools/row_cache_policy.py --union --offline --check
python3 -B tools/row_divergent_audit.py --check
~~~
