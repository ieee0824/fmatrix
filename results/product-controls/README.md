# 対照も全行まとめた場合の17方式

[混合行のループ](../product-stream/README.md)に続き、従来の密な積、CSR、右表のあるCSR、隣接組、列の並べ替えも表の分割が不要なときに1回のARM呼び出しで全行を処理した。対照の内積は1行版と同じ命令列。左の格納方式・準備と、右表の作り方を変えずに比べた。

測定版 `0187ebd`、各起動107入力、1,819積、3,780,885出力。実行順と仮想クロックを変えた2回で一致。対照9方式の963積中916積で命令数が減り、幅1の `direct` だけ47増えた。残り46積は同じ。混合可能な8方式の856積は[前版](../product-stream/README.md)と命令数、論理読書き量、分岐が同じ。

## 右を毎回入れ替える場合の測定後の下限

左の準備を $L$、右の準備から書戻しまでを $F$、使用回数を $r$ として $L+rF$ を比較した。左を準備済みの場合は $F$ だけを比較した。全形式に同じ意味の整数行列を渡した。単位はゲストの動的命令数。

| 方式群 | 初回 | 10回 | 100回 | 準備済み |
|---|---:|---:|---:|---:|
| 全17の最小値が密、CSR、表付きCSRの最小値を下回る入力数 | 25 | 68 | 74 | 83 |
| 同じく固定9方式の最小値を下回る入力数 | 22 | 63 | 60 | 69 |
| 同じく例外なし13方式の最小値を下回る入力数 | 0 | 1 | 13 | 49 |

107入力を等重みとした。12入力は同じ左で出力の列数を変更する試験。独立した分布からの標本とは見なさない。左準備済みで固定9方式の最小値を5%以上下回るものが55件、例外なし13方式を5%以上下回るものは17件。**方式群を測定後に比較した値**なので、自動選択の性能や、どの入力にも同じ1方式を使った場合の値は別になる。

| 入力 | 密 | CSR | 表付きCSR | 固定9の最小 | 例外付き4の最小 | 17方式の最小 |
|---|---:|---:|---:|---:|---:|---:|
| noise-032-001 | 227,658 | 20,194 | 20,696 | 15,068 | 14,749 | shared-patch |
| noise-224-001 | 227,658 | 127,714 | 103,640 | 73,890 | 57,940 | local-patch と同 Bytes |
| mnist-4-slice | 1,365,342 | 680,686 | 531,674 | 414,568 | 485,972 | near1 |

`noise-224-001` では準備込みの最小方式は1回で密、2〜7回で `local-bytes`、8〜33回で `local-ops`、34回以降で `local-patch-bytes`。一方、`noise-032-001` で例外付きが最小になるのは4,805回以降。`mnist-4-slice` では11回以降 `near1` が最小だった。L1での転送費や実時間を測った数字ではない。

## 再現

[準備](../../tools/armprobe/README.md)の後、各計測版のツリーで最初の行を実行する。`9c75bdf` は `product-stream`、`0187ebd` は `product-controls` と照合する。残りは集計版で行う。

```sh
python3 -B tools/armprobe/product.py --patch > build/product-controls.csv
cmp build/product-controls.csv results/product-controls/unified.csv
python3 -B tools/armprobe/product_report.py --patch --dir results/product-stream --verify-inputs --check
python3 -B tools/armprobe/product_report.py --patch --dir results/product-controls --verify-inputs --check
python3 -B tools/armprobe/stream_delta.py --check
```

[生のトレース](unified.csv)・[一覧](summary.csv)・[使用回数ごとの最小値](reuse.csv)・[前後の3版の比較](traversal.csv)
