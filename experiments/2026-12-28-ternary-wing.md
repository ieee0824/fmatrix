# 三値5個を1 Bにして、右4・6・8列を同じ配置で比べる

[先の追試](2026-12-28-ternary-load.md)は右1・2・4列で6本の内積から5行を取り出す方式だった。5行に同じ右の値が掛かることを使って、バイトのまま計算できる式を二つ追加した。左は三値、右は符号付き8ビットの全域、結果は符号付き32ビットの整数である。4、6、8列で、左を読み直さずどこまで使い回せるかを比べる。

## 何を同じにして何を変えるか

| 名前 | 左を作る方式 | 5行当たりの積の本数 |
|---|---|---:|
| `six` | [丸めた3進の整数](../docs/TRIT_CARRY.md)を使う | 6 |
| `halves` | [1, 3, 9, 27, 87](../docs/TRIT_CARRY_FIVE.md)を重みに使う | 5 |
| `short` | [1, 3, 9, 27, 84](../docs/TRIT_FIVE_DEPTH.md)へ変更する | 5 |

各方式は10行ごとに5行組を二つ並べる。右を深さ8ごとに[共通の配置](../docs/TRIT_WIDE_PACK.md)に入れ替え、同じ回数読み出す。左の容量も主部はすべて1.6 bit/係数。準備費は計算に先立って左を調べて詰める時間。積の時間は毎回新しい右を受け取ってから全出力を書き終えるまで。記述子とスタックの容量はデータ領域の集計には含めない。

- [`halves`](../docs/TRIT_WIDE_FIVE.md) と [`six`](../docs/TRIT_WIDE_SIX.md) の比較で積和の本数を減らす効果を見る。10行、内積長128なら4列で前者が6命令増、6列で6命令減、8列で27命令減。8列の差のうち12命令は同じ量をどの粒度で読むかの差である。
- [`short`](../docs/TRIT_WIDE_SHORT.md) は `halves` の7命令のうち直列の計算を6段から5段にした。加算や積和の実行時間がすべて同じとは仮定しない。8列では定数の分だけ左を細かく読む。
- `base4` は[平衡4進の2 bit版](../docs/TRIT_SPAN_WIDE.md)で、6・8列は共通の右を用いる。80行での右の読取りは4、6列で5回、8列で10回。10行組の3方式はいずれも8回。`dense` は汎用INT8、`tile8` は別配置のINT8。`auto` は公開APIの自動選択。4列では以前の `carry` も比較する。`carry` は20行をまとめる場合があるので `six` とは別の対照である。

## 形状と端数

`wing` は左の行数が10で割り切れる29個の形状と上記の幅3種、計87件。内積長128、384、1,024、4,096、65,408の組合せを[生成器](../cmd/ternmulbench/cases.go)で固定した。80で割り切れる行数は2 bitの16行区間も埋まる。最小は10行×128、容量の最大は131,040行×1,024。各列数で `halves/six`、`short/halves`、`short/base4` と両方のINT8対照を調べる。

`wingtail` は18、19、78、79、80、81、508、509行。内積長128と1,024、3種類の列数、計48件。`over5`、`over84`、`over6` は順に `halves`、`short`、`six` と同じ符号を使用する。残りが8・9行で10行以上ある場合に最後の10行を重ね、既に計算した1・2行を同じ値で上書きする。ほかは同じ処理を通る。比較の中心は同じ符号のまま重ねる有無の差である。

行数を `10q+r`、内積長を K とする。端数を個別に持つ左は `2qK+rK/4` B。末尾10行を重ねると `2(q+1)K` B。従って r=8 は同じ、r=9 は K/4 B減る。重複幅は2または1なので、正しい最後の10行を保存すれば、先に出した値は同じ入力行・同じ右による同じ値で上書きされる。元の行列の未検査箇所は生じない。左は1回あたり追加で10行ぶんを詰める。右は再転置せず共用する。10行ぶんの積と書込みを、2 bitの余りを読む費用と比較する。

## 判定手順

同じ関数を別々に準備する `alias/auto` を両組に含める。`wing` はさらに `twin/short` で左・出力先・作業領域・計算のクロージャまで共有する。計時区間の繰り返し回数は独立に決まる。全件を開発用に使い `confirm` を開かない。

Apple M2の1スレッド。積3系列各8対、左の準備2系列各6対。各方法が順番に4個の異なる右を読み、1積に換算。各系列で処理の前後に全件を整数の参照結果と照合する。[前回の注意印と5%判定](2026-12-28-ternary-load.md)を使い、`series` を主判定、`local` と `common` を感度確認に使う。比較する全対は[集計コード](../tools/tern_series.py)に記載した。CPU上の他の計算は止め、別CPUの初代ZeroとのUSB制御は継続する。

実行時のソースは `c379e54639a5faae840c4e97744b8f02ab1885dc`、実行ファイルのSHA-256は `ddedbf463d389ef13d4550afc6bb3caeeb71072f3430679427d25ff461eaaa04`。

```sh
go build -tags accelerate -o build/tern-wing ./cmd/ternmulbench
mkdir -p build/tern-r25/{wing,wingtail}
export GOMAXPROCS=1
build/tern-wing -set wing -phase verify
build/tern-wing -set wingtail -phase verify
set -C
build/tern-wing -set wing -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r25/wing/mul1.csv
build/tern-wing -set wingtail -phase mul -series 1 -pairs 8 -target 4ms -probe 700us > build/tern-r25/wingtail/mul1.csv
build/tern-wing -set wingtail -phase mul -series 2 -pairs 8 -target 4ms -probe 700us > build/tern-r25/wingtail/mul2.csv
build/tern-wing -set wing -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r25/wing/mul2.csv
build/tern-wing -set wing -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r25/wing/mul3.csv
build/tern-wing -set wingtail -phase mul -series 3 -pairs 8 -target 4ms -probe 700us > build/tern-r25/wingtail/mul3.csv
build/tern-wing -set wing -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r25/wing/pack1.csv
build/tern-wing -set wingtail -phase pack -series 1 -pairs 6 -target 4ms -probe 700us > build/tern-r25/wingtail/pack1.csv
build/tern-wing -set wingtail -phase pack -series 2 -pairs 6 -target 4ms -probe 700us > build/tern-r25/wingtail/pack2.csv
build/tern-wing -set wing -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r25/wing/pack2.csv
```
