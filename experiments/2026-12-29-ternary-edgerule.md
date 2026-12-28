# 行数の余りで、18行と10行を混ぜるか決める

[被覆の容量条件](../docs/TRIT_COVER.md) ・ [前の276形状の結果](../results/row-order/ternary/cover.md)

左が三値、右が全域 INT8、出力が INT32 の積。内積の長さを K、左の行数を M、右の列数を N とする。18行ずつ9要素2バイトで保存すると、残りの行だけ2ビットずつ記録し、K を128ずつ切って計算する。`cover` は同じバイト数の上限で、端数も含めて18行と10行の組で覆えるときにそうする。10行の組を増やすと、その部分に必要な内積の数が増える。したがって端数があるときにいつも `cover` へ移ることが得とは限らない。

前のデータを見た後に決めた下記の規則を、新しい入力で1回検証する。形状から準備時に一方だけ選び、`route` として独立に左を作る。分岐、記述子の確保と参照も含む。各候補の測定値から良い方を事後に採用した場合と区別する。

## 変更しない規則

M を18で割った余りを r とする。

1. r が16または17なら `cover` を使う。K が短くても18行の組を一つ追加するだけで済む。
2. K が1,024以上で、N が1または4なら r が8〜15、N が2なら r が8〜12の場合にも `cover` を使う。
3. それ以外は N が1または2なら `nine36`、N が4なら `nine18`。選んだ配置が成立しない高さでは `PackCover` 自身が従来の方式に戻る。今回選ぶ全形状で配置が成立することも検査する。

この規則は前の276形状を使った探索の結果である。前の被覆実験で使った M と K の組を除き、次の8組の先頭の行数に0〜17を加える。

|先頭の M|K|選ぶ理由|
|---:|---:|---|
|36|384|小さい行列、全ての高さを覆えるとは限らない|
|54|2,048|62行からの保証境界|
|90|896|切替値の直前|
|90|1,152|切替値の直後|
|126|8,192|行数が少なく内積が長い|
|432|2,048|中程度の行数|
|900|512|行数が多く内積が短い|
|1,440|2,048|行数が多く内積が長い|

N=1,2,4 について144形状ずつ、計432形状。乱数の種は2026122911。同じ M,K の左は N が変わっても同じ。右は4種類を切り替える。`cover` を選ぶのは順に56、41、56件。**主比較は選択した153件および全432件で、実装した `route` が従来の `nine36` または `nine18` を上回るか**。選ばない279件でも遅くなる場合がないかを調べる。加えて `cover` 自体が有利だった形状の取りこぼし、不利だった形状を選んだ回数も記録する。選択の効果は全件、切替対象、非対象に分ける。途中で閾値を動かさない。

## 比較と負荷対策

- `copycover/cover` は準備済みデータ、関数、出力を共有する同一計算。`alias/auto` は独立に同じ計画を作る対照。`route` は自身の準備と出力を使う。既定方式を変更しない。
- 左を1バイトずつ保持する INT8 とも比較する。N が1、2の場合は密、行順、各幅向けの3実装の速いもの、N が4なら密と4列向けの速いものを比較基準にする。準備費込みの推定では前者は行順の複製を免除する `free=2`、後者は `free=0` が主。準備と積は別に記録する。
- Apple M2、Go、1スレッド。[直前の手順](2026-12-29-ternary-cover.md)と同様に、計時中は手元で別の研究用ビルド、QEMU、集計を実行しない。別筐体の初代Zeroの独立した実験は継続する。積3系列×正逆8対、左変換2系列×正逆6対。全対と負荷の注意印を外した対、全系列・全時計で基準÷候補が1.05超なら勝ち、全て1/1.05未満なら負け。有効対が2未満なら不足、他は保留。局所の負荷判定も報告する。全データを保存する。時計が逆行するなど記録が壊れた場合は比を解釈する前に隔離し、系列全体を再実行する。
- 合成入力での検証である。他のCPUや別の精度での閾値、行列形状の出現頻度は推定しない。同じ入力の繰り返しを異なる形状としては数えない。

## 再現コマンド

```sh
go build -o build/tern-edge ./cmd/ternmulbench
mkdir -p build/tern-r35/edgerule build/tern-r35/edgerule4
export GOMAXPROCS=1
build/tern-edge -set edgerule -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r35/edgerule/mul1.csv
build/tern-edge -set edgerule4 -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r35/edgerule4/mul1.csv
build/tern-edge -set edgerule4 -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r35/edgerule4/mul2.csv
build/tern-edge -set edgerule -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r35/edgerule/mul2.csv
build/tern-edge -set edgerule -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r35/edgerule/mul3.csv
build/tern-edge -set edgerule4 -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r35/edgerule4/mul3.csv
build/tern-edge -set edgerule4 -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r35/edgerule4/pack1.csv
build/tern-edge -set edgerule -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r35/edgerule/pack1.csv
build/tern-edge -set edgerule -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r35/edgerule/pack2.csv
build/tern-edge -set edgerule4 -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r35/edgerule4/pack2.csv
```
