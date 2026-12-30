# 右の行を少数反転すると、密な正方行列の積はどれだけ変わるか

[行列の構成](../docs/MERGE_FRAGILE.md) ・ [原始ベクトルと過半数](../docs/MERGE_PRIMITIVE_PRIOR.md) ・ [計時用の積](../tools/mergecheck/fragile/timed.go) ・ [分類と表の処理](../tools/mergecheck/fragile/timed_table.go) ・ [判定手順](2026-12-30-flowbench.md)

各入力で左行列 $A$ を固定し、右行列 $B$ は同じ法則で4枚作る。右の数行だけを反転すれば、多数の中間式が同時にゼロになっていた条件が変わる。計算の早い段階でゼロを発見して式を飛ばす場合と、両側の区間を代表にまとめてから小さい問題を解く場合を比べる。元の計数の結果を見た後に決めた追加計測である。

## 行列と時間の範囲

`generate(r,true,4723)` の `pooled`。$n=r^2$ として $A$ も $B$ も $n\times n$、行優先。右の4枚は最初の1枚を既存の生成器に一致させてから、同じ乱数列で分類符号をさらに3回生成し、同じ局所基底に適用。変更する物理行を均等に選び、端の区間から順に該当する区間の先頭行の符号を反転する。

| $r$ | $n$ | 元の区切り $k$ | 反転する行数 |
|---:|---:|---:|---|
|8|64|4|0、4、8|
|16|256|4|0、8|
|32|1,024|8|0、8|

同じ8行の変更と変更なしを主比較の6件とする。64次の4行変更は、以前の規則 $2r/k$ の結果と接続するために加えた。既存の算術数は最初の右辺についてのもので、残り3枚は異なる値になる。

- 全方式で、1反復は**正方行列4枚分**の積。1枚あたりの時間を報告する。1反復で目標の50ミリ秒を超える方式は反復数1。専用の幅4を使う場合も、1回の積で全 $n$ 列を処理する。4枚の間で前回の出力や辞書を使い回すことはない。
- $A$ の固定分類、原始ベクトル、局所の回路は準備済み。右の各行の読み集め、分類、最大公約数、整数除算、過半数の検出、必要な補正区間の選択、薄い表の再構築、倍率と物理出力の復元は、各方式が使う分を時間に含む。生成式から使える因子は、入力生成と正しい出力の検算だけに使用する。
- 計時前に4枚全ての全要素を生成式による独立の積と比較。整数入力を変更していないか、出力全体を上書きしたかを確認する。反転した出力も同様に確認する。整列と表を使う方式はこの入力の係数範囲 $[-64,64]$ と、内積方向で物理的に連続した長さ $r$ の区間を利用する。
- 大きな $B$ を前処理して固定したときの逆向きの積は対象外とする。生成器での $A$ と $B$ の構造をこの比較の外で一般の行列に仮定しない。1,024次では、整数入力・出力だけでも $6n^2$ 語で48 MiB。全方式を同時に準備するプロセスのメモリはこれより大きい。

## 対照と判定

|記号|行うこと|
|---|---|
|dense|行、内積方向、列の順で int64 の三重ループ。内積の最初で上書き|
|positive、ready|同じ平衡回路で、正項または到着した正項を考慮する。幅は $n$|
|ready4、flat|入力と出力を4列ずつ詰め直す。その往復を含めて前者は到着判定、後者は固定順の積|
|raw|区間内で元の値が全て一致するものだけまとめる|
|primitive|符号と最大公約数で正規化して、代表の積を計算、倍率を復元|
|majority|さらに局所表の列ごとに過半数を調べ、薄い補正行列の積を取る|
|repliteral|倍率を戻す積も共有し、薄い補正の二値と例外を表で引く。局所の内積は代表の直接積|
|reptable|`repliteral` の局所の内積のみ、平衡回路の `FlowGuarded` に替える|
|blas、blas32|倍精度、単精度の単一スレッド BLAS。$33\times22\times1024<2^{24}$、4枚とも全要素を確認する|

[伝播の実験](2026-12-30-flowbench.md)と同じ独立参照窓、複製検査、順逆12対と三つの時計の判定を使う。複製は `positive`。系列55201と55202の2本、7件各13方式、合計4,368観測を記録する。

主判定 `primary` は `reptable` と整数8方式（`dense` から `majority` まで）。`literal` は `repliteral` を同じ8方式と比べる。`local` は `reptable` と `repliteral` の1点の違い、`mode` は `ready` と `positive`、`layout` は `ready4` と `ready`、`static` は `flat` と `ready4` の違いを見る。`reference` は `reptable`、`repliteral`、`majority` と BLAS の両精度。`all` は `reptable` と `repliteral` を各々複製と自分以外の全てと比べる。複数の対照に対する高速判定には、全てに対する高速判定を必要とする。

~~~sh
go build -tags accelerate -o build/fragile552 ./tools/mergecheck/fragile
export GOMAXPROCS=1 VECLIB_MAXIMUM_THREADS=1
build/fragile552 -time -audit > build/fragile552-audit.csv
cmp results/fragilebench/audit.csv build/fragile552-audit.csv
for seed in 55201 55202; do
    p=build/fragile552-product-$seed
    build/fragile552 -time -series "$seed" -health "$p-window.csv" > "$p.csv"
done
for seed in 55201 55202; do
    go run ./tools/schedulecheck -series "$seed" -roster build/fragile552-audit.csv \
        "build/fragile552-product-$seed.csv"
done
mkdir -p build/fragile552-results
python3 -B tools/flowbench/report.py --fragile --from-build --out build/fragile552-results
~~~

`-time` を付けなければ、これまでの算術の計数実験を行う。`-series` は計測順のみを決める。入力の `-seed` は計数専用である。
