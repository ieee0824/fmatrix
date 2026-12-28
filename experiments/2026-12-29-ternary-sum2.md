# 三値の2列積で一時出力を省く効果と、元のINT8配列から直接読む対照

[配置をそろえた実験](2026-12-28-ternary-fold.md)の直接加算を、実際の Go の `ternary.Pack` から使用する。左は三値の m×K、右は全域 INT8 の行優先 K×2、結果は INT32 の m×2。変換済みの左を使い、右は4種類を順に替える。出力は毎回上書きし、異なる積の結果は加算しない。

## 比較方法

- `direct` は従来の `ternary.Vector`、`added` は `ternary.VectorAdd`。K を128ずつ処理し、同じ行の次の区画から得た部分積を前の出力に足す。従来は別の配列にいったん書いて Go で加算し、後者は128幅の区画ならその場で加算する。K=128 は加算不要の対照。Kが128の倍数で128を超えるときに速度が改善し、余りがある場合は効果が小さくなるかを調べる。
- 補助出力は従来版が K>128 で最大 `8×min(m,4096)` B、直接加算版は K が128の倍数なら 0 B、余りのある今回の入力では従来版と同じ。圧縮済みの左の長さと作業量を[検査](../tools/tern_product.py)する。`auto` は既存の選択。`alias` は別に作った同じ実装、`again` は `added` とプランと出力先を共有する同じ処理。`added/direct` で確保位置が異なる影響は[配置の対照](2026-12-29-ternary-fold-repeat.md)でも見る。
- INT8 の左を4行ずつ SDOT で直接読む `row8` を加える。`row8` の準備は左の行優先のままのコピー1回。既に所有している左を借りる場合は準備不要。従来の並べ替えありの `dense` と `tile8` の短い方を `best8`、3方式の短い方を `all8` とする。積の比較では正逆それぞれ・時計ごとに選ぶ。準備を含む総時間は各方式の「準備1回＋指定回数×積」を作ってから最短を取る。双方に準備費を課す場合と、INT8側の準備を全て免除する場合を区別する。
- K が128の倍数では[まとめて右を読む内部実装](2026-12-29-ternary-strips.md)も加える。既存の圧縮形式や内部実装を一律に置き換える判断はしない。

## 入力と記録

[生成器](../cmd/ternmulbench/cases.go)の `sum2` 73形状。m=23、80、509、2,040、4,096、4,097、16,320、K=128、256、257、384、416、509、1,024、1,025、4,096、4,127 の直積と、K=384 の m=2,032、2,048、2,056。K=128 は7件、128の倍数で複数区画は31件、端ありは35件。同じ形状を再使用する開発用。確認用の `confirm` は開かない。

Apple M2、Go 1.27.5、1スレッド。計時の前後に全出力を整数の直接積と比較する。積3系列各8正逆対、準備2系列各6正逆対。[負荷の注意印、3時計と速度差の判定](2026-12-28-ternary-load.md)を固定する。Mac上の別の研究用計算は止め、独立した初代Zeroでの計測とUSB制御を継続する。ソース `8057f4f27b8dbe37f0acd71c99a7924a2e9c71bb`、バイナリのSHA-256 `dcb9c0594a947a06a7026fddba4f55d4cfc7b1a30f22fdf37407cae3db515e23`。

```sh
go build -tags accelerate -o build/tern-sum2 ./cmd/ternmulbench
GOMAXPROCS=1 build/tern-sum2 -set sum2 -phase verify
shasum -a 256 build/tern-sum2
mkdir -p build/tern-r27/sum2
export GOMAXPROCS=1
set -C
build/tern-sum2 -set sum2 -phase mul -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r27/sum2/mul1.csv
build/tern-sum2 -set sum2 -phase mul -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r27/sum2/mul2.csv
build/tern-sum2 -set sum2 -phase mul -series 3 -pairs 8 -target 5ms -probe 700us > build/tern-r27/sum2/mul3.csv
build/tern-sum2 -set sum2 -phase pack -series 1 -pairs 6 -target 5ms -probe 700us > build/tern-r27/sum2/pack1.csv
build/tern-sum2 -set sum2 -phase pack -series 2 -pairs 6 -target 5ms -probe 700us > build/tern-r27/sum2/pack2.csv
python3 -B - <<'PY'
from pathlib import Path as P
import gzip
for suite in ["sum2"]:
 out=P('results/row-order/ternary')/suite
 out.mkdir(exist_ok=True)
 for src in sorted((P('build/tern-r27')/suite).glob('*.csv')):
  with (out/(src.name+'.gz')).open('xb') as w: w.write(gzip.compress(src.read_bytes(),mtime=0))
PY
for s in sum2;do python3 -B tools/tern_series.py $s;python3 -B tools/tern_series.py $s --check; done
python3 -B tools/tern_load.py sum2
python3 -B tools/tern_load.py sum2 --check
python3 -B tools/tern_payback.py sum2
python3 -B tools/tern_payback.py sum2 --check
```
