# 右行列を最大17行で共有する場合の追加計測

[実装と読出し量](../docs/TRIT_TOGETHER.md) · [直前の同じ保存方式の比較](2026-12-29-ternary-fringe.md)

三値の M×K に全域の INT8 K×N を掛け、元の行順で INT32 の出力を得る。18行単位で処理できる部分を本体、残る r=M mod 18 行を端数とする。同じ左の圧縮済みバイト、右、出力、作業領域のアドレスを用い、右を読む処理が変わる3方式と元の `fringe` を比較する。速度を測る前に426形状での全出力を照合した。直前の実験と一部の形状は重なり、合成入力の種を変える。

## 主比較

1. `together/fringe` で、全体として現在の端数の計算より速いか。
2. `together/apart` で、同じ方向に右を並べる新しい方式で4行ずつ別々に読むときより、共有を増やすと速いか。
3. `together/pairs` で、右を最大8行まで共有する場合に対し、さらにまとめる効果があるか。2列では11行または13〜17行を一度に処理できないので、その条件も個別に示す。

各比較について全426件と r≥5 かつ K≥2,048 の243件を事前の集計対象とし、Nごとにも示す。後者は端数のみ117件、本体あり126件。4列の `apart/fringe` は右をレジスタ内で転置してインデックス付き `SDOT` を使う費用を含む。1、2列の `apart` は従来通り4行以下ごとに計算し、呼出し経路が変わる。r=0 の12件、1〜4行の93件、2列の2巡49件、短い内積、最長の内積も分ける。`copytogether` は `together` の積の関数まで共用し、差を想定しない。

| M | K | 1列幅あたり |
|---|---|---:|
| 1〜17 | 128、512、2,048、8,192、65,408 | 85 |
| 36〜53 | 2,048、8,192 | 36 |
| 144 に 0、3、4、5、7、8、9、11、12、13、16、17 を加える | 65,408 | 12 |
| 720 に 0、4、5、8、9、12、13、16、17 を加える | 2,048 | 9 |

## 対照と判定

Apple M2、1スレッド、入力種2026122919。積は右4枚を順に替え、計時外で直接積と全出力を照合する。左の準備も測る。通常入口の `auto` とその別の計画 `alias`、旧来の `nine36`（N=1,2）と `nine18`、`cover`、`route`、INT8も比較対象にする。INT8は1、2列では元の行順・密・各幅向け、4列では密と4列向けの最速。準備を含む場合には、1、2列は元の行順のコピーを免除、4列は両方式に準備を課す。

[前回の判定](2026-12-29-ternary-fringe.md)を維持し、積を3系列×正逆8対、準備を2系列×正逆6対で測る。全対と系列内で負荷の影響が疑われた対を外した値の両方で、全系列の実時間、プロセス時間、スレッド時間が揃って5%の幅を超えたものだけを速い・遅いと判定する。有効対2未満の系列があれば不足。中央値は全件と判定可能な同じ形状での除外前後を示し、近傍の対に基づく判定も別に調べる。時計の逆行などで系列が壊れた場合は比較の前に隔離して再実行する。

```sh
go build -o build/tern-together ./cmd/ternmulbench
mkdir -p build/tern-r38/together build/tern-r38/together4
export GOMAXPROCS=1
build/tern-together -set together -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r38/together/mul1.csv
build/tern-together -set together4 -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r38/together4/mul1.csv
build/tern-together -set together4 -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r38/together4/mul2.csv
build/tern-together -set together -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r38/together/mul2.csv
build/tern-together -set together -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r38/together/mul3.csv
build/tern-together -set together4 -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r38/together4/mul3.csv
build/tern-together -set together4 -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r38/together4/pack1.csv
build/tern-together -set together -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r38/together/pack1.csv
build/tern-together -set together -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r38/together/pack2.csv
build/tern-together -set together4 -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r38/together4/pack2.csv
```
