# 左を準備してそのまま N 回掛けた総時間を測る

[前の計算](../docs/TRIT_WINDOWS.md)では、準備と積を別々に測った値の和から、特定の再利用回数でだけ有利になる場合があると見積もった。例えば、左が240×128の三値、右が128×2の INT8 では `b48` が3種の INT8 のいずれよりも速い範囲は15〜43回。ここでは同じ入力を使い、実際に続けて動かす。新しい入力への一般化を検証する試験とは区別する。

## 手順

- 左と右4枚、整数の正解を [以前](2026-12-29-ternary-radix.md) と同じ種から復元し、形状ごとにハッシュと左・作業領域の長さを以前の記録と突き合わせる。K は内積長。行数は240、右は1列か2列。全70条件を3系列で無作為順に実行する。
- 1試行の費用は左の準備1回と、右を0、1、2、3、0、…と交換しながらの N 積の合計。出力先と作業場所は事前に確保し、積ごとの右の並べ替えは計時する。変換で使う割当てを含めるが、以前と同様に自動GCを計時の外へ置き、割当てを伴うバッチの上限は準備1回の大きさから決める。長期の回収費用は含めていない。
- 元の行優先 INT8 はすでに持っている。`row8` は左をコピーせずその場で読む。`sameread` は同じ入力、同じ出力、同じ関数の負の対照。`dense` と、1列専用（K=128で `pinned`、他は `vec8`）または2列専用（`tile8`）も元の INT8 から出発して左を変換する。三値側は1列を5個1 Bの `s30`、2列を2ビット `b48` に固定する。全ての入力を各実装で前後に検算する。

## 判定と当初の見通し

[3時計と負荷の注意印](2026-12-28-ternary-load.md)を使用。各系列は10対で、各対内で5方式の順序を無作為に選び、逆順でも実行する。主要判定は[事前に得た範囲](../results/row-order/ternary/radix/windows.csv)と同じ順序で集計する。方式ごとに正逆の時間を平均してから対の中央値を取り、3つの INT8 の最小を圧縮候補で割る。全ての系列と時計で、全対と4方式の共同の印除外後の両方で1.05を超えれば「速い」、全てが1/1.05未満なら「遅い」。どれかで2対未満なら「不足」、残りは「保留」。個々の正逆対と時計ごとに最も速い対照を選ぶ判定、近傍の確認計算だけを使う判定も示す。

予測区間の内側、下限より前、上限より後、空区間、計時対不足の群ごとに判定を記録する。内側では短縮し、外側では5%を超えて安定する短縮にはならない、という見通し。区間外で必ず遅いという仮説は置かない。境界の前後を集中的に選んでおり、70条件を独立の70標本とは数えない。

| 列 | K | N |
|---:|---:|---|
|2|128|1, 4, 8, 12, 14, 15, 16, 24, 32, 40, 43, 44, 48, 64, 128|
|2|1,024|1, 4, 8, 16, 24, 32, 64, 128, 256|
|2|12,288|4, 8, 10, 11, 12, 16, 32, 64, 128, 256, 305, 306, 384, 512|
|2|65,408|4, 6, 7, 8, 16, 32, 64, 128|
|1|同じ4種類|1, 8, 16, 32, 64, 128|

## 再現

Apple M2、Go 1.27.5、1スレッド。Mac上の別の性能調査、ビルド、解析、テストとは重ねず、別筐体の初代ZeroのUSB制御だけを継続する。ソース `aef5fbf9e006814c7941ec2be11cf1f3e885cb64`、実行ファイルのSHA-256は `9b463326549d1a3564acb8efc82e0a234a923586f873acb6a7987540c8bc8664`。

```sh
export GOMAXPROCS=1
go build -tags accelerate -o build/tern-burst ./cmd/ternmulbench
build/tern-burst -set burst -phase verify
shasum -a 256 build/tern-burst
mkdir -p build/tern-r30/burst
set -C
build/tern-burst -set burst -phase mul -series 1 -pairs 10 -target 5ms -probe 700us > build/tern-r30/burst/mul1.csv
build/tern-burst -set burst -phase mul -series 2 -pairs 10 -target 5ms -probe 700us > build/tern-r30/burst/mul2.csv
build/tern-burst -set burst -phase mul -series 3 -pairs 10 -target 5ms -probe 700us > build/tern-r30/burst/mul3.csv
python3 -B - <<'PY'
from pathlib import Path
import gzip
out=Path("results/row-order/ternary/burst")
out.mkdir(exist_ok=True)
for i in (1,2,3):
 src=Path("build/tern-r30/burst")/f"mul{i}.csv"
 with (out/(src.name+".gz")).open("xb") as w:
  w.write(gzip.compress(src.read_bytes(),mtime=0))
PY
python3 -B tools/tern_burst.py
python3 -B tools/tern_burst.py --check
```
