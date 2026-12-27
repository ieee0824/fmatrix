# 消した1列で準備は軽くなるか

[事前の計画](../../experiments/2026-12-27-pivot.md) · [式と幅ごとの表の件数](../../docs/PIVOT_LIMITS.md) · [18対36入力](../row-order/groups/quota/union/inputs.csv) · [全比較](paired.csv) · [変換の回収](../row-order/groups/quota/pivot/recovery.csv)

128列から各行16点を選ぶ。行列全体の有効列は28列または32列で、行の局所性は問わない。右は符号付き8ビット4列、出力は32ビット整数4列。元の `union` は全マスクで表を作る。`pivot` は右の各行から基準行を引いて和を作り、最後の群に16倍の基準行を足す。選んだ16点の中に基準列があるかを表すビットが不要になる。どちらも1行4 Bと行列あたり28 Bまたは32 Bで、各項8 Bの右表を同じネイティブの走査で読む。基準差分は元の右入力から直接作り、`union` で一度有効列を集めていた手順も変わる。

## Apple M2 での比較

1スレッドで右表を作るところから元の順序での出力までを測った。左の変換は別に計時。各入力の対ごとに比較対象の時間を候補の時間で割り、対の中央値を求めてから36入力の中央値を取った。[判定基準](../chain-row-rivals-native/README.md)を引き継いだ。同じ答えを持つ2件を独立な標本として扱わない。

| 候補 | 比較対象 | 1回目 | 2回目 | 速い | 遅い | 保留 |
|---|---|---:|---:|---:|---:|---:|
| pivot3 | union3 | 1.057 | 1.056 | 18 | 0 | 18 |
| pivot4 | union4 | 1.031 | 1.031 | 14 | 0 | 22 |
| pivot5 | union5 | 1.021 | 1.021 | 12 | 0 | 24 |
| pivot3 | dense | 5.104 | 5.101 | 34 | 2 | 0 |
| pivot3 | slimdense | 2.023 | 2.023 | 28 | 8 | 0 |
| pivot3 | shape4 | 2.013 | 2.011 | 28 | 8 | 0 |
| digits3 | pivot3 | 0.079 | 0.079 | 0 | 36 | 0 |
| half3 | digits3 | 0.972 | 0.972 | 8 | 6 | 22 |

[初回](timings.csv)の `full28-113` では `union3` の0.381 µsが `pivot3` で0.282 µsになったが、有効列だけを残す `slimdense` は0.169 µs。`full28-98317` では `union3` が51.47 µs、`pivot3` が51.84 µsで差は保留。表が小さいほど速いとは言えない。

6 B版では `digits3` が同じ番号のまま4成分を12ビットずつ詰め、`half3` はさらに補集合を共有する。`full28-98317` の右表は `pivot3` が12,288 B、`digits3` が9,216 B、`half3` が6,144 B。積は51.84、682.10、719.08 µs。6 B版は群数と幅が可変の汎用Go実装であり、遅れを6 Bの形式だけに帰せない。[同じ6 B列を直接読む追試](../../experiments/2026-12-27-gpr.md)で差を分ける。

## 変換と検算

`full32-521` の `pivot3` は `union3` に比べて変換に両回とも約0.28 µs多く使い、積では約0.17 µsずつ節約した。[中央値からの点推定](../row-order/groups/quota/pivot/recovery.csv)は2積目で逆転。変換単独の差は判定保留だった。`full28-98317` で `slimdense` と比べたときは変換、積とも `pivot3` が短かった。

[ARM1176向けのQEMU](../row-order/groups/quota/pivot/armv6.csv)で、24入力それぞれについて16方式を調べた。積の動的命令が最少だったのは `pivot3` が10件、`pivot4` が8件、`pivot5` が5件、`shape4` が1件。`full28-8203` は `pivot3` が213,771命令、`union3` が216,849命令。各方式で右表の準備と参照に必要な読出しバイト数の式を照合した。実機の所要時間は推定しない。

積は各27,648バッチ中[515件](clock.csv)と[445件](repeat/clock.csv)、変換は各24,192バッチ中[349件](../chain-row-pivot-pack-native/clock.csv)と[325件](../chain-row-pivot-pack-native/repeat/clock.csv)に印が付いた。全件を残し、積の追加測定の条件15%には達しなかった。

~~~sh
python3 -B tools/row_pivot.py --check
python3 -B tools/row_cache_policy.py --pivot --offline --check
python3 -B tools/row_divergent_audit.py --check
~~~
