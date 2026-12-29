# 同じ入力に掛けるプロファイルを全列挙したときの加減算数

[導出と使い方](../../docs/JOHNSON_SWEEP.md)と[20条件の表](counts.csv)。
実行時間とメモリ転送は計っていない。加算・減算を1回ずつ数え、符号とコピーを無料とした計算である。

- `cube` は $1+[t=r]+\sum_{j=1}^d c_j\binom tj$ の $3^d$ 通り。`ternary` は交差サイズごとの全ての三値関数から零を外し、全体の符号で対をまとめたもの。後者の `d=0` は区分のための記号。
- `down,up` は包含和とその逆方向、`inverse` はプロファイル合成の前に行う二項変換の逆操作。`assemble_old,new` の差は途中で得た接尾辞和の再利用。`total_*` が全体。`directed_*` はブール束の演算グラフから数え直した値で、式を使った列と一致しなければ出力しない。
- `direction_lower` は入力から無料で得られない非比例方向の数。最小支持とその例は `min_support,support_witness`。`support_lower` は最初の方向を作る費用を含めた下界。
- `independent_assembly_total` は共通の基底を出した後で1個ずつ合成する対照。`cube_shared_down_total` は下りだけ共通化、`cube_paired_total` はさらに符号の反対の組で差を共有できる対照。空欄は適用外。

[単独の検算器](../../tools/sweepcheck/main.go)は `factorgrid` をインポートしない。`dense_cells` が正なら密な積とも比較した。全体で23,724,761係数分の参照計算となった。0の場合も全ての交差サイズの基底で係数を検査してある。

`ternary` の番号には注意がいる。検算器は最初の非零の値が正である方を代表に取り、実装は最後の非零の値が正である方を選ぶ。番号の順番や符号が変わっても組の総数と計算量は同じである。$k=2r$ では表の `total_new` も全行の逆変換を数えている。実装は半分の行で逆変換を省き、残りの行でも空の交差の値を直接読む。このため実装の加算数は表から `inverse/2 + m/2` を引いた値となる。[計画との照合](../../tools/sweepcheck/main_test.go)で全条件を検査する。

```sh
mkdir -p build
go run ./tools/sweepcheck > build/sweep-counts.csv
cmp results/sweepcheck/counts.csv build/sweep-counts.csv
go test -v -count=1 ./tools/sweepcheck
go test -v -count=1 -run 'Test(ProfileCube|VisitCube|Moments|Ternary)|ExampleCompile(ProfileCube|TernarySweep)' ./factorgrid
```

大きい方の数値検査では $16,6$ の各プロファイルを [CompileIntersection](../../factorgrid/intersection.go) で作り直す。全出力を比較するため、検査には70 MBを超すメモリを使う。`-short` を付けると1,093プロファイルの全出力比較を省略する。単独検算器もブール束を明示するので、小規模な参照専用である。
