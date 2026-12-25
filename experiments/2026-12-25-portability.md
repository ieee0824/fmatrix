# ARMv6の命令が減る向きとM2の実行時間が減る向き

12月25日。共通・走査・区画間の合算の3実験では既にM2の時間を確認した。残る9実験はM2で出力と容量の事前検査まで、QEMUでは一部の計数が進行中。以下は新しい時間を見てから都合のよい対照・方向を選ばないための追加の比較。アーキテクチャが異なるため、ARM1176実機の時間を予測する試験にはならない。

## 何を比べるか

1. [共通手順](../docs/CONTEST_RUN.md)の12実験ごとに、表の全ての組を全入力で比べる。各組は候補、対照の順。非零位置と値を同じにしたまま表現だけを変える比較である。共通の3実験は計時済みとして分ける。区画間の合算の再検査はこの表に追加しない。
2. 寸法、左右の入力、正解が一致したものだけを比較する。実験内で同じ問題が二度出る対角行列 bcsstm11 は二値を残し、符号を除く。幅・符号の境界例、対称な入力の転置、方式の適用外で同じCSRへ戻った入力は除外しない。組ごとの集計を保ち、重なる入力や同じデータ源の変換を独立と仮定して合算しない。
3. QEMUは左の準備を済ませてから1積を計算するゲスト命令数。対照÷候補が1.05以上なら候補優勢、逆の比が1.05以上なら対照優勢、どちらでもなければ僅差。同数も僅差とする。整数で境界を判定する。閾値は両方向とも同じ倍率とする。
4. M2では同じ実験の同じ順逆組に限って時間を比較し、[負荷条件付きの判定](../tools/contest_budget.py)を両方向で行う。全組・合格組とも比の中央値が1.05以上、4巡とも1超、合格組が計12以上で4巡全てにあること。逆向きも元の組から計算する。24個の比の中央値の逆数が、それぞれの比を反転して取った中央値と一致するとは限らない。
5. 組ごとにゲストで差のあった入力を分母とし、M2で同方向、反対方向、十分な標本があるが方向が定まらない、標本不足の4通りを全て残す。ゲストで僅差だった場合も、M2で方向が定まった数と不足の数を出す。M2の結果が悪い入力や負荷の高い入力を落とさない。
6. 比較するのは各CPU内の方向であり、命令数とマイクロ秒を割ることはない。方式名が同じでも積の実装、右辺の準備、作業記憶が異なり得る。左と作業領域の合計を両環境で記録する。同じバイト数でもメモリアクセスの順や命令列の一致は保証されない。

| 実験 | 比べる32組 |
|---|---|
| contest | `right-paired-8` と `csr`、`right-paired-8` と `dense`、`palette` と `csr`、`gather-paired` と `csr`、`partial` と `gather-paired`、`refpack` と `gather-paired`、`spacing-min` と `spacing-control`、`route-compact` と `csr` |
| scans | `scan-both` と `gather-paired` |
| rebase | `route-rebase` と `route-compact` |
| raw | `modal-min` と `modal-direct`、`flex-run` と `flex-four` |
| joint | `joint-exact` と `modal-min`、`joint-exact` と `flex-run` |
| scale | `scale-gpr` と `scale-lut`、`scale-lut` と `scale-pos`、`scale-pos` と `ones-or-csr` |
| cut | `cut-dp256` と `cut-256`、`cut-sorted` と `cut-dp256` |
| share | `share-256` と `cut-dp256`、`share-traffic` と `share-256`、`share-ordered-traffic` と `share-traffic` |
| price | `share-choice` と `share-a32`、`share-a32` と `share-traffic` |
| offers | `row-choice` と `prune-choice`、`cap-near` と `row-choice` |
| bag | `bag-sorted` と `bag-sequence`、`bag-runs` と `bag-sorted` |
| mixbag | `mix-split` と `mix-steps`、`mix-split` と `bag-runs`、`mix-bytes` と `mix-split`、`mix-split` と `dense` |
