# 行の端だけ1バイトずつ処理する

[従来版](../product-skew/README.md)と同じ108入力、1,404積、2回の起動でそれぞれ98,592出力を比較した。計測版 `3dc8f60`。[個数を数える走査](../../internal/blockdot/near_arm.s)と[値と位置を書く走査](../../internal/blockdot/emit_near_arm.h)で、先端と末尾をそれぞれ最大3バイトずつ処理する。中央は整列した4バイトを一度に読む。どの箇所でも非ゼロの位置を末尾までの残り長で表し、次の係数までの距離を同じ式で判定する。

## 左の準備に要したゲスト命令数

条件を変えた4方式は `direct`、`near1`、`near2`、`wide-near`。左の配列長と準備時の割当量は全て不変。右の準備と積の全計測欄は13方式の1,404積で変更前と一致した。

| 系列 | 従来の語単位の条件 | 件数 | 改善 | 悪化 | 減少率の中央値 |
|---|---|---:|---:|---:|---:|
| 幅1,021〜1,024 | 満たさない | 180 | 180 | 0 | 71.33% |
| 同上 | 満たす | 12 | 0 | 12 | −0.023% |
| 短い幅と区切り付近 | 満たさない | 228 | 208 | 16 | 52.33% |
| 同上 | 満たす | 12 | 0 | 12 | −0.009% |

32行、幅1,024、各行195個の非ゼロの場合、`near1` の整列時の左の準備は277,470から277,534、1 Bずらした場合は973,917から278,897になった。幅1,021〜1,024と4通りの先頭のずれを組み合わせた16通りの最大/最小比は3.51から1.0063に減った。4バイトを揃えたこと自体のサイクル差は測定していない。ここで大きかった差は、条件に応じて選ぶコードが違っていたことに由来する。

[生の計測](unified.csv)・[一覧](summary.csv)・[使用回数](reuse.csv)・[準備の前後](preparation.csv)。

## 再現

[環境](../../tools/armprobe/README.md)を準備し、旧版 `7bcd8c8` と新版 `3dc8f60` で最初の行を実行する。旧版のファイル名は `product-skew` とする。照合と集計は記録を収めた版で行う。

```sh
python3 -B tools/armprobe/product.py --align > build/product-skew-ends.csv
cmp build/product-skew-ends.csv results/product-skew-ends/unified.csv
python3 -B tools/armprobe/product_report.py --align --verify-inputs --check
python3 -B tools/armprobe/product_report.py --align --dir results/product-skew-ends --verify-inputs --check
python3 -B tools/armprobe/align_delta.py --check
```
