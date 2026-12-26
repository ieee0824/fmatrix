# 使う位置だけ書くと、容量と時間がどう変わるか

[仕組みと命令数の境界](../../docs/EIGHT_SHAPES.md) · [計画](../../experiments/2026-12-26-divergent.md) · [全48入力のマスクと必要量](../row-order/groups/quota/circle/bands/fragments/intervals/shapes/plans.csv) · [前の区間方式](../chain-row-intervals-native/README.md)

128列から各行16位置を選んで、符号付き8ビットの右4列を足す。選び方は固定し、右を変えるたびに8ペアの和の表を作り直す。手元のApple M2、Go 1.27.5、1スレッド。積全体は表の準備と全ての32ビット出力を含む。左の変換は別に測定した。

## どこが減ったか

一様乱数257行では必須の和が1,269件。幅4の区間の中で最初は必ず使い、残る3か所のうちどれを使うかで8通りにまとめる。8通りの件数は順に107、37、44、52、43、45、53、116。全497区間のうち、4個とも必要なのは116区間だけだった。

| 方式 | 左 B | 右の作業 B | 計 B | 実際に書く和 | M2での `shape4` の倍率、2回 |
|---|---:|---:|---:|---:|---:|
| 整列幅4 `part4` | 4,203 | 17,888 | 22,091 | 2,236 | 0.995 / 0.994 |
| 自由始点 `free4` | 4,079 | 15,904 | 19,983 | 1,988 | 0.930 / 0.935 |
| 長さも可変 `short4` | 4,079 | 11,552 | 15,631 | 1,988 | 1.267 / 1.264 |
| 空きなしの区間 `exact4` | 4,329 | 10,176 | 14,505 | 2,488 | 1.453 / 1.457 |
| 8形 `shape4` | 4,095 | 10,152 | 14,247 | 1,269 | 1 |

比較相手の時間を `shape4` の時間で割った値。[個別結果](paired.csv)では `free4` より遅く、`exact4` より速い。保持量は `part4` 比35.5%、`free4` 比28.7%減った。48入力で合計の容量を比べると、`shape4` がそれぞれの区間方式より小さいのは各47件。例外の `forced-65521` は必要な場所が全て埋まり、件数管理のため `free4` より48 B多い。

## 実行時間

[既存15入力](repeated.csv)と[小さい24入力](../chain-row-shape-grid-native/repeated.csv)を分ける。比は各入力の倍率の中央値。判定は両回で採用条件を満たした高速、低速、残りは保留の順。小さい入力は63、127、191、319、511、767行を各4種類。

| 比較相手 | 15入力の中央値 | 判定 | 24入力の中央値 | 判定 |
|---|---:|---:|---:|---:|
| 密形式 `dense` | 2.418 / 2.416 | 15 / 0 / 0 | 1.483 / 1.478 | 21 / 1 / 2 |
| 直接16位置 | 2.751 / 2.751 | 15 / 0 / 0 | 1.652 / 1.646 | 22 / 2 / 0 |
| 6ペアと4位置 | 1.227 / 1.229 | 15 / 0 / 0 | 1.514 / 1.517 | 23 / 0 / 1 |
| `part4` | 1.003 / 1.004 | 0 / 0 / 15 | 1.018 / 1.016 | 2 / 0 / 22 |
| `free4` | 1.001 / 0.998 | 0 / 1 / 14 | 0.982 / 0.978 | 0 / 2 / 22 |
| `short4` | 1.017 / 1.016 | 6 / 0 / 9 | 1.246 / 1.244 | 23 / 0 / 1 |
| `exact4` | 1.071 / 1.070 | 8 / 0 / 7 | 1.363 / 1.360 | 24 / 0 / 0 |

[左の変換](../chain-row-shape-pack-native/repeated.csv)には費用がある。`free4` に対して0.878 / 0.889倍で14件で低速。`exact4` に対して0.899 / 0.892倍で12件で低速。左を繰り返し使えるか、容量の節約に価値があるかで選択が変わる。密形式はこのプロジェクト内の比較カーネルで、ライブラリ全般の代表ではない。

## ARM1176のゲストでの差

[19入力の実行](../row-order/groups/quota/circle/bands/fragments/intervals/shapes/armv6.csv) · [24入力の実行](../row-order/groups/quota/circle/bands/fragments/intervals/shapes/small/armv6.csv) · [19入力の再生](../row-order/groups/quota/circle/bands/fragments/intervals/shapes/summary.csv) · [24入力の再生](../row-order/groups/quota/circle/bands/fragments/intervals/shapes/small/summary.csv)

全43入力で `shape4` は `free4` および `part4` より積の命令数、書込みバイト数、ランダム置換時の読出しミス中央値が小さい。ただし全8方式で命令数最少なのは19入力で8件、小さい24入力で7件。直接16位置は各6件と13件、6ペアと4位置は各5件と4件だった。

一様257行で `shape4` は24,585命令、書込み15,703 B、読出しミス中央値519。`free4` は31,100命令、21,671 B、813。直接16位置なら18,319命令、4,184 B、155。ミスの値は[アドレス列を使った再生](../row-order/groups/quota/locality/README.md)のうちランダム置換の1,024条件を使った。QEMUでの正逆一致と容量、命令数の効果は、実機での速度を保証しない。

## 再現方法

[同一の実行ファイル](program.sha256)、[負荷の判定と測定手順](../chain-row-quota-native/README.md)。モードは `row-shapes`、`row-shape-grid`、`row-shape-pack`。CPUのコアと周波数は固定していない。2回の結果を両方保存した。以前に調べた入力での探索結果である。

```sh
python3 -B tools/row_shapes.py --check
python3 -B tools/row_divergent_audit.py --check
python3 -B tools/row_cache_policy.py --fragments --shapes --offline --check
python3 -B tools/row_cache_policy.py --small --shapes --offline --check
python3 -B tools/row_shape_limits.py --offline --check
```

QEMUで測定し直すには `--offline` を外す。追加8入力は既存の43入力と分け、命令数の境界の確認に使った。
