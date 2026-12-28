# 三値を4個ずつ残す方式で端数の内積を切らずに済ませる

[表現、補正式と積の本数の下限](../docs/TRIT_FRINGE.md) · [18行と10行の組を混ぜる比較](2026-12-29-ternary-edgerule.md)

三値 M×K に全域の INT8 K×N を掛け、全出力を元の順で INT32 に書く。18行ずつの圧縮ができない r=M mod 18 行を対象にする。従来は同じ2ビットでも128位置ずつ別の計画を持ち、内積を途中で切って足し合わせていた。今回は r 行を4行以下のグループで処理する。最後まで積を続ける効果を、符号と計画を変える効果から切り分ける。

## 比べる実装

- `fringe` と `fringe128` は同じ左、右、出力、作業領域と同じ端数用コードを使う。後者は端数の内積を128ごとに完了し、次の部分和を合算する。左の準備は同じ。`copyfringe` は前者の積も共有する。K=128 だけの場合と r=0 の場合は `fringe128` にも分割が発生しない。
- `nine36`（N=1,2）または `nine18`（N=4）を旧方式の主基準にする。本体の処理、左本体と端数を合わせた保存バイト数、必要な作業領域は `fringe` と同じ。左の管理情報、端数の配置、積のコード、処理の区切りが違う。`fringe128` と旧方式の差は区切り以外を合わせた効果になる。
- 上に加えて `cover`、形状だけで決めた `route`、通常入口 `auto` と独立にそれを作った `alias`、密な INT8 を測る。N が1、2なら INT8 は行順、密、各幅向けの3方式から最速、4なら後二者から最速を採る。準備込みでも比較する。1、2列では元の入力に相当する行順のコピーを免除する。4列では各方式に準備費を課す。準備済みの基準への感度も併記する。既定の経路は変更しない。

## 計測前に決める形状と判定

| M | K | 組数 | 見ること |
|---|---|---:|---|
|1〜4|128、256、2,048、8,192、65,408|20|本体なしで各方式を単離する|
|36〜53|128、256、2,048、8,192|72|本体36行と全ての余り|
|720〜737|2,048|18|本体が支配する場合|
|144 に 0、1、2、3、4、7、9、16、17 を加える|65,408|9|内積が最長の場合|

119組を N=1,2,4 で測る。計357形状。主比較は r=1,2,3、K≥2,048 の63形状と、全357形状での `fringe` 対 `fringe128` および旧方式。前者は本体なし27件、36行に続く18件、720行に続く9件、144行に続く9件。副比較は本体なし、短い内積、大きな本体、最長の内積を分けて示す。K=128 または r=0 の場合は分割の効果についての負の対照であり、上記の全体にも含む。r=0 で別の方式を入れる効果は想定しない。

Apple M2、Go、1スレッド、合成入力の種2026122913。右4枚を切り替え、計時前後に直接積と全要素を照合する。左の準備と積を別々に測る。積は3系列×正逆8対、準備は2系列×正逆6対。全系列で、実時間・プロセス時間・スレッド時間の対ごとの比の中央値が、全対と負荷の注意印を除いた対の双方で基準÷候補が1.05超なら速、1/1.05未満なら遅、ほかは保留。有効対が2未満の系列があれば不足。系列全体の基準速度の代わりに各対の近傍を使う感度検査も残す。計時中は手元でビルドや集計を重ねない。別筐体の初代Zeroでの実験は独立に進める。時刻の逆行など生データの破損は比を見る前に系列単位で隔離して取り直す。

## 再現

```sh
go build -o build/tern-fringe ./cmd/ternmulbench
mkdir -p build/tern-r36/fringe build/tern-r36/fringe4
export GOMAXPROCS=1
build/tern-fringe -set fringe -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r36/fringe/mul1.csv
build/tern-fringe -set fringe4 -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r36/fringe4/mul1.csv
build/tern-fringe -set fringe4 -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r36/fringe4/mul2.csv
build/tern-fringe -set fringe -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r36/fringe/mul2.csv
build/tern-fringe -set fringe -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r36/fringe/mul3.csv
build/tern-fringe -set fringe4 -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r36/fringe4/mul3.csv
build/tern-fringe -set fringe4 -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r36/fringe4/pack1.csv
build/tern-fringe -set fringe -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r36/fringe/pack1.csv
build/tern-fringe -set fringe -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r36/fringe/pack2.csv
build/tern-fringe -set fringe4 -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r36/fringe4/pack2.csv
```
