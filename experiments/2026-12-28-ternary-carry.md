# 5行を1 Bにする方式は、いつ6本の積和を払えるか

[直前の記録](../results/row-order/ternary/prefix.md)では、平衡4進の4行を1 Bにしても、列数やINT8の並べ方で勝敗が変わった。今回は同じ内積位置の三値5個を[1 Bに丸める](../docs/TRIT_CARRY.md)。左の5行に対してSDOTまたはSMMLAに渡す系列は6本になる。間を埋めるために発生する復元命令も計時する。右は符号付き8ビット全域、結果は32ビット整数。内積長は K と記す。

## 事前に固定する比較

1. `carry` はK=128で 9、10、11、16、19、20、21、30、40、80、160、320、509、510、512、1020、1024、1530、1536、2040、2048、3070、3072、4090、4096 行。右1、2、4列で75件。9行は5行版を使わない端数だけの例。10行から主部が始まり、20行から2組の共有が可能になる。行数が80の倍数なら10行と16行の区切りがともにそろう。1、2列で `balanced`、4列で `span` が直前の2 bit対照。INT8は汎用の `dense` と、1列では右をレジスタに置く `pinned`、複数列では `tile8`。
2. `carrylong` は30、80、509、2,040、4,090行にK=256、384、1,024、4,096を組み合わせる。さらにK=1,024に16,380、65,530、131,070行、K=65,408に20、80行。幅3種で75件。最大Kの試験は桁のあふれを点検した条件での実用費用を見る。1列の第2のINT8対照は `vec8` とする。4列には `span` も含める。
3. いずれも `auto` と同じコードの `alias` を必ず入れる。主な指標は、積での2 bit対照および両方のINT8対照に対する比。全形状と、主部だけが動く場合の差を区別する。左を変換する時間は別に比べる。準備済みの左を使うときは積だけを使う。全て開発用で `confirm` には含めない。

有効な左のバイト数は `floor(m/10) × 2K + (m mod 10) × K/4`。1列または10行未満では作業配列0 B、主部を使う2、4列で K×列数 B。配列の記述子、元配列、出力やレジスタの量は含めない。実際に計時する全方式の一覧を[Go](../cmd/ternmulbench/main.go)と[独立の検査](../tools/tern_product.py)に、比較する組を[集計](../tools/tern_series.py)に固定した。

## 手順

Apple M2、Go 1.27.5、1スレッド。GOMAXPROCS=1でOSスレッドを固定し、物理コアはOSが選ぶ。[直前の試験](2026-12-28-ternary-prefix.md)と同様に、毎回異なる4個の右を使い平均1積へ換算。正逆順の対、呼出し前後の負荷検査、3時計、5%判定、同じ形状集合での注意印の影響を用いる。積3系列各8対、準備2系列各6対。二つの集合を交互に計り、偶数系列では順も入れ替える。別CPUの初代ZeroのUSB計時を継続し、ホストのビルド・他実験・QEMUは重ねない。

計時対象のソース `b874cc385a7cebd086b300fa0f0d9e215cd63823`、SHA-256 `539978c265cf033d69c7dbb8a2a8c9a13592118d5b89bb120abec41bc68dddb2`。ビルド時に独立検算とARMv6用の未追跡ファイルがあり、GoのVCS記録は変更あり。計時前にも同じ実行ファイルで両集合の全出力を確認する。

```sh
go build -tags accelerate -o build/tern-carry ./cmd/ternmulbench
mkdir -p build/tern-r24/{carry,carrylong}
export GOMAXPROCS=1
build/tern-carry -set carry -phase verify
build/tern-carry -set carrylong -phase verify
set -C
build/tern-carry -set carry -phase mul -series 1 -pairs 8 -target 4ms -probe 700us > build/tern-r24/carry/mul1.csv
build/tern-carry -set carrylong -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r24/carrylong/mul1.csv
build/tern-carry -set carrylong -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r24/carrylong/mul2.csv
build/tern-carry -set carry -phase mul -series 2 -pairs 8 -target 4ms -probe 700us > build/tern-r24/carry/mul2.csv
build/tern-carry -set carry -phase mul -series 3 -pairs 8 -target 4ms -probe 700us > build/tern-r24/carry/mul3.csv
build/tern-carry -set carrylong -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r24/carrylong/mul3.csv
build/tern-carry -set carry -phase pack -series 1 -pairs 6 -target 4ms -probe 700us > build/tern-r24/carry/pack1.csv
build/tern-carry -set carrylong -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r24/carrylong/pack1.csv
build/tern-carry -set carrylong -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r24/carrylong/pack2.csv
build/tern-carry -set carry -phase pack -series 2 -pairs 6 -target 4ms -probe 700us > build/tern-r24/carry/pack2.csv
```
