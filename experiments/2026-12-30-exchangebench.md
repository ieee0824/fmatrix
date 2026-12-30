# 同じ加算を使う回路で、作業配列を読む回数を変える

[最初の比較](2026-12-30-paritybench.md) ・ [その主判定](../results/paritybench/product_primary.csv) ・ [行列の定義](../docs/PARITY_GRID.md) ・ [追加した手順](../factorgrid/parity_fused.go) ・ [両端だけまとめる対照](../factorgrid/parity_ends.go) ・ [時間を測る前の検算](../results/exchangebench/counts.csv)

先の比較では、全ての隣接段で和を再利用する `overlap` は `pair` と `axis` に対して0勝、37敗、1保留だった。加算の数をさらに変える前に、同じ算術のまま複数段を一度に実行してみる。前と同じ19個の合成行列を使う追試である。未見の分布に対する評価は含まない。

## 二段を同時に計算する

各半分を長さ $h=N/2$ とする。最初の半分を $a$、後ろを $b$ とする。$z_0=a, z_1=a+b$、$d=Q-1$。現在の間隔を $t=2^{j-1}$ とすると、$i$ と $i'=i\mathbin{\mathrm{xor}}t$ について

$$
 z_{j+1}(i)=z_j(i)+z_j(i')+d z_{j-1}(i').
$$

右辺の先頭二つの和は $i'$ の出力にも使える。最後は $z_k$ と $z_k+d z_{k-1}$ を返す。この式を連続する二つの $t,2t$ に使うと、両方のビットが0の $i$ を起点に $i,i+t,i+2t,i+3t$ の四点だけで計算が閉じる。各点で二つの数が必要なので、8語を読み出せば途中の結果を配列へ戻す必要がない。1組の中で、先の二対は (0,1) と (2,3)、次の二対は (0,2) と (1,3) になる。

**位置ごとの読出しをまとめるときの制約。** $b$ 個の連続した遷移を一つのグループとし、開始時の二つの値を各位置でまとめて読む。各グループを、その外から情報を受け取らない独立な位置集合に分ける。最初の状態を形式的に独立な実数の変数とする。各位置の最後の値には、$b$ ビットの反転の全組合せで届く $2^b$ 個の現在値が含まれる。実際、各段の第1項と第2項からどちらを取るかで全通りに届き、全ての係数が正で打ち消しはない。各独立集合には最低 $2^b$ 点が要り、この大きさで足りる。従って一度に最大4点なら二遷移までで、$k-1$ 遷移には $\lceil(k-1)/2\rceil$ グループが必要である。ここでの制約はグループ間の値を配列に書き戻す方式に限る。メモリ転送一般や、必要な機械レジスタの個数の下限は主張しない。

| 方法 | 中心部分の加算 | 読む語 | 書く語 |
|---|---:|---:|---:|
| `axis` | $kN$ | $kN$ | $kN$ |
| `pair` | $kN-\lfloor k/2\rfloor N/4$ | $\lceil k/2\rceil N$ | $\lceil k/2\rceil N$ |
| `overlap` | $(3k+1)N/4$ | $(k+1)N$ | $(k+1)N/2$ |
| `ends` | $(3k+1)N/4$ | $(k-1)N$ | $(k+1)N/2$ |
| `fused` | $(3k+1)N/4$ | $\lceil(k-1)/2\rceil N$ | $\lceil(k-1)/2\rceil N$ |

$k\ge4$ が測定対象。`ends` は初めの $a+b$ と最後の補正をそれぞれ隣の遷移に含める。中間の遷移は片側だけを書き換える。`fused` はそれに加えて二つずつの遷移を一巡にし、残りが一つなら補正を含めて両側を書き換える。語数は中心の作業配列のソース上の参照。キャッシュ、スタック、分岐、添字処理、入出力の倍率や順番の処理は含めていない。

## 判定と再現

- 主判定は `fused` と `pair` の比較。副判定で `fused` と `overlap`、`ends` と `overlap`、`fused` と `ends` を比べる。前回の `pair` と `axis`、`overlap` の関係も確かめる。全方式を含む判定には密な整数積と倍精度 BLAS も含める。前回と今回の時間を直接割る比較はしない。
- 同じ行列、各1列と4列、4枚の右辺。各方式について全ての出力の一致を検査してから計時する。事前作成する手順の認識方法と保持量は共通で、今回は積の評価だけを測る。複製する基準は `pair`。順逆の組、独立参照窓、単一スレッド、速度比1.05と両系列の一致条件は[前回](2026-12-30-paritybench.md)と同じ。予定38条件、14,592件。
- [測定用コード](../tools/starbench/exchange.go)は `d21300c392306a041f3f4916a05a44c12c5dd153`、ビルド時に未記録の変更なし。実行ファイルの SHA-256 は `ce31b8d34fc6982c323565d217239a905472762d8c894144b25f987118e8da19`。2件の短い動作確認は測定に含めない。

```sh
mkdir -p build/exchange
go build -tags accelerate -o build/exchange273 ./tools/starbench
export GOMAXPROCS=1 VECLIB_MAXIMUM_THREADS=1
build/exchange273 -suite exchange -phase counts >build/exchange273-counts.csv
cmp build/exchange273-counts.csv results/exchangebench/counts.csv
python3 -B tools/starbench/exchange_report.py --counts
for seed in 27301 27302; do
  p=build/exchange273-product-$seed
  build/exchange273 -suite exchange -phase product -seed "$seed" \
    -health "$p-window.csv" >"$p.csv"
done
python3 -B tools/starbench/exchange_report.py --from-build --out build/exchange
```
