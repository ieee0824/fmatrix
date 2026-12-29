# 右を1度読んで何行を計算するか

前回の[4〜8列の積](../results/row-order/ternary/wing.md)では、同じ1.6 bitの左から内積を6本作る場合と5本作る場合で、後者が速い例が多かった。ただし4列の五積は六積より命令が多く、左右の読取り量だけで2 bitとの勝敗を説明することもできなかった。1列や2列なら、右を持ちながらさらに多くの行の和をレジスタに残せる。ここでは右を事前に並べ替えず、1回の読取りで同時に計算する行数を変える。

## 仮説と対照

左は三値 m×K、右は全域の INT8 K×n、出力は INT32。n は1または2。下の3組は同じ組の中では左の圧縮済みバイトと出力バッファを共有し、同じ右を読む。大きい方でも端数は小さい単位で処理する。手書き部分では同時に扱う行数に加え、命令順やレジスタ配分も変わる。速度差の全てを右の再読に帰属させることはできない。

| 方式 | 小 / 大 | 240行で右を読む回数 | 左の保持量 |
|---|---|---:|---:|
| [平衡4進](../docs/TRIT_SPAN_STREAM.md) | `b16` / `b48` | 15 → 5 | 60K B |
| [三値5行から六積](../docs/TRIT_STREAM_SIX.md) | `s10` / `s30` | 24 → 8 | 48K B |
| [半和を使う五積](../docs/TRIT_STREAM_FIVE.md) | `f10` / `f40` | 24 → 6 | 48K B |

240行ならどの大きさでも端が出ない。大きい方は右の再読と命令数が減る。処理時間も減るかを符号ごとに調べる。さらに、240行2列の3方式に対し、費用を「手書き部の動的命令数＋一定単価×左右の明示ロードバイト数」と仮定する。[事前の計数](../docs/TRIT_REVIEW_26.md)では五積と2 bitの値を3対2で平均すると六積より小さい。`s30` が `b48` と `f40` の両方に同じ形状で勝てば、この単純な費用式ではその順位を説明できない。逆の結果だけで式が正しいとは言えない。1列ではこの関係を仮定しない。小さい場合の入口費用、行端が出る場合、左が大きい場合も別に観察する。

`strips` は[生成器](../cmd/ternmulbench/cases.go)で固定した100形状。240行で K は128、256、1,024刻みで1,024から24,576、32,768、65,408。最大の左は131,040×1,024。`stripedge` は38〜41、78〜81、238〜241行、K は128、1,024、12,288の72形状。`o40` と `o30` は端が8または9行なら末尾10行を重ねて処理し、他では `f40`・`s30` と同じ形式を使う。端の余りを分け、2 bitとの比較も残す。

`same48` は `b48` と出力、左、計算関数を共有。`alias/auto` は同じ自動選択を別に準備する。従来版は六積の `carry` と K=128 に限る平衡4進 `balanced`。汎用INT8の `dense` に加え2列は `tile8`、1列は K=128 の `pinned` またはそれ以外の `vec8` を残す。INT8の速い方を選ぶ対照には積だけの場合と準備費を含める場合、INT8の準備費だけを免除する場合を置く。

## 手順

Apple M2、Go 1.27.5、1スレッド。各系列で計時の前後に全件を整数参照と照合。4種類の右を順次交換し1積に換算する。積3系列各8正逆対、左の準備2系列各6正逆対。[注意印と5%の判定](2026-12-28-ternary-load.md)は前回と同じ。判定単位は形状。全件を開発用とし `confirm` は開かない。実験用のMac上の他の計算は止め、別CPU上の初代Zeroの計測とUSB制御を継続する。

ソースは `0dd5871bf3fa57d70623023f57464f71124e7438`、実行ファイルのSHA-256は `84bdc77778bd4aec76030d3d4fd3f7f4bb205195cedef9d91eb4326cb85e9a7f`。

```sh
go build -tags accelerate -o build/tern-strips ./cmd/ternmulbench
for s in strips stripedge;do GOMAXPROCS=1 build/tern-strips -set "$s" -phase verify;done
shasum -a 256 build/tern-strips
mkdir -p build/tern-r26/{strips,stripedge}
export GOMAXPROCS=1
set -C
build/tern-strips -set strips -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r26/strips/mul1.csv
build/tern-strips -set stripedge -phase mul -series 1 -pairs 8 -target 4ms -probe 700us > build/tern-r26/stripedge/mul1.csv
build/tern-strips -set stripedge -phase mul -series 2 -pairs 8 -target 4ms -probe 700us > build/tern-r26/stripedge/mul2.csv
build/tern-strips -set strips -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r26/strips/mul2.csv
build/tern-strips -set strips -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r26/strips/mul3.csv
build/tern-strips -set stripedge -phase mul -series 3 -pairs 8 -target 4ms -probe 700us > build/tern-r26/stripedge/mul3.csv
build/tern-strips -set strips -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r26/strips/pack1.csv
build/tern-strips -set stripedge -phase pack -series 1 -pairs 6 -target 4ms -probe 700us > build/tern-r26/stripedge/pack1.csv
build/tern-strips -set stripedge -phase pack -series 2 -pairs 6 -target 4ms -probe 700us > build/tern-r26/stripedge/pack2.csv
build/tern-strips -set strips -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r26/strips/pack2.csv
```
