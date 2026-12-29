# 三値5行の積を表引き1回で短くする場合とシフトだけで作る場合

[五つの投影の恒等式と変換回数の下限](../docs/TRIT_REVIEW_28.md)に対する実時間の比較。左 m×K の各値は −1、0、1。右 K×n は全域の INT8、出力は行優先の INT32。左だけは事前に圧縮し、K は128の正の倍数、最大65,408とする。ここでの5行は圧縮の単位で、行列の行数の制限ではない。

## 同じバイト列で変換を替える

左の同じ位置の三値5個を `P = a−3b+9c+28d+84e` とする。`P` を含むバイト5本と右の内積を取る。一部の信号 `T = 16(d+3e)` を作る方法が2通りある。`look` は丸め付き符号なし右シフトと64バイトのレジスタ表1回。`sh` は丸め付き符号あり右シフト、算術右シフト加算、丸め付き算術右シフト、左シフトの4命令。投影全体では変換命令が5個と7個になる。

[同じ圧縮済みの左と出力、広幅では同じ作業領域](../cmd/ternmulbench/radix.go)を使って切り替える。右1列・2列では[10行と30行](../docs/TRIT_RADIX28S.md)、[40行](../docs/TRIT_RADIX28H.md)で右の読取りを共有する。右4・6・8列は[10行版](../docs/TRIT_RADIX28W.md)で、右の並べ替えは積のたびに含める。いずれも端の行を重複させず別処理する。左の準備では両方の読み方を使えるようにする同一のコードを計る。入力が同じなら、見かけの準備費の差には計時の変動しか期待しない。

## 主な問い

1. 同じ内側の深さと同じロード幅で、変換を2命令減らすと速くなるか。1・2列の `look30/sh30`、4・6列の `look/shift` を主比較とする。負の対照は全バッファと計算を共有する `same30/look30` と `samelook/look`、同じ方式を別々に準備する `alias/auto`。1・2列の10行と40行、8列の結果は別に出す。40行と8列では表の4レジスタ分のため、ループの深さか左の読取りも異なる。
2. 既存の三値整数の積と比べる。[前の1・2列](../results/row-order/ternary/strips.md)から1列の基準は六積30行の `s30`、2列は2 bit 48行の `b48`。両方の新方式の30行版をそれぞれに比較し、半和の五積 `f40`、従来の六積 `carry`、K=128では `balanced` も残す。[4・6・8列](../results/row-order/ternary/wing.md)は `halves`、`short`、`six`、`base4` と比較する。同時に扱う行数や方式の事後選択で速いものだけを集計しない。
3. INT8 では詰め替えた `dense` と専用版の短い方を `best8` とする。1列は K=128 なら `pinned`、ほかは `vec8`。2・4・6・8列は `tile8`。1・2列ではさらに元の行優先 INT8 を直接読む `row8` を含む3方式の最小 `all8` を比べる。`row8` の準備では左を1回コピーし、既に手元にある場合は免除する試算も出す。積は正逆各方向・各時計で、準備を含めた総時間は方式ごとに合計した後で、対照の最小を取る。

## 形状と計時

[形状の生成](../cmd/ternmulbench/cases.go)は `radix` が160件、`radwide` が135件。前者は `strips` の100件全て、238・239・241行で K=128、1,024、12,288、70行でこれらの K と65,408、240行で384を追加。さらに509・2,040・4,096行で K=128、384、1,024、4,096 と、同じ K で1件ずつ3,840行（K=128）または4,800行（ほか）を追加した。K=128 の従来対照の上限4,096行を超えた入力を計時前の検証で見つけ、その入力を3,840行に変更した。後者は `wing` の87件全て、19・39・78・509行で K=128、1,024 と、240行で K=128、256、384、1,024、4,096、12,288、24,576、65,408 の各3幅。両方で240行・K=128、1,024、12,288、65,408 を比較例とする。全て開発用で、`confirm` は使わない。

Apple M2、Go 1.27.5、1スレッド。積は各8正逆対の3系列、準備は各6対の2系列。[計時と注意印の条件](2026-12-28-ternary-load.md)に従い、全対と注意印除外後、3時計の各系列で同じ方向に5%を超えた場合を勝敗とする。4種類の右を交換して1積に換算し、整数参照で計時の前後に全出力を確認する。Mac上の別の研究用計算は同時に実行しない。独立した初代Zeroの計測とUSB制御は続ける。ソース `603f642a213bedbba6bbcc8a5950bc3e3af060ab`、実行ファイルの SHA-256 は `a2f4c3f83c4c3324c411ea2c8677e0ce915c657ff1a31085595da2a327733f9c`。

```sh
go build -tags accelerate -o build/tern-radix ./cmd/ternmulbench
for s in radix radwide; do
    GOMAXPROCS=1 build/tern-radix -set "$s" -phase verify
done
shasum -a 256 build/tern-radix
mkdir -p build/tern-r28/{radix,radwide}
export GOMAXPROCS=1
set -C
build/tern-radix -set radix -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r28/radix/mul1.csv
build/tern-radix -set radwide -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r28/radwide/mul1.csv
build/tern-radix -set radwide -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r28/radwide/mul2.csv
build/tern-radix -set radix -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r28/radix/mul2.csv
build/tern-radix -set radix -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r28/radix/mul3.csv
build/tern-radix -set radwide -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r28/radwide/mul3.csv
build/tern-radix -set radix -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r28/radix/pack1.csv
build/tern-radix -set radwide -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r28/radwide/pack1.csv
build/tern-radix -set radwide -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r28/radwide/pack2.csv
build/tern-radix -set radix -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r28/radix/pack2.csv
python3 -B - <<'PY'
from pathlib import Path as P
import gzip
for suite in ["radix","radwide"]:
 out=P('results/row-order/ternary')/suite
 out.mkdir(exist_ok=True)
 for src in sorted((P('build/tern-r28')/suite).glob('*.csv')):
  with (out/(src.name+'.gz')).open('xb') as w: w.write(gzip.compress(src.read_bytes(),mtime=0))
PY
for s in radix radwide;do python3 -B tools/tern_series.py $s;python3 -B tools/tern_series.py $s --check; done
python3 -B tools/tern_load.py radix radwide
python3 -B tools/tern_load.py radix radwide --check
python3 -B tools/tern_payback.py radix radwide
python3 -B tools/tern_payback.py radix radwide --check
```
