# 和を残す件数と書き込む件数を比較する

[分割の下限と実装](../../docs/INTERVAL_FRONTIER.md) · [比較計画](../../experiments/2026-12-26-divergent.md) · [4回の全判定](four.csv) · [小さい24入力](../chain-row-interval-grid-native/paired.csv) · [左の変換](../chain-row-interval-pack-native/paired.csv) · [48入力の保持量](../row-order/groups/quota/circle/bands/fragments/intervals/plans.csv)

128列の二値行列で各行は異なる16位置を選ぶ。右は符号付き8ビットの4列。比較する区間方式は同じ8ペアを表から読み、正確な32ビット出力を全行作る。積の時間には右が変わるたびの表生成を含めた。左の変換費は別に測定。CPUは Apple M2、1スレッド、Go 1.27.5。対照の `dense` は同じリポジトリの密形式、`direct16` は16位置から右を直接読む方式、`local6` は6ペアと4位置を使う方式。

## 15入力

元の整列幅4を新方式の時間で割り、入力間の中央値を取った。1を超えると新方式の時間が短い。比には全入力を含め、判定に必要な標本数は別に検査した。4回判定は速い、遅い、保留の順。

| 方式 | 1回目 | 2回目 | 3回目 | 4回目 | 4回判定 | 追加2回だけの判定 |
|---|---:|---:|---:|---:|---:|---:|
| 自由始点 `free4` | 1.002 | 1.006 | 1.003 | 1.004 | 0 / 0 / 15 | 1 / 0 / 14 |
| 区間数優先 `short4` | 0.977 | 0.983 | 0.982 | 0.988 | 0 / 1 / 14 | 0 / 4 / 11 |
| 保持量優先 `exact4` | 0.931 | 0.933 | 0.938 | 0.940 | 0 / 2 / 13 | 0 / 7 / 8 |

[集計](four-summary.csv)では、`free4` の `dense` 比の中央値は2.409〜2.428倍。`part4` は2.407〜2.415倍で、両者の差は小さい。1〜2回目は短い独立検算が重なった可能性があり、順に5,040バッチ中623、854に負荷の印が付いた。比較を見る前に追加2回を決めて記録。3〜4回目の該当数は322、220。最初の組を捨てず、両方の組を区別した。例えば `free4` 対 `part4` では各回の判定に足る入力が8、8、14、15件だった。

### 一様257行で起きたこと

| 方式 | 左 B | 右作業 B | 合計 B | 記述子 | 実際に書く和 | `part4` 比4回の範囲 |
|---|---:|---:|---:|---:|---:|---:|
| `part4` | 4,203 | 17,888 | 22,091 | 559 | 2,236 | 1 |
| `free4` | 4,079 | 15,904 | 19,983 | 497 | 1,988 | 1.046〜1.064 |
| `short4` | 4,079 | 11,552 | 15,631 | 497 | 1,988 | 0.770〜0.785 |
| `exact4` | 4,329 | 10,176 | 14,505 | 622 | 2,488 | 0.671〜0.682 |

必須の和は1,269件。`exact4` は空きで区間を切るので、固定で4件書いて有効長だけ進めるループでは1,219件の余分な書込みがある。`free4` と `short4` は書込み件数こそ同じでも、後者には長さの抽出、次の書込先の計算、重複書込みがある。各要因の時間は分離していない。

## 小さい24入力と変換費

[小さい入力](../chain-row-interval-grid-native/repeated.csv)は63、127、191、319、511、767行に各4種類。最初の15入力とは別の試験だが、いずれも以前の研究で使用した行列。左の変換は[15入力の4方式](../chain-row-interval-pack-native/repeated.csv)で実行。変換にも元の整列幅4を対照とした。

