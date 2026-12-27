# 窓の位置と穴を使った積

[計画](../../experiments/2026-12-26-windows.md) · [数式と境界](../../docs/WINDOW_LIMITS.md) · [入力](../row-order/groups/quota/windows/inputs.csv) · [変換](../chain-row-window-pack-native/) · [負荷](../row-order/groups/quota/circle/bands/fragments/exploration-clocks.csv)

128列中16位置が幅24の円弧に収まる二値行を使う。右は符号付き8ビット4列。窓の和から4ペアを引く。右表16,384 Bと5参照を固定し、各行の番号を8 B、6 B、4 Bに置いた。4 Bだけは穴の位置をマスクから取り出す。既存の9入力と乱数3系列各6サイズ。同じ系列内の行は共通の接頭部を使う。行数ごとの標本が独立とはみなさない。

## Apple M2の1スレッド

[全4回](four.csv)と[集計](four-summary.csv)の抜粋。倍率は各入力で対照の所要時間を候補の所要時間で割り、27入力の中央値を取った。右表の準備と出力への書込みを含む。左変換は別に測った。初回の組と負荷低下後の[追加の組](replication/)を分け、各組で[判定条件](../chain-row-quota-native/README.md)を満たした件数を速い／遅い／保留の順で示す。

| 候補 / 対照 | 最初の2回 | 判定 | 追加の2回 | 判定 |
|---|---|---|---|---|
| win6 / dense | 2.877, 2.896 | 0 / 0 / 27 | 2.843, 2.882 | 10 / 3 / 14 |
| win6 / radius | 1.202, 1.199 | 0 / 0 / 27 | 1.196, 1.194 | 7 / 3 / 17 |
| win6 / shape4 | 1.196, 1.192 | 0 / 1 / 26 | 1.187, 1.187 | 4 / 2 / 21 |
| win6 / win8 | 1.013, 1.005 | 0 / 0 / 27 | 1.011, 1.008 | 2 / 0 / 25 |
| win4 / win6 | 0.318, 0.320 | 0 / 1 / 26 | 0.320, 0.322 | 0 / 5 / 22 |

最初の2回目に他の作業の負荷も上がった。時刻や基準計算の異常が1つ以上あるバッチは順に2,698、3,867、1,621、1,204（各12,960バッチ）。追加測定は最初の速度集計を見る前に決定した。上の対では4回全てで優劣を判定できた入力がない。絶対的な速度保証には使えない。6 Bと8 Bは差が小さく、同じ5参照でも4 Bからの逐次復元は高くついた。

[左の変換費を回収する回数](../row-order/groups/quota/windows/recovery.csv)は最初の2回の積を用いた点推定。`near1-16384` では `win6` を `radius` と比べると76回と59回、`shape4` と比べると41回と32回。`arc-4093` では順に93回と87回、43回と42回。いずれもこの対の積・変換の判定は保留。左を作り直す頻度が高い場合は積だけの倍率をそのまま使えない。

## ARM1176ゲスト

[正逆で照合した命令数](../row-order/groups/quota/windows/armv6.csv)と[random の読出しミス中央値](../row-order/groups/quota/windows/summary.csv)。ミスは入力ごとに128通りの配置と8個の乱数種で再生した。数はそれぞれ命令／ミス。正逆は同じ入力を実行する方式の順を変えたもの。実機の経過時間を表さない。

| 方式 | arc-4093 | near1-16384 |
|---|---:|---:|
| win8 | 147,541 / 2,324 | 540,853 / 8,810 |
| win6 | 155,727 / 1,870 | 573,621 / 6,980 |
| win4 | 258,053 / 1,385 | 983,222 / 5,011 |
| radius | 187,770 / 2,167 | 730,510 / 8,416 |
| shape4 | 186,866 / 2,155 | 728,601 / 8,415 |
| triple7 | 225,303 / 8,112.5 | 704,652 / 31,219 |

23入力で命令最少は `win8` が10、`shape4` が8、`direct16` が5。`write-lru` の読出しミス中央値が最少なのは `radius` が12、`win4` が11。`random` では `win4` が7、`direct16` が16。別の10入力で初めて勝てる行数と全配置で勝てる行数の前後も検証した。

## 再現

```sh
python3 -B tools/row_windows.py --check
python3 -B tools/row_windows.py --report --check
python3 -B tools/row_four.py --mode row-windows --check
python3 -B tools/row_divergent_audit.py --check
python3 -B tools/row_cache_policy.py --windows --offline --check
python3 -B tools/row_window_limits.py --offline --check
```

ゲストを動かす場合は `--offline` を外す。実時間は[測定手順](../chain-row-quota-native/README.md)のモードを `row-windows`、`row-window-pack` に変更する。追加組は同じ実行ファイルを使い、出力先を `replication` 以下に分ける。
