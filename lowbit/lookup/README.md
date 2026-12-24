# 低ビットの左辺を再利用する Go パッケージ

[実行できる例](example_test.go) · [関数とエラー](lookup.go) · [列の変換の比較](../../docs/COLUMN_RESULTS.md) · [疎な場合の比較](../../docs/MASK_RESULTS.md)

`lookup.Pack(a, m, k, w, options)` は行優先の左辺を検査して保存する。左を使い終えたら元のバイト列は手放せる。同じ計画で右辺と出力列数を変えられる。1、2、4ビットは順に −1〜0、−2〜1、−8〜7。右は −128〜127 の整数を取る。丸めは行わない。すべての右で int32 の答えが保証できる長さに制限している。

```go
plan, err := lookup.Pack(a, m, k, 4, lookup.Options{
    Method: lookup.SparseDual, Group: 4, MaxTableBytes: 16 << 10,
})
if err != nil {
    return err
}
work := make([]uint32, plan.WorkLen())
dst := make([]int32, m*n)
if err := plan.Mul(dst, x, n, work); err != nil {
    return err
}
```

この断片は `a` が長さ `m*k`、`x` が長さ `k*n` の `[]int8` で、寸法が検査済みの呼び出し元を想定する。`dst` は毎回上書きし、`work` は再利用できる。共有してよいのは圧縮計画と読取り専用の入力。出力と作業領域は呼び出しごとに独立させる。測定では一つのCPUコアだけを使った。

## 測定名と設定

| Method | その他の指定 | 対応する測定 |
|---|---|---|
| Pairs（省略時） | Group 8（省略時）または4 | lut8-pairs または lut4-pairs |
| Pairs | Group 8、Banded true、MaxTableBytes 12,288 | 1、2ビットの band96 |
| DirectFour | 既定 | direct4 |
| BudgetFour、RankedFour、ExceptFour | 既定 | budget4、levels4、except4 |
| SignedTree、DyadicTree | 既定 | signed、dyadic |
| FirstTree、MedianTree | 既定 | first、median |
| SparsePairs | Group 1、4（省略時）、8 | sparse-pairs、basis4、basis8 |
| SparseDual | Group 1、4（省略時）、8 | dual-direct、dual4、dual8 |
| SparseDual | Group 4、MaxTableBytes 16,384 | dual4-half |
| SparsePairs | w=4、Group 4、CachePatterns true | memo4（左の準備だけが変わる） |

- 密な方式は既定で1区間の長さが幅1なら256、幅2なら128、幅4なら32。Group 8 の表は上から32、16、4 KiB。Group 4 はその1/8。Banded は左の同じ区間を行をまたいで連続配置する。
- 疎な方式の表は1パネルに最大4,096件。SparsePairs は1件4バイト、SparseDual は1件8バイト。Group 1 は右の詰め替えだけを行う。Group 4、8はそれぞれ1組16、256件を使う。上限が1組より小さければ ErrLayout。
- MaxTableBytes は呼び出し側の表の上限。0は各方式で許す最大長。`4*plan.WorkLen()` は実際に確保するバイト数。`plan.Bytes()` は保持配列だけを数える。左の準備時には一時記憶が別に必要。例えば4ビットの疎なマスクの選択に64 KiBの表を作り、CachePatterns ならさらに8 KiBを使う。これらは積のたびに作らない。
- 右の値を検査して3列、4列が収まらない場合、該当パネルを2列ずつに戻す。明示した幅や配列長が誤っている場合はエラーを返す。入力分布に応じた自動の方式選択は行わない。

`go test ./lowbit/lookup -run ExamplePack -v` で端数の使い方を検証できる。QEMU の数値はこの公開ラッパーが呼ぶ内部カーネルを直接計数したもの。CPUごとの最速設定を保証しない。
