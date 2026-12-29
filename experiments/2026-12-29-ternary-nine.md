# 9個を2バイトにして右を一度に何行へ使うか

三値行列 `A(m,K)` と全範囲の INT8 の `B(K,n)` から行優先 INT32 の `AB` を得る。左を18行単位で詰め、偶数行と奇数行に分けて、9個を2 Bで表現する。9本の内積への変換はバイト単位の定数倍と加減算だけで行う。最後に18行に満たない部分だけは既存の2ビット形式を用いる。[1・2列](../docs/TRIT_NINE_STREAM.md)と[4列](../docs/TRIT_NINE_WIDE.md)のコードと命令数を先に検証した。以下は実時間を見る前に固定する。

## 比較する問い

1. 同じアドレスで同じ符号を使い、右を18行と36行で共有する `nine18`、`nine36` を比較する。1・2列で36行単位にすると、端数のないときに右の読取りは半分。積の判定は両幅を分ける。4列は18行版で、右を並べ替える費用を積に含める。手順を変えない対照は `same9/nine18`（バッファ共有）と `alias/auto`（独立に左を準備）。
2. 1列は `nine36/s30`、2列は `nine36/b48`、4列は `nine18/pair` を主比較とする。`s30` は5行から6本の内積を作る30行版、`b48` と `pair` は2ビット形式の48行版と4列を2列ずつ処理する版。異なる符号の効果も確認するため1・2列の `b16`、`s10`、`b48`、`s30`、`look30`、`sh30`、`carry`、4列の `base4`、`look`、`shift`、`halves`、`short`、`six` を残す。主比較を実測後の最速方式へすり替えない。
3. 1・2列は行優先のまま掛ける `row8` と変換済み INT8 の `dense` と専用の `pinned/vec8/tile8` の最小（`all8`）、4列は `dense` と `tile8` の最小（`best8`）にも比較する。1回の準備と1〜2,048回の積の合計は各方式で別々に求めてから基準の最小を採る。`row8` を手持ちとして変換を免除する場合も示す。

## 形状と計時

[同じ75形状](../cmd/ternmulbench/cases.go)の1・2列が `nine` 150件、4列が `nine4` 75件。全て開発用で `confirm` は使わない。

- 主な観察点は、上記の行グループがいずれも端数を残さない720行。K=128、256、384、512、768、1,024、1,152、1,536、1,664、2,048、4,096、6,400、8,192、12,288、24,576、65,408。左はKの160倍のバイト数で2ビット版の8/9、5個版の10/9になる。`nine36` が `b48` より命令数で初めて少なくなる1列 K=256、2列 K=1,152 の直前と直後で、実時間の優劣も変わるか調べる。
- 18、19、35、36、37、70、144、180、238、240、509、719、721、1,440、2,040、2,880、4,096行ではK=128、1,024、4,096。とくに719、720、721行の変化を見る。さらに36、240行でK=65,408を加える。
- 4列の `pair` に対して転置込みの命令数が逆転する境界もそろえた。144行でK=1,536と1,664、288行で4,992と5,120、432行で17,408と17,536。主ループだけの命令数は逆転しない。最後に行数とKを固定して列数だけを変えられるよう1・2列でも同じ形状を残した。

Apple M2、Go 1.27.5、1スレッド。積は各8正逆対の3系列、準備は各6対の2系列。[計時と注意印の条件](2026-12-28-ternary-load.md)に従い、全対と注意印除外後、3時計の各系列で同じ方向に5%を超えた場合を勝敗とする。4種類の右を交換して1積に換算し、整数参照で計時の前後に全出力を確認する。Mac上の別の研究用計算は同時に実行しない。独立した初代Zeroの計測とUSB制御は続ける。ソース `166a3405f60b45d6fd5e345ba345b2b6d38b8f61`、実行ファイルの SHA-256 は `36ee9c76dc3029690c3be7bb9e6d7949b491501c033fe40c24ea78f534d9834c`。

```sh
go build -tags accelerate -o build/tern-nine ./cmd/ternmulbench
for s in nine nine4; do
    GOMAXPROCS=1 build/tern-nine -set "$s" -phase verify
done
shasum -a 256 build/tern-nine
mkdir -p build/tern-r29/{nine,nine4}
export GOMAXPROCS=1
set -C
build/tern-nine -set nine -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r29/nine/mul1.csv
build/tern-nine -set nine4 -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r29/nine4/mul1.csv
build/tern-nine -set nine4 -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r29/nine4/mul2.csv
build/tern-nine -set nine -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r29/nine/mul2.csv
build/tern-nine -set nine -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r29/nine/mul3.csv
build/tern-nine -set nine4 -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r29/nine4/mul3.csv
build/tern-nine -set nine -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r29/nine/pack1.csv
build/tern-nine -set nine4 -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r29/nine4/pack1.csv
build/tern-nine -set nine4 -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r29/nine4/pack2.csv
build/tern-nine -set nine -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r29/nine/pack2.csv
python3 -B - <<'PY'
from pathlib import Path as P
import gzip
for suite in ["nine","nine4"]:
 out=P('results/row-order/ternary')/suite
 out.mkdir(exist_ok=True)
 for src in sorted((P('build/tern-r29')/suite).glob('*.csv')):
  with (out/(src.name+'.gz')).open('xb') as w: w.write(gzip.compress(src.read_bytes(),mtime=0))
PY
for s in nine nine4;do python3 -B tools/tern_series.py $s;python3 -B tools/tern_series.py $s --check; done
python3 -B tools/tern_load.py nine nine4
python3 -B tools/tern_load.py nine nine4 --check
python3 -B tools/tern_payback.py nine nine4
python3 -B tools/tern_payback.py nine nine4 --check
```

## 追加で計時前に固定する問い

[前の測定から作った回数の区間](../docs/TRIT_WINDOWS.md)を今回も計算する。1・2列は `all8` との比較で `free=2`（行優先の元の左だけ手持ち）、4列は `best8` と `free=0`（変換を両側に課す）を主とし、全ての INT8 が準備済みの `free=1` も出す。同じ比較相手のままで準備と積の費用を足し、最後に基準間の最小を取る。上記の生データを使うため、単独で準備と積を連続実行した結果とは区別する。

```sh
python3 -B tools/tern_window.py nine nine4
python3 -B tools/tern_window.py nine nine4 --check
```
