# 14段のどこで行を処理するか

[事前の計画](../../experiments/2026-12-26-phases.md) · [数え方と適用範囲](../../docs/PHASE_LIMITS.md) · [対ごとの結果](paired.csv) · [繰り返し](repeated.csv) · [左の変換と回収](../row-order/groups/quota/phases/recovery.csv) · [ARMv6](../row-order/groups/quota/phases/armv6.csv)

128列のうち選ぶ16点が、円上で連続24位置に入る二値行列を扱う。行ごとの開始位置は自由。右は符号付き8ビット4列。右から和を準備し、各行でそのうち3件を参照して元の行順に4個の32ビット整数を出す。左は1行4 Bで `active6` だけ行列全体で17 Bを追加する。`resident6` は右の作業表が54,144 B、他の5方式はいずれも6,144 B。

## Apple M2 の1スレッド

[前回の40入力](../chain-row-fresh-native/README.md)を再利用した。右の準備から出力までを同じ実行ファイルで測り、左の変換は別に測定した。数字は各入力で順序を合わせた「比較対象の時間÷候補の時間」の中央値を取り、さらに40入力の中央値を取ったもの。[判定規則](../chain-row-rivals-native/README.md)は前回と同じ。1を超えると候補が速い。

| 候補 | 比較対象 | 1回目 | 2回目 | 速い | 遅い | 保留 |
|---|---|---:|---:|---:|---:|---:|
| plane6 | stream6 | 1.308 | 1.301 | 34 | 0 | 6 |
| five6 | plane6 | 0.938 | 0.939 | 0 | 24 | 16 |
| queue6 | five6 | 1.015 | 1.020 | 12 | 0 | 28 |
| active6 | plane6 | 0.981 | 0.980 | 12 | 0 | 28 |
| active6 | dense | 0.252 | 0.251 | 0 | 40 | 0 |
| active6 | stride5 | 0.085 | 0.085 | 0 | 40 | 0 |

- `plane6` は32行分の段番号を4枚のビット列に分け、1段で32行の一致を一度に調べる。`five6` は同じ32行を調べる際に14段で読む語数を56から36に減らせた。それでも積は遅くなった。これらは汎用Go版で、順位には参照番号の取り出しや書き戻しも含まれる。
- 開始位置が5種類の `tight-97` では、使用する表を絞る `active6` が[初回](timings.csv)に1.63 µs、`plane6` が11.46 µs。変換時間の差約27 µsを含めると、中央値の和では両回とも3積目で逆転する。同じ入力で `shape4` は0.15 µs。新しい6方式で14方式中の最短を取ったものはない。
- `free-98303` の初回は `stream6` が1,602.91 µs、`plane6` が1,065.21 µs、`five6` が1,209.77 µs。密な積は290.91 µs、`rank5` は51.83 µs。今回得たのは容量と参照数の両立と、同じ制約内での時間短縮である。

## ARM1176 向けの確認と負荷

QEMUで20入力を照合し、`stream6`、`plane6`、`five6`、`queue6` の4方式が右の作業表で読む32 Bラインの列が一致した。`five6` は `plane6` より15入力で動的命令が少ない。`free-6401` は1,931,288対1,958,118命令。これらはゲストで実行した命令数で、実機の所要時間を表さない。

積は各26,880バッチ中[353件](clock.csv)と[417件](repeat/clock.csv)、変換は各23,040バッチ中[255件](../chain-row-phase-pack-native/clock.csv)と[299件](../chain-row-phase-pack-native/repeat/clock.csv)に負荷などの印が付いた。全件を保存し、積で追加測定する条件の15%には達しなかった。

~~~sh
python3 -B tools/row_phases.py --check
python3 -B tools/row_cache_policy.py --phases --offline --check
python3 -B tools/row_divergent_audit.py --check
~~~
