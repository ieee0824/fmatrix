# 辞書が8〜16 KiBになる区間を埋める

[元の大きさで試した公開入力](../results/row-order/varied/README.md)では12 KiBを超える16件で `top2` の読出しミスが全条件で減った。小さい側の最大は5,784 B、大きい側の最小は14,336 Bで、中間を調べていない。12 KiBを超えるかで決める規則を主対象のままにして、この間とその両側に入力を追加する。

* MNIST・Fashion-MNIST・Kuzushiji-MNIST の先頭を0とする第3区画（画像を行優先で読んだ位置384〜511）を使う。各1万枚の元の並びを保ち、各画像の区画内の先頭48、56、…、128列を残して後ろを0で埋める。3×11件。選んだ後で幅や行数による絞り込みはしない。元の実験と128列の左は重複する。幅違いの結果を独立な試行とみなさない。
* 追加で[9表の人工入力](../results/row-order/gap/README.md)の作り方を固定4〜9表にする。各4,096行。表の先頭に人気を集中させる `clash`、後半の表で逆の端に置く `inverse`、一様な `uniform` の各6件。初めの257行で組分けを固定し、最後の1組を外して31行を補正する。残る表は各2 KiB。境界ちょうどの表も含める。
* 全て二値の $M$ 行128列と全域INT8の128行4列。出力全体をINT32で確認する。主な対照は左を1組1バイトのまま使う `profit`。積の走査や保持量は変えず、項の並びを変える。ほかに `wide`、直接または疎行列、固定長の従来法も含める。

`gt8 gt10 gt12 gt14 gt16` は、作業域中の表間の隙間を含み、一時表と外した表を除いた範囲が指定したKiBを厳密に超えた場合だけ `top2` を選ぶ。主比較は `top2/profit` と `gt12/profit`。他の閾値は感度の確認であり、後からよいものを選んでも新しい入力で確かめるまで推奨値としない。`copy2` は `top2` の重複対照。

```text
top2/profit top2/rank rank/profit raw2/profit
cycle/profit top1/rank top3/rank top4/rank
gt8/profit gt10/profit gt12/profit gt14/profit
gt16/profit gt12/top2 gt12/gt8 gt12/gt10
gt12/gt14 gt12/gt16 copy2/top2 top2/raw2
top2/cycle top2/keep profit/keep top2/wide
profit/wide keep/wide top2/word top2/track
top2/word-rot top2/direct-or-csr wide/word-rot wide/direct-or-csr
```

ARMv6の命令と積を51件×20方式、順逆で各1,020個調べる。置換方式と開始位置を変えた全アクセスの再生は `profit rank top2 raw2 cycle wide` を対象にする。実機は[前回](2026-12-29-zero-varied.md)と同じ除外・継続規則を使う。準備と積を別に計り、USB転送時間は除く。主眼は実行時間で、ミス数の変化は原因を絞るためのモデルとして使う。
