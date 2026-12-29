# 行列から隠れた直積を見つけて繰り返し掛ける

固定した $m\times n$ 整数行列と、毎回変わるベクトルまたは複数列を扱う。入力の行と列は独立に並び替えられ、異なる倍率やコピーがあってよい。小さい行列の積に分かれる形を自動で復元する。[実行できる例](example_test.go)と[数学的な前提](../docs/FACTOR_GRID.md)がある。

## まず試す

```go
p, err := factorgrid.CompileShared(a, m, n)
if err != nil { return err }
work := make([]int64, p.WorkLen())
if err := p.Mul(y, x, width, work); err != nil { return err }
// x is n × width, y is m × width. The same plan also computes Aᵀy.
if err := p.MulTranspose(z, y, width, work); err != nil { return err }
```

全て行優先、要素は `int64`。右辺の幅は1以上。`work` を入出力と重ねない。正方行列では入出力を全く同じスライスにできる。準備後は元の配列を保持しない。積と転置積は作業域を再利用し、右辺の幅で大きくならない。複数の呼び出しを同時実行する際は出力と作業域を別々に取る。

- ゼロがある場合や符号を行と列の二つの符号の積にできない場合は `ErrSign`。現時点で一般の符号付き・疎行列には使えない。
- 正の表に分けられても直積の軸が一つしかなければ、密な係数表をそのまま持つ場合がある。`Stats` で軸数と演算数、`RetainedBytes` で計画の保持バイト数、`WorkLen` で必要な作業語数を確認できる。保持量には配列や構造体を含め、アロケータの丸め、呼び出し元の配列、準備時のピークは含めない。
- 表現は整数上の等式に従う。実行は符号付き64ビットの折り返しを許す。整数値そのものが要るときは[絶対値での評価](../docs/FACTOR_GRID_PATHS.md)で十分な桁数を確認する。

## 計画の選び方

| 入口 | 得られるもの |
|---|---|
| [Analyze](analyze.go) | 両側に正の倍率を許す最も細かい座標、比例するコピーのラベル |
| [Factor](primitive.go) | [原始な核を厳密に直積にする](../docs/FACTOR_GRID_SHARING.md)小行列と、物理的な倍率、軸の組分け |
| [Compile](compile.go) | [整数化した各段](../docs/FACTOR_GRID_PATHS.md)をそのまま置く計画 |
| [CompileShared](catalog.go) | 同じ段の同じ小行列を索引の費用込みで安くなるときだけ共有 |
| [CompilePlanned](order.go) | [演算数か保存量を優先](../docs/FACTOR_GRID_ORDER.md)して順番を選ぶ。[二値軸の一部](../docs/FACTOR_GRID_BINARY.md)では探索を省く |
| [CompileExtra](order.go) | 中間ベクトルを何語まで余分に広げてよいか指定して同じ最適化を行う |
| [CompileReweighted](reweight.go) | [中間の共通倍率](../docs/FACTOR_GRID_TRANSFER.md)をどちらの段に持たせるか選び、通常の順のまま保存量を抑える |
| [CompileJoint](joint.go) | 軸順と倍率を置く側を同時に選ぶ。目的と追加容量は CompileExtra と同じ |
| [CompileEndpoints](endpoints.go) | 行と列から倍率を外す二つの順で同時最適化し、費用の小さい方を使う |
| [CompileJohnson](johnson.go) | [同じ個数を選ぶ全ての組](../docs/JOHNSON_LAYER.md)と未知の対応を復元して包含変換を行う。不一致は `ErrJohnson` |
| [CompileJohnsonMethod](johnson.go) | [二人組と中央の層の計算](../docs/JOHNSON_PAIRS.md)を切り替え、同じ64ビット演算で比較する |
| [RecognizeLayers](layers.go) と [CompileBetween](between.go) | [行と列で組の大きさが違う場合](../docs/JOHNSON_CROSS.md)の復元と積 |
| [CompileBanded](banded.go) | [必要な次数だけの作業配列](../docs/JOHNSON_BAND.md)を正方向と転置で共用 |
| [CompileIntersection](intersection.go) | [距離ごとの係数から直接積を作る](../docs/JOHNSON_IMPLICIT.md)。区間表の保存を省く |
| [CompileProfileCube](profile_cube.go) と [CompileTernarySweep](ternary_sweep.go) | [同じ入力で多数の係数を試す](../docs/JOHNSON_SWEEP.md)。全結果を持たずに1行ずつ取り出せる |
| [RecognizeRadial](profile.go) | [距離ごとに異なる値を持つ行列](../docs/JOHNSON_RADIAL.md)を復元し、係数を置き換えて再利用する |
| [CompileParity](parity.go) | [奇偶で向きの決まる部分族](../docs/PARITY_GRID.md)の三つの計画。不一致は `ErrParity` |

固定長整数で通常の認識、係数の構築は $O(mn)$ 時間、入出力とは別に $O(m+n)$ 語。順番の最適化には追加費用がある。軸数 $k$、コピーを除いた核が $p\times q$ のとき、順番まで含めた最悪時間は $O(mn+kpq)$。正方で全軸が二値の場合、通常の積は一列あたり $O(N\log N)$ 算術回である。$N$ は核の次数で、物理的なコピーと尺度に $O(m+n)$ 回が別にかかる。通常の復元には行列の構成を渡す必要がない。交差数を指定して直接組み立てる計画や複数プロファイルの計画では、同じ論理座標とその形状を与える。

```sh
go test -count=1 ./factorgrid
go test -race -count=1 ./factorgrid
```
