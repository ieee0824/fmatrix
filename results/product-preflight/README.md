# 選択に使う17方式の準備費を更新する

[アドレスによる経路の違いを縮めた改訂](../product-skew-ends/README.md)を[元の107入力](../product-controls/README.md)で測定し直した。計測版 `3dc8f60`。1回ごとに1,819積、3,780,885出力を確認し、順序を変えた別起動と一致した。

右の準備から積までの命令数、条件分岐と論理読書き量は従来版と同じ。4方式の圧縮準備428件では110件減、316件増、2件同じ。最大89.48%減から3.19%増。4方式別の変化率の中央値はいずれも約0.03%増。整列した入力が多い場合には端を検査する追加費が生じる。

左を準備して1回だけ使う場合、最小方式は密76件、`local-ops` 14件、`local-bytes` 8件、CSRと `near1` が各3件、`direct` 2件、`indexed` 1件に変わった。これは準備と積を実測してから判定した結果。以降、この107入力を事前選択の開発用に使う。

[全計測](unified.csv)・[一覧](summary.csv)・[整数の使用回数ごとの最小値](reuse.csv)・[左の準備の比較](preparation.csv)。[環境](../../tools/armprobe/README.md)を整えて計測版で最初の行を実行し、記録を収めた版で照合する。

```sh
python3 -B tools/armprobe/product.py --patch > build/product-preflight.csv
cmp build/product-preflight.csv results/product-preflight/unified.csv
python3 -B tools/armprobe/product_report.py --patch --dir results/product-preflight --verify-inputs --check
python3 -B tools/armprobe/align_delta.py --patch --check
```
