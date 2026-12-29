# 例外の列挙、24ビットの折り返し、2行への補正を分けて測る

[前回の観測](../results/row-order/ternary/rescue.md)では非零率5%と10%の独立な三値で例外補正が表引きより速く、20%では右が2列のときに負けた。どの費用が変われば使える範囲が広がるかを調べる。形状は前回の9種類、右は1列と2列、乱数は別系列。今回の主な対象は10%、12%、14%、16%、18%、20%の108条件。

左は M×K の三値（−1,0,1）で、10行ずつ、各列を偶数行と奇数行の5個ずつに分けて1バイトで保存する。右は K×N の全域 INT8。結果は元の行順で INT32。精度を落とさない。1回の積の計測単位は右4枚の積。準備は行順の左から1枚を検査して圧縮する。両者の時間を別に測る。

## 違いを確かめる対

- `fastrepair/repair` で、[例外位置を64バイトずつ求める処理](../docs/TRIT_SCANREPAIR28.md)の準備への影響を調べる。積は同じ関数なので、同一の積での差も点検する。両者は同一形式の補正列を持つが、別々の割当てである。
- `delayed/fastrepair` で[24ビットへ戻す処理を遅らせる効果](../docs/TRIT_DELAYED28.md)を調べる。`pairfix/delayed` で係数が2行にしか掛からない場合の省略を調べる。準備は同じ関数。`copypairfix/pairfix` は同じ呼出し、`alias/auto` は独立な同方式の対照。
- 主比較は `pairfix/look40` と `pairfix/repair`。表引きの `look40`、元の補正、組ごとに決める `scan64`、2ビット `b48`、三値9個を2 Bの `nine36`、符号別の疎な格納 `signedcsr`、3種のINT8中最速の結果と比べる。INT8は全体を見て1種類に固定せず各方向・対・時計ごとに最速を採る。
- 保持する補正列は1件4 Bで本体の1/16まで。超えると全体を `look40` へ戻す。どれも先頭128件の作業配列を保存容量には算入しない。`ScanRepair28` では一時的に補正512 Bとマスク1,024 Bを使う。準備と積の加算は各系列の全組合せで行い、元の行順の INT8 はコピーを免除した場合を主とする。

## 例外数と位置をどうそろえたか

[入力のダイジェストと方式別の保持量](../results/row-order/ternary/patch/profile.csv)を計測前に保存した。`p05` から `p30` は各要素が独立で、非零なら正負同確率。非零率が低いときの位置は高いときの部分集合、共通の位置は同じ符号とした。非零率5%、10%もまとめ、前回と比べる。左は右の列数で変えない。

残る3種類は例外1個が要する仕事を切り分けるための人工入力。5行×128列ごとに1個の圧縮バイトだけが非零で、それを例外にした。`ptwo` は `(1,−1,−1,0,−1)` またはその符号反転を入れる。`pfour` は3成分目だけを反転する。圧縮バイトは前者が ±89、後者が ±71。`pmix` は各例外で両者から乱数で選ぶ。非零位置、圧縮後の例外の位置と総数、右の入力、保持量をそろえられる。入力値や計算結果は異なる。これらと独立な入力は分けて示す。

下表は N=1 の9行列だけを足したもの。表引きに戻る場合も入力の例外は数えた。最後の列は補正を使い、かつ最初の128件を超えた行列数である。

| 入力 | 全例外 | 2行で補正 | その他 | 表引きへ戻る | 129件以上を保存 |
|---|---:|---:|---:|---:|---:|
| `p05` | 219 | 218 | 1 | 0 | 0 |
| `p10` | 1637 | 1613 | 24 | 0 | 3 |
| `p12` | 2826 | 2779 | 47 | 0 | 5 |
| `p14` | 4388 | 4313 | 75 | 0 | 6 |
| `p16` | 6560 | 6419 | 141 | 0 | 6 |
| `p18` | 9150 | 8934 | 216 | 0 | 6 |
| `p20` | 12399 | 12070 | 329 | 0 | 6 |
| `p25` | 23063 | 22194 | 869 | 1 | 7 |
| `p30` | 37931 | 36125 | 1806 | 9 | 0 |
| `ptwo` | 14320 | 14320 | 0 | 0 | 6 |
| `pfour` | 14320 | 0 | 14320 | 0 | 6 |
| `pmix` | 14320 | 7118 | 7202 | 0 | 6 |

## 計時と判定

Apple M2、Go 1.27.5、実行枠を1つに設定する。物理コアは固定しない。[順序試験](2026-12-29-ternary-routing.md)と同じ正逆対、時計、負荷検査を採用する。積は3系列×10正逆対、準備は2系列×8正逆対。全ての対と前後の確認計算および時計で印が付いた対を除いた場合の両方を比べる。各系列で有効対が2未満なら不足。全系列の実時間、スレッド時間、プロセス時間において両方の倍率が全て1.05超なら速い、全て1/1.05未満なら遅い。それ以外を保留。正逆対の中だけの負荷確認を補助として残す。異なる入力から最速方式を組み合わせた値を実測したとは扱わない。

```sh
go build -o build/tern-patch ./cmd/ternmulbench
mkdir -p build/tern-r54/patch
build/tern-patch -set patch -phase verify
build/tern-patch -set patch -phase profile | cmp results/row-order/ternary/patch/profile.csv -
export GOMAXPROCS=1
build/tern-patch -set patch -phase mul -series 1 -pairs 10 -target 3ms -probe 450us > build/tern-r54/patch/mul1.csv
build/tern-patch -set patch -phase mul -series 2 -pairs 10 -target 3ms -probe 450us > build/tern-r54/patch/mul2.csv
build/tern-patch -set patch -phase mul -series 3 -pairs 10 -target 3ms -probe 450us > build/tern-r54/patch/mul3.csv
build/tern-patch -set patch -phase pack -series 1 -pairs 8 -target 3ms -probe 450us > build/tern-r54/patch/pack1.csv
build/tern-patch -set patch -phase pack -series 2 -pairs 8 -target 3ms -probe 450us > build/tern-r54/patch/pack2.csv
```

計測用コードは `afa4eda7`、バイナリの SHA-256 は `e0f2834c258347d56431838602e5bbe7c414b92ff379459c00c1dc1ff188a885`。
