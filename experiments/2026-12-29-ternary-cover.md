# 18行と10行で末尾まで埋めた積を、全ての余りで比べる

[被覆の式と保存量](../docs/TRIT_COVER.md)から、62行以上では従来の `nine` を超えない左のバイト数で、端数の内積を128個ずつに分けずに済む。1、2、4列を同じ左で扱える。式から時間の節約までは言えない。端数の処理と引き換えに、計算を始める回数が増え、最大8個の10行組は10行に対し12本の内積が必要になる。

## 先に定める問い

- 主比較は `cover/nine36`（右が1、2列）と `cover/nine18`（4列）。`cover` は可能なら完全な18行の組を最大にし、残りを10行ずつ覆い、最大2行を二度書く。4列の右の変換は一度だけ。従来は残りを2ビットで保存し、内積方向を128ずつに分けて端数の行を処理する。
- 72〜89行で K=128 と1,024、720〜737行で K=128 と4,096。K は内積長。各帯で余り0を対照に、1〜7、8〜15、16〜17の3区分と各余りの値を残す。16〜17では18行方式のまま重複分で覆える。1〜7では最大4組を外し、代わりに10行の組を入れる。**短い左で K が長い場合に16〜17の短縮が特に大きく、1〜7では逆に遅くなる場合がある**という見通し。余り0では同じ計算に入る。
- 追加で 18、19、21、25、35、36、37、51、53、61、62、63、64、65、67 行の K=1,024、35、37、79、239、721 行の K=65,408。21、25、51、61行は既存版に戻る対照、35行は[前の測定](../results/row-order/ternary/nine.md)で5個1 Bに負けた例、79行は10行の組だけで覆う例。上の余り別とは区別する。列ごとに92形状、合計276形状。種を2026122909に変更し、同一形状を測り直す場合も別の入力を用いる。
- 同じデータと関数と出力先を使う `copycover/cover`、独立に左を作る `alias/auto` を負の対照にする。1・2列は `s30`、`o30`、`b48`、4列は `pair`、`base4`、`six`、`over6` も比較。INT8 の最速は1・2列なら `all8`、4列は `best8`。1列 K=128では `balanced` を追加。既定の実装は変更しない。
- 左準備と積の加算モデルでは従来の9個版を含む各対照との有利な回数の区間を求める。1・2列の INT8 比は `free=2`、4列は `free=0` を主とする。[以前の確認](../results/row-order/ternary/burst.md)のように、区間の端が実測とずれることを考慮する。

## 手順

Apple M2、Go 1.27.5、1スレッド。[前回の条件](2026-12-29-ternary-nine.md)を維持する。三値の左と全域の INT8 の右4種の積、全ての元の行順の INT32 出力を計時前後に照合。積は3系列×8正逆対、準備は2系列×6正逆対。全対と負荷注意印を外した対、全系列・全時計で基準÷候補が1.05を超えた場合だけ勝ち、全て1/1.05未満で負け。必要な正逆対が2対未満なら不足、他は保留。別の局所判定も残す。USBで制御中の別筐体の初代Zeroを除き、計時と調査用の計算、ビルド、集計を重ねない。

ソース `88b7b460e52ac925235bb333c100a4d080f3db8c`。SHA-256 `bfb3b7f146c9254e4d9d34520367a7e7d65867fd77dd201e8b0bdf59f91bcd63`。

```sh
go build -p 1 -tags accelerate -o build/tern-cover ./cmd/ternmulbench
shasum -a 256 build/tern-cover
mkdir -p build/tern-r32/{cover,cover4}
export GOMAXPROCS=1
build/tern-cover -set cover -phase verify
build/tern-cover -set cover4 -phase verify
set -C
build/tern-cover -set cover -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r32/cover/mul1.csv
build/tern-cover -set cover4 -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r32/cover4/mul1.csv
build/tern-cover -set cover4 -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r32/cover4/mul2.csv
build/tern-cover -set cover -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r32/cover/mul2.csv
build/tern-cover -set cover -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r32/cover/mul3.csv
build/tern-cover -set cover4 -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r32/cover4/mul3.csv
build/tern-cover -set cover -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r32/cover/pack1.csv
build/tern-cover -set cover4 -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r32/cover4/pack1.csv
build/tern-cover -set cover4 -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r32/cover4/pack2.csv
build/tern-cover -set cover -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r32/cover/pack2.csv
python3 -B - <<'PY'
from pathlib import Path as P
import gzip
for suite in ["cover","cover4"]:
 out=P('results/row-order/ternary')/suite
 out.mkdir(exist_ok=True)
 for src in sorted((P('build/tern-r32')/suite).glob('*.csv')):
  with (out/(src.name+'.gz')).open('xb') as w: w.write(gzip.compress(src.read_bytes(),mtime=0))
PY
for s in cover cover4;do python3 -B tools/tern_series.py $s;python3 -B tools/tern_series.py $s --check; done
python3 -B tools/tern_load.py cover cover4
python3 -B tools/tern_load.py cover cover4 --check
python3 -B tools/tern_payback.py cover cover4
python3 -B tools/tern_payback.py cover cover4 --check
python3 -B tools/tern_window.py cover cover4
python3 -B tools/tern_window.py cover cover4 --check
```
