# 表数を固定せず、全公開区画を同じ手順で調べる

[9表の場合](2026-12-29-zero-shade.md)は、追加の2データセットで1万行のまま該当するものが14区画中1件だった。ここでは行数や表数で絞らず、[既存の14区画](../results/row-order/corpus128/README.md)と [Fashion-MNIST と Kuzushiji-MNIST](2026-12-29-zero-shade-inputs.md) の全14区画を使う。元の順のまま、後者は全て1万行。画像3種類の各7区画は、同じデータの異なる位置である。UCIの7件と合わせ計28件、いずれも左が二値の128列、右が全域INT8の4列で、INT32の全行を照合する。

## 評価対象

`profit` は左の128列を16番から順に区切り、各組が256種類以内に収まるところまで広げる。ゼロを含む表があれば高々1枚を外し、残る各組を1バイトで符号化する。外す表の寄与は他の表に追加した項と、行ごとの補正に分ける。各組1バイトのまま、元の項の置き方だけを変更する。`rank`、`top1`〜`top4`、`raw2`、`cycle`、`rank-cycle`、`twice` は前回と同じ。全表に先立って一時表を置き、ここでは9表のときにも1行12バイトの2基点表現には変換しない。

主比較は `top2/profit`。頻度の並べ替えのみを行う `rank` との比較を併記する。仮説は、作業域の中で通常の表が占める範囲が大きい場合に競合を減らしやすいこと。ほとんどの表が小さい場合、準備の追加費用が支配的になると考える。

`limit3` と `limit4` はこの範囲がそれぞれ12 KiB、16 KiBを**超えたときだけ** `top2` を用いる。それ以外は `profit` のまま。範囲は表間の隙間を含め、一時表と外した表は除く。各集合の占有数や実際の参照を予測する上限式とは別の、安い選択規則である。積の命令・読書き量、保持する左と積の作業域が、各入力で上の全配置方式間で変わらないことを確認する。

`keep` はどの表も外さない。`word` および `wide` は先に分類して直接に元の表全部を読む。予備検証では既存の `wide-dag` の準備が未対応の表数で停止した。この方式は3枚または5〜10枚だけを受け付ける。全28件に対応する `wide` を共通の対照にする。先に8件の順逆の積を照合し、全体のカウンターと実機時間を計測する前に比較を決めた。

```text
top2/rank top2/profit rank/profit raw2/profit
cycle/profit rank-cycle/rank top1/rank top3/rank
top4/rank twice/top2 copy2/top2 limit3/top2
limit4/top2 limit3/profit limit4/profit limit3/limit4
top2/raw2 top2/cycle top2/top1 top2/top3
top2/top4 top2/keep profit/keep top2/wide
profit/wide keep/wide top2/word top2/track
top2/word-rot top2/direct-or-csr wide/word-rot wide/direct-or-csr
```

## 測定

28件×19方式を順逆各532件、実機用イメージもQEMUで532件の積を確認する。全アクセスの再生は `profit rank top2 raw2 cycle wide` の6方式で、書込み時の扱い・置換規則と開始位置を変える。実機では[共通手順](2026-12-28-zero-stage23.md)を使う。USB転送を除き、準備と積を別に計測する。順逆2対ずつ4巡を1系列とし、2系列の準備か積のいずれかで印付きが15%以上ならさらに2系列を記録する。時間とサイクルの双方で5%以上の差が全系列でそろうことを必要とする。準備と積1〜128回の総時間は別測定を用いた試算。`copy2` は `top2` の重複対照。