| 方式 | 積の中央値2回 | 速い / 遅い / 保留 | 変換の中央値2回 | 速い / 遅い / 保留 |
|---|---:|---:|---:|---:|
| `free4` | 1.038 / 1.039 | 4 / 0 / 20 | 1.149 / 1.146 | 5 / 1 / 9 |
| `short4` | 0.809 / 0.807 | 0 / 21 / 3 | 1.086 / 1.095 | 6 / 1 / 8 |
| `exact4` | 0.743 / 0.743 | 0 / 22 / 2 | 1.125 / 1.136 | 4 / 1 / 10 |

`free4` が両回速かったのは一様の63、127、191行と、局所的な配置を列置換した127行。`dense` に対する `free4` は1.499 / 1.497倍、18件で速く1件で遅く5件は保留だった。比の中央値を掛けても、変換を含む積の倍率にはならない。

## ARM1176向けのQEMU

[19入力の命令数](../row-order/groups/quota/circle/bands/fragments/intervals/armv6.csv) · [小さい24入力](../row-order/groups/quota/circle/bands/fragments/intervals/small/armv6.csv) · [19入力の再生](../row-order/groups/quota/circle/bands/fragments/intervals/summary.csv) · [小さい24入力の再生](../row-order/groups/quota/circle/bands/fragments/intervals/small/summary.csv)

単一ゲスト内で8方式を比較。左変換と積の命令数を別にした。QEMUで各入力順を反転して全要素、作業表と出力の番兵、計数とメモリアクセス列の一致を確認した。5方針の再生は全43入力×8方式×2,304条件。下表のミスは読出し割当・ランダム置換で配置128通り×乱数8通り、読出し全体の中央値。[条件の詳細](../row-order/groups/quota/locality/README.md)を参照。実機の時間に換算しない。

| 方式 | 一様257行の積の命令数 | 同読出しミス | 24入力中 `part4` より命令が少ない | 同ミスが少ない |
|---|---:|---:|---:|---:|
| `part4` | 33,456 | 901 | — | — |
| `free4` | 31,100 | 814 | 24 | 24 |
| `short4` | 31,593 | 574 | 23 | 24 |
| `exact4` | 36,468 | 529 | 0 | 24 |
| `direct16` | 18,319 | 155 | — | — |
| `local6` | 24,220 | 431 | — | — |
| `circle` | 66,766 | 849 | — | — |
| `dense` | 115,094 | 1,144.5 | — | — |

最少命令数は24入力で `direct16` が15件、`local6` が6件、`free4` が3件。別の19入力で `direct16` が6件、`local6` が5件、`free4` が5件、`free4` と `part4` の同数が3件。命令数とミス数で選ぶ方式は異なりうる。

## 負荷の扱いと再現

[同一の実行ファイル](program.sha256)、OSスレッドを固定し `GOMAXPROCS=1`、コアと周波数は未固定。1分負荷6以下で各組を開始した。[判定条件](../chain-row-quota-native/README.md)は4巡×6組、正逆の両方式全てでCPUとスレッドの各時間が実時間の±5%以内、前後検査の比が1.10以内。通過組が全巡に存在し計12組以上のとき、全組、通過組、スレッド時間で1.05倍以上かつ各巡と両方向で1を超えることを要求する。[全組の記録](../row-order/groups/quota/circle/bands/fragments/exploration-clocks.csv)から、外れたバッチも含めて集計を再現できる。

```sh
python3 -B tools/row_intervals.py --check
python3 -B tools/row_interval_bounds.py --check
python3 -B tools/row_divergent_audit.py --check
python3 -B tools/row_cache_policy.py --small --intervals --offline --check
python3 -B tools/row_cache_policy.py --fragments --intervals --offline --check
```

QEMUの再実行は `--offline` を外す。実時間は [測定手順](../chain-row-quota-native/README.md)のモードを `row-intervals`、`row-interval-grid`、`row-interval-pack` に置き換え、同じバイナリで新しい出力先を指定する。1つ目だけもう一組測定する。実行ファイルのハッシュにはコード変更が反映される。
