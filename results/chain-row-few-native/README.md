# 開始位置を5種類に絞ったときの追加比較

[先に決めた条件](../../experiments/2026-12-26-active-columns.md) · [6入力](../row-order/groups/quota/few/inputs.csv) · [同一バイナリの比較](paired.csv) · [変換費](../row-order/groups/quota/few/recovery.csv) · [ARM1176向けの命令数](../row-order/groups/quota/few/armv6.csv)

[前の36入力](../chain-row-union-native/README.md)のうち、全行が円上の連続24列で足り、しかも始点が0〜4の5種類だけになる `local28` では二つの方法を直接比較できる。毎行16点を選ぶ二値行列で、右は符号付き8ビット4列、答えは32ビット整数4列。全体で使う28列から表を作るか、開始位置ごとに必要な和だけを置くかを比べた。

## 左は似た量、右の作業領域は約7倍の差

`few1` は始点そのものを表に加え、残る23位置を8、8、7に分ける。8位置の表は補集合を共用する。[各128件の3表](../../docs/PHASE_LIMITS.md)を1始点ずつ使うと作業領域は2,304 B。`few4` は最大4始点ずつまとめ4,608 B。対象の6入力ではどちらも準備は1成分909加減算で、左を調べる段数は5と2。右の準備と元の位置への出力までを含む。

| 初回の8,203行 | 左の持ち方 | 左 B | 右 B | M2の1スレッド µs | QEMUゲスト命令 |
|---|---|---:|---:|---:|---:|
| few1 | 4 B/行＋17 B | 32,829 | 2,304 | 72.55 | 2,073,366 |
| few4 | 同上 | 32,829 | 4,608 | 68.12 | 2,037,511 |
| active6 | 同上 | 32,829 | 6,144 | 66.61 | 2,022,267 |
| union3 | 4 B/行＋28 B | 32,840 | 16,496 | 4.39 | 216,849 |
| used5 | 必要な和の計画を含む | 43,817 | 11,632 | 4.96 | 243,578 |
| dense | 128 B/行 | 1,049,984 | M2で512 | 24.13 | 3,643,118 |

QEMUの密な積は作業領域が1,024 B。ゲスト命令数をM2や実機の所要時間に換算していない。[初回](timings.csv)と[再測定](repeat/timings.csv)を保存した。計時対象に左の変換は含めない。

`few4` 対 `few1` は6入力の対の倍率の中央値で1.050と1.051、両回で速い3件、保留3件。8,203行は初回で4.43 µs、2回目で4.26 µs短く、変換時間の差は保留だった。`few4` 対 `active6` は0.977と0.979、遅い1件、保留5件。`few4` は密な積にも6件全てで遅かった。この結果から右表の小ささだけで選ぶ根拠は得られない。

積は各4,032バッチ中[42件](clock.csv)と[53件](repeat/clock.csv)、左の変換は各3,456バッチ中[78件](../chain-row-few-pack-native/clock.csv)と[42件](../chain-row-few-pack-native/repeat/clock.csv)に印が付いた。[判定方法](../chain-row-rivals-native/README.md)を維持し、積で追加の測定を行う条件の15%には達しなかった。

~~~sh
python3 -B tools/row_few.py --check
python3 -B tools/row_cache_policy.py --few --offline --check
python3 -B tools/row_divergent_audit.py --check
~~~
