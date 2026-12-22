# 2026年12月23日　研究を再開する際のメモ

[全体の案内](../README.md) · [測定条件の事前記録](2026-12-23-residual.md) · [作業記録](../docs/LOG.md)

## ここまでに動くもの

- [一般の差分積](../docs/GENERAL.md)には、行・列の参照を木で選ぶ方式とその限界がある。[状態と一時的な変化](../docs/STATES.md)は各内積位置で同じ状態が何度も現れる場合を扱う。
- [縦と横の混合差分](../docs/CORNER.md)は、各行・各列の隣同士に同じ値がなくても有効な場合がある。[個数と位置の比較](../docs/CORNER_RESULTS.md)は整数積の全要素を検査した。実装は `corner`、時間の記録は `cmd/cornerbench`、計測時のソースは `754daa6`。
- [4ビットの積](../docs/TILE_RESULTS.md)では、同じ値の8ビット実装と複数のBLAS配置を比較した。[量子化してよい場合](../docs/BLOCKQUANT_RESULTS.md)には左辺の誤差と保存量を評価した。[短い区間](../docs/SHORT.md)と[辞書の順位](../docs/RANK.md)で採用した処理と以前の処理の両方を `benchcontrol` で比較できる。
- [ブログの計時表の確認と行間隔を変えた結果](../docs/STRIDE.md)は、PCとZeroのGPUを区別した。[QEMU](../docs/ARM_CHECK.md)は合成入力の検算に使った。今回の測定には実機もSDカードも不要である。

## 未実装の案　変化点が1個の組を出力順に書く

以下は次に調べる仮説である。性能の数値はまだない。最初の対照は `Prepare`、`PrepareSpans`、CollegeMsgについては `gaps` の直接計算。`gaps` で仮定した値が1という制約を外し、負の係数、重複した時刻、空の行や列も扱う。

0始まりの位置を使い、$E=D_m A D_k^\top$、$F=D_k B D_n^\top$、$H_{uv}=k-\max(u,v)$ とする。$E$ の行 $i$ と $F$ の列 $j$ に変化点が1個ずつで、位置と値が $(u_i,a_i)$、$(v_j,b_j)$ なら、

$$
Z_{ij}=a_i b_j\min(k-u_i,k-v_j),\qquad
C_{ij}=C_{i-1,j}+\sum_{t\le j}Z_{it}.
$$

変化点のないものは長さ0として扱える。これを出力順に計算すれば、列番号を使って散らしてから読み直す作業が減る可能性がある。変化点の多い組は従来の向きの選択を維持し、各組をちょうど1回だけ計算する。専用の試験データの判別ではなく、各行・各列にある変化点の数だけを使う。

もう一つの候補は、多数の行が共有する位置 $s$ と多数の列が共有する位置 $t$ を抜き出す方法。$e_s,e_t$ を単位ベクトルとして、$E=E'+x e_s^\top,\ F=F'+e_t y^\top$ と書くと

$$
EHF=E'HF'+x(e_s^\top HF)+(E'H e_t)y^\top.
$$

最初の外積は元の $F$ を使い、次の外積は $E'$ を使う。両位置が交わる項が1回分になる。例えば `odd` で先頭の位置を抜くと、先頭行と先頭列を除く部分は上の1個ずつの式を使える。外積のための記憶、追加の積和、前処理が上回る場合もある。

再開時には、準備中に両辺の値の積を保存しないこと、非ゼロ数が小さい場合に $k$ 要素の表を確保しないこと、これまでの小行列の総当たりと整数の範囲検査を通ることを確認する。速度は同一の往復内で比較し、準備済みの積と密な入力からの初回の両方を見る。

## 検査時の環境

`RACE=1 sh tools/check.sh`、`accelerate,benchcontrol` 付きのテストと静的検査、`purego,benchcontrol` 付きのテストを実施した。Go 1.27.5、Darwin ARM64。Accelerate付きテストには `-ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld'` を指定。`go generate ./lowbit` で生成物の差分はなかった。

Python側の全テストは `/opt/homebrew/bin/python3 -B -m unittest discover -s tools -p 'test_*.py'` で83件が通過した。確認した版は3.15.3。Command Line Toolsに同梱の3.9.6を先に選ぶと、以前の実機用ツールで使う `zip` の `strict` 引数や時刻の読み取りなどが非対応で全体の検査に失敗する。今回の3試験のCSV再集計は3.9.6でも保存結果と一致した。

作業用ブランチは `research/residual-products`。公開済みの `main` は `b52ba87` のままで、今回の追加分はローカルに記録した。次の試験は未着手。
