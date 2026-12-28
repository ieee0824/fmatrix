# 使い終わった項の場所に、新しい和を置く

[同じ列の組をさらに探す](2026-12-28-zero-pairs512.md)と、8ビットの番号では足りなくなる。右表の初期値1個と通常の項255個の各8 Bを合わせて2 KiB。その後に最大256個を足せば4 KiBになる。今回の問いは、左を展開せず、右表2 KiBのまま和の種類を増やせるか、そのために増える仕事を取り戻せるか。初代Zeroは `ribbon` を計時中で、`thread pairs512 gate position compact512` は実機で未計測。手元の同じ42入力での継続的な研究である。

## 左に合う上書き指示だけを保存する

左は0か1の128列。列ごとの多数派を初期値に反映し、そこから異なる列だけを加える。右は符号付き8ビットの4列、出力は32ビット整数。辞書の通常の和は最大127個。追加の和は通常の番号を二つ読む。追加した和を別の和の子としては使わない。

左での使用数を先に数え、1個ずつ追加した場合に残る通常の項の数と、追加した個数の和が255以下なら続ける。使用数が0になった最小番号へ書き、最初に収まらなくなった所で止める。[固定した指示列](../results/row-order/reclaim/programs.csv)は42件で1,211個、参照が122,075項減る。うち追加のない15件を対照に残す。順序を変更する[別案](../docs/RECLAIM_ORDER.md)と、途中で行を出力する案は含めない。

使用数を数えた左と異なるデータを与えた場合、上書きは危険になり得る。受信側は旧の組と指示の構造、旧番号の台となる列の重複、出力番号の再利用、各32行で両入力を消費した直後に書込先が空かを検査する。空振りでも検査する。検査に失敗したら左を返さない。[移植時の反例](../docs/RECLAIM_REVIEW.md)・[マスクの検査](../docs/RECLAIM_MASKS.md)・[上限254個](../docs/RECLAIM_HOST.md)。

## 比較を固定する

1. `four old3 oldtop old4top` の旧辞書に対し、`reuse4 reuse3 top3 top4` では同じ指示列で上書きしてから積を実行する。全て表は2 KiB以内で、左の行をいったん16ビットの番号で保持し、各256行内で長さごとに並べる。`four reuse4` は1語に最大4項、`old3 reuse3` は3項。`top` を名に含む4方式は1・2項の行に出力位置を埋め込む。3項行の位置の扱いが4項版と3項版では違う。[4項読みと短い行の費用](../docs/RECLAIM_TABLE.md)。
2. `pack-old pack-reuse` は `four reuse4` と同じ積、同じ完成データを、最終配列と[256行分の作業領域](../docs/FOUR512_FAST.md)で作る。`pack-old` は上書きなし、`pack-reuse` は上書きあり。左の確保量と完成サイズを区別する。
3. `dense index word4 sized bridge` と、全追加対を使って最大4 KiBの表を持つ `triple half`、`fast-half fast-top` を測る。`half` と `fast-half` は同じ16ビット列。`fast-top` は最大9ビットを3項ずつ。全方式で初めから同じ左、右、答え、補助領域を使い、左・右や答えの変更を検査する。右表は毎回初めから作り、上書き指示のxとyはzへ書く前に両方読む。
4. 左の先頭は和の合計個数2 B、反転する列の印16 B、通常の対各2 B、上書きする対各3 Bと4 B整列。通常の対が127個に満たない場合は上書き不可。最終項数は準備時の確保ヒントで、実測では正しい値を使う。ARM側の自己検査とGoテストでは不足・過大の双方も試す。各積の計数は表の通常部分と上書き、走査、分岐の固定分を別に検算する。

主要対比は `reuse4/four reuse3/old3 top3/oldtop top4/old4top old3/four reuse3/reuse4 old4top/four top4/reuse4 oldtop/old4top top3/top4 pack-old/four pack-reuse/reuse4 pack-reuse/pack-old pack-reuse/bridge pack-reuse/sized pack-reuse/index pack-reuse/word4 pack-reuse/fast-half top4/fast-top top3/triple reuse4/half pack-reuse/dense`。全42件、公開14件、追加あり27件と追加なし15件を分ける。右表の上書き前後で3項と4項の差がどう変わるかを含めて記録する。

準備1回と積1、2、4、…、128回も `reuse4/four top4/old4top top4/reuse4 top3/top4 pack-old/four pack-reuse/reuse4 pack-reuse/pack-old pack-reuse/bridge pack-reuse/sized pack-reuse/index pack-reuse/word4 pack-reuse/fast-half top4/fast-top top3/triple` で比較する。追加した部分のホスト探索時間は未計測で、ここには加えない。USB転送を除く。実機の手順は[従来のクロックと順序の基準](2026-12-27-zero-extensions.md)で、2系列、正逆各2対を4巡、5%幅と時計・各巡・正逆の整合を満たす場合のみ勝敗を付ける。QEMUでは正逆の出力、命令数、確保量、右表アクセス、RAMへの転送経路と復旧を別に照合する。
