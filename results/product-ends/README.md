# 右端と先頭のずれだけをバイトで処理する

[実験条件](../../experiments/2026-12-24-unaligned.md)。測定版 `39eaef3`。最初の[Goで行範囲を調べた版](../product/README.md)、[整列済みの行だけ1語で調べた版](../product-scan/README.md)と同じ87入力を、実行順と仮想時計を変えて再測定した。各1,131積の全2,824,705要素を検算。3つの版で、積の命令、論理メモリ参照、仮想キャッシュ、条件分岐の記録は全件で同じ。左の配列の長さ、準備中の確保量も同じ。その他の11方式は準備の命令数も変わらず、準備中のキャッシュ計数にはビルド間の差があった。

## ARMの読み方

各行の各区間で先頭が4バイト境界にある場合は1語をロードする。ずれている場合は連続する4個を個別にロードしてレジスタで1語にする。最後に1〜3個だけ残る場合は、その個数に応じて条件付きで必要なバイトだけを読む。データや作業領域に余分な番兵を要求しない。[実装](../../internal/blockdot/slice4_arm.s)の `LAST` の2回目の読出しが `GE`、3回目が `GT` の条件で実際に生成されたことを逆アセンブルで確認した。

| 比較 | 入力数 | `local-ops` の準備命令の減少率中央値 | `local-bytes` 同左 |
|---|---:|---:|---:|
| 最初のGo版から | 87 | 68.82% | 68.74% |
| 整列のみの版から、幅が4の倍数以外 | 29 | 56.72% | 53.91% |
| 整列のみの版から、幅が4の倍数 | 58 | −0.056% | −0.055% |

どちらの目的でもGo版より命令が少ないのは86/87件。唯一の増加は幅1の `edge-01` で、`local-ops` が4,437から4,465命令。幅1,021の `scattered-361` は3,455,621から1,323,084命令。幅131,071は9,961,844から3,683,497命令。幅が4の倍数の58件では整列のみの版より全件で増えたが、最大の増加は0.52%未満。実機の速度を推定する値ではない。

再現は[環境の準備](../../tools/armprobe/README.md)後、測定版で最初の2行、現行版で後の2行を実行する。

```sh
python3 -B tools/armprobe/product.py > build/product-ends.csv
cmp build/product-ends.csv results/product-ends/unified.csv
python3 -B tools/armprobe/product_report.py --dir results/product-ends --verify-inputs --check
python3 -B tools/armprobe/product_delta.py --check
```

[3版の左の準備](preparation.csv)・[集計](summary.csv)・[使用回数の切替点](reuse.csv)・[検査](../../tools/test_product.py)
