# 出力位置と表の先読みを切り分ける

[512枠の命令数](../results/row-order/pairs512/README.md)で、同じ長さの行をまとめる `half` が、元の行順で計算する `serial` よりも少ない命令で済む例があった。行をまとめれば計算がそろう一方、結果を書き戻す位置はとびとびになる。表を読み出して足すまでに挟む命令も違う。両者を分けて調べる。[位置の反例と最大化](../docs/PAIRS512_REVIEW.md)・[4項と3項のスケジュール](../docs/FOUR512.md)・[順次走査の先読み](../docs/AHEAD512.md)を踏まえ、初代Zeroで `ribbon` の計時中、`thread` と `pairs512` の実時間を見る前にこの比較を決めた。

## 制御する量

二値128列に符号付き8ビット4列を掛け、各行16 Bを出力する。左・右・辞書・答えは `pairs512` の14件から作る。UCIは tic, mushroom, nursery, connect, chess、MNISTは0,1,2,4,6、人工入力は4093行の alternating-piece1, held-few, held-cloud, held-iid。これは短い行、長い行、混在を含めた部分集合で、以前の公開14件とは異なる。各々で左と答えの行を同じように置換し、42件を比較する。順序変更の探索は統制用の入力生成に限る。

- 256行ずつ、追加の組を全て使った後の各行の項数を長さとする。タイルをまたがず、同じ長さの内部の順は変えない。
- `original` はそのまま。`near` は長さの昇順。`far` は連続する偶数行・奇数行が長さ順で何行離れるかの合計を最大化する。最後に1行余る場合、その行の距離は含めない。書き込み先の先頭は32 B整列。距離最大と時間最大は別の主張。
- `half top rotate3 join8` は長さごとに計算する。3順で実行する項とその順、グループの数、積の命令数、右表の読み書き量、左のサイズを照合する。変わるのは結果を戻す位置。`join8` は行を束ねる判断が位置に依存しないことも確かめる。`serial ahead` は常に順番に書く代わりに、入力の項の順序が変わる。`four oldtop rotate4 rotate-old3` は追加前の辞書なので、長さのグループ内まで同じとは限らない。`bridge` は並ぶ行どうしの関係で圧縮率も変わり得る。`dense word4 sized` を対照に残す。

## 先読みと判定

`serial ahead` は同じ16ビットの位置列を使い、`ahead` は表から得た値を足す前に次の位置を半語で読む。走査は `1+2Z+2[last>0]` 命令増、Zは空行数。`rotate4 rotate-old3 rotate3` はそれぞれ `four oldtop top` のバイト列をそのまま使い、表を読んでから足すまでの並べ方を変える。長いグループ（4項版なら4項以上、3項版なら3項以上）ごとに5命令増。いずれも関数選択などの固定費は別に記録する。圧縮準備の実装は同じにする。

主な比較は `ahead/serial half/serial half/ahead rotate4/four rotate-old3/oldtop rotate3/top top/oldtop top/half join8/top half/bridge ahead/bridge half/sized half/word4 half/dense`。準備1回と積1、2、4、…、128回は `ahead/serial half/serial half/ahead rotate4/four rotate-old3/oldtop rotate3/top top/half join8/top half/bridge ahead/bridge half/sized half/word4`。ホストと転送を含めない。

順序間は同じ入力の `near` に対する `far` と `original` の積の所要時間比、データキャッシュミス数差、依存停止数差を両系列で記録する。`half` と `serial` の時間比の比も示す。別フレーム間の比較なので同一バッチ内の対の勝敗と混ぜない。両系列で同じ方向に1.05倍を超える件数を目安として併記し、個別のキャッシュ動作の因果までは断定しない。実機は[従来のクロック・順序基準](2026-12-27-zero-extensions.md)で、同一入力内では5%の幅、4巡、正逆と2種類の時計を確認する。QEMUは正逆の答え・計数と計測用イメージの復旧に使う。
