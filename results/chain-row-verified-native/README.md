# 小さい整数で候補を作り、全ての行で確かめる

[前の実験](../chain-row-projection-native/README.md)では、左の行に共通する一次式を探すのに時間がかかった。同じ[35入力](../row-order/groups/quota/projection/inputs.csv)で、候補の発見を小さい整数で済ませたら、左の準備をどこまで減らせるか調べた。候補を採用する条件は、選んだ列の値から他の全列の値を正確に復元できること。全ての行を整数で検査する。制約の式や種類は与えない。

[計画](../../experiments/2026-12-27-verified.md) · [復元の原理](../../docs/AFFINE_ROWS.md) · [検査に必要な幅](../row-order/groups/quota/verified/profiles.csv) · [Goの変換](../../internal/indexpanel/projection_small.go)

## 左の変換と、右を替えるたびの積

同じ3表を参照する。`pair3` と `fused3` は有理数で行の関係を調べ、`quick3` と `quickbits3` は整数による候補を先に調べる。それぞれ最初の方式は選択を32ビットに置き、後の方式は必要な幅まで詰める。全35入力で候補が通った。棄却のある別の分布への倍率は分からない。

Apple M2の1スレッド。基準の所要時間を候補の時間で割り、入力別に計算した倍率の中央値。[左を作る時間](../chain-row-verified-pack-native/paired.csv)と[右の準備から4成分を出力する時間](paired.csv)は分けて測った。

| 処理 | 候補 / 基準 | 1回目 | 2回目 | 速い / 保留 / 遅い |
|---|---|---:|---:|---:|
| 左 | `quick3` / `pair3` | 7.681 | 7.709 | 35 / 0 / 0 |
| 左 | `quickbits3` / `fused3` | 7.529 | 7.629 | 35 / 0 / 0 |
| 左 | `quickbits3` / `degree3` | 0.678 | 0.680 | 0 / 0 / 35 |
| 積 | `quick3` / `pair3` | 0.999 | 1.000 | 0 / 35 / 0 |
| 積 | `quickbits3` / `fused3` | 0.999 | 0.999 | 0 / 35 / 0 |
| 積 | `quickbits3` / `degree3` | 1.078 | 1.078 | 22 / 8 / 5 |
| 積 | `quickbits3` / `slimdense` | 2.224 | 2.225 | 27 / 1 / 7 |
| 積 | `quickbits3` / `dense` | 5.148 | 5.161 | 29 / 1 / 5 |

`degree3` の規則は選ぶ列の本数だけ。その左よりも `quickbits3` の左は全件で変換に時間がかかった。`quickbits3` の積が `degree3` より速い22件に対象を固定し、同じ2回の測定内で比較した。右を何回替えたら準備の差を回収できるか、[両測定の点推定](../row-order/groups/quota/verified/recovery.csv)の大きい方を各入力で取ると次の通り。

| `degree3` と比較する方法 | 最小 | 中央値 | 最大 |
|---|---:|---:|---:|
| 有理数で探す `fused3` | 77 | 1,033 | 11,133 |
| 候補を先に試す `quickbits3` | 7 | 91 | 471 |

例えば `eight5-98321` で1積の節約はどちらも約45 µs。追加の左変換が約3.47 msから約0.27 msになり、回収に必要な回数が両測定で77回から6回と7回に変わった。追加の規則がない `free32` では、有効列が32本、差の次元が31で、固定個数を使うだけで同じ情報量になる。

## 初代Zero向けのQEMU

21入力で11方式。全231組で答えを確かめ、2回の起動で[命令とメモリの読み書き](../row-order/groups/quota/verified/armv6.csv)が一致した。同じ表を読む3方式では表のキャッシュ行の参照順まで照合した。[配置と置換規則による差](../row-order/groups/quota/verified/summary.csv)も保存した。実機の速度への換算はしていない。

`grid36-8193` では、選択を1行4 Bで持つ `quick3` が221,361命令。左を33,330 Bから26,162 Bに詰めて64行ずついったん展開する `quickbits3` は847,858命令だった。詰めた行のまま表を参照する `stream3` では303,553命令に減った。右8,192 Bは3方式で同じ。固定個数だけを使う `degree3` は左41,001 B、右81,920 B、322,713命令だった。

## 記録をたどる

積は各13,440バッチ中[83](clock.csv)と[75](repeat/clock.csv)、左の準備は各10,080バッチ中[60](../chain-row-verified-pack-native/clock.csv)と[84](../chain-row-verified-pack-native/repeat/clock.csv)に注意印。除外なし。測定ごとの実行ファイルの一致は[識別値](program.sha256)で確かめた。

~~~sh
python3 -B tools/row_repeat.py --mode row-verified --dir results/chain-row-verified-native --check
python3 -B tools/row_repeat.py --mode row-verified-pack --dir results/chain-row-verified-pack-native --check
python3 -B tools/row_verified.py --check
python3 -B tools/row_cache_policy.py --quick --offline --check
~~~
