# 三値4個を符号付きのまま重ねると、いつINT8に追いつくか

[前回の実測](../results/row-order/ternary/)で右を1列に限れば4,096行で圧縮した左が右常駐INT8を上回った。509行では負けた。[まとめ役の再計算](../docs/TRIT_REVIEW_23.md)では、負荷の注意印を外すと、形状ごとに残るかどうかが変わる点を確認した。今回は同じ形状の集合での感度も記録する。確認用の `confirm` は使わない。

## 開発時に見る三つの比較

1. `duets` は内積長128、22種類の行数で1・2列。[同じ左を使える2方式](../docs/TRIT_DUO.md)のうち、`duo` は最下桁を生の積からマスクした他の桁の和で補い、`balanced` は平衡4進の符号付き整数から丸めシフトで上位部分を作る。`balanced/duo` に加え、1列は `balanced/pinned` が主な対照。2列は `balanced/dense` と `balanced/tile8` の両方で調べる。`auto/body` では左準備の検査を圧縮時の1回にまとめた効果が残るかを見る。
2. `spans` は右4列。内積長32〜2,048、元の左が最大128 MiBの75件。[区切らず累算する方式](../docs/TRIT_SPAN.md)を `span`、連続する2組のロードをまとめる方式を `pair` とする。最終結果を書き込むまで同じ和を続けて使えるので `span/auto` の差を期待する。強い対照は `tile8` と `dense`。`pair/span` は16行の倍数だけで処理が変わる。16行の倍数と残りを分けて確認する。
3. `edge3` は8,64,509行、内積長1〜127の30種。右3列のみ。[直接3列を書き込む案](../docs/TRIT_TAIL_THREE.md)の `auto` と、2ビット固定の `direct` に対し、`dense` と4列へ広げる `four` を同時に走らせる。比較用の `four` はループ中に呼出し用の転記処理も含む。左の保持量が入力の1/4になる条件は内積長が4の倍数のときである。

各組に同じ実装の別名 `alias/auto` を置く。判定幅を超える場合も除外しない。[比較する全対](../tools/tern_series.py)を計測前に固定した。

## 負荷の点検と手順

Apple M2、Go 1.27.5、GOMAXPROCS=1、OSスレッドを固定し、物理コアはOSが選ぶ。[前回](2026-12-28-ternary-lanes.md)と同じ乱数系列、右4本、前後の全成分照合、経過・スレッド・プロセスの3時計、参照計算の20%点に対する1.10倍、CPU時間の95〜105%、正逆対と5%の判定幅を用いる。積は3系列各8対。準備は `duets` と `spans` のみ2系列各6対。各系列で印除外後2対未満なら不足。判定に使うのは全系列・全時計で印除外の前後の中央値がそろう場合である。形状ごとの全対、印除外後の対に加え、印除外後に残った形状に限定して全対を使う比較を行う。初代ZeroのUSB計時は別CPUで継続し、ホストの他のビルド・計算・QEMUを重ねない。

ソース `6d54db80d5a55e41ce3b619a1049f9eb1d9ba858`、実行ファイルの SHA-256 は `a206b5dd707021712fd6836b0aecb5fb578f0d4321769031429ec2a95ef9ccda`。全209件の計時なし検査を実施済み。

```sh
go build -tags accelerate -o build/tern-rivals ./cmd/ternmulbench
mkdir -p build/tern-r23/{duets,spans,edge3}
export GOMAXPROCS=1
set -C
build/tern-rivals -set duets -phase mul -series 1 -pairs 8 -target 4ms -probe 700us > build/tern-r23/duets/mul1.csv
build/tern-rivals -set edge3 -phase mul -series 1 -pairs 8 -target 4ms -probe 700us > build/tern-r23/edge3/mul1.csv
build/tern-rivals -set spans -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r23/spans/mul1.csv
build/tern-rivals -set duets -phase mul -series 2 -pairs 8 -target 4ms -probe 700us > build/tern-r23/duets/mul2.csv
build/tern-rivals -set edge3 -phase mul -series 2 -pairs 8 -target 4ms -probe 700us > build/tern-r23/edge3/mul2.csv
build/tern-rivals -set spans -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r23/spans/mul2.csv
build/tern-rivals -set duets -phase mul -series 3 -pairs 8 -target 4ms -probe 700us > build/tern-r23/duets/mul3.csv
build/tern-rivals -set edge3 -phase mul -series 3 -pairs 8 -target 4ms -probe 700us > build/tern-r23/edge3/mul3.csv
build/tern-rivals -set spans -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r23/spans/mul3.csv
build/tern-rivals -set duets -phase pack -series 1 -pairs 6 -target 4ms -probe 700us > build/tern-r23/duets/pack1.csv
build/tern-rivals -set spans -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r23/spans/pack1.csv
build/tern-rivals -set duets -phase pack -series 2 -pairs 6 -target 4ms -probe 700us > build/tern-r23/duets/pack2.csv
build/tern-rivals -set spans -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r23/spans/pack2.csv
```
