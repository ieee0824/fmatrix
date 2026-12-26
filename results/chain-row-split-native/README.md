# 右のペアを100件減らす。左を1 B詰める

[比較計画](../../experiments/2026-12-26-rivals.md) · [なぜ7件で足りるか](../../docs/SPLIT_LIMITS.md) · [入力別の判定](paired.csv) · [全比較](repeated.csv) · [左の変換](../chain-row-split-pack-native/repeated.csv) · [変換と積の内訳](../row-order/groups/quota/split/recovery.csv)

128列のうち任意の16列を選ぶ左行と、符号付き8ビットの右4列。257、4,093、65,521行の3サイズと5分布を組み合わせた15入力。Apple M2の1スレッドで、右を毎回作り出力まで書く。左の変換は別計測。比較対象の時間を候補の時間で割った入力ごとの倍率の中央値を示す。

| 候補 | 比較対象 | 1回目 | 2回目 | 速い | 遅い | 保留 |
|---|---|---:|---:|---:|---:|---:|
| split7 | triple7 | 1.004 | 1.008 | 0 | 0 | 15 |
| split7 | triple8 | 0.877 | 0.876 | 5 | 10 | 0 |
| split7 | shape4 | 0.775 | 0.773 | 5 | 10 | 0 |
| split7 | dense | 1.909 | 1.896 | 10 | 5 | 0 |
| line11 | triple7 | 0.748 | 0.749 | 0 | 11 | 4 |
| split11 | split7 | 0.748 | 0.746 | 0 | 14 | 1 |

1. **ペアを100件外す。** `split7` で右を96,616 Bから95,816 Bにできた。12 Bの左と行ごとの7件の参照は維持。積の速度差は15入力とも判定できなかった。左を変換する速度は `triple7` 比で0.863倍と0.862倍、15入力とも遅い。`uniform2-65521` では約1.66 msの追加で、毎積の差は初回219 nsの節約、2回目992 nsの増加。初回だけから何回使えばよいかを決められない。
2. **左を11 Bにする。** `split11` は65,521行で左だけを65,521 B節約する。右を同じ7件引くが、24ビットの組がペア2件か3項と単独かを判別する処理を要する。ARM64では条件選択命令を使用。両方の表構成で、復号の追加と読み方の変更を合わせた費用が大きい。
3. **命令数で比べる。** QEMUのARM1176ゲストで別途[19入力を測定](../row-order/groups/quota/split/armv6.csv)。行数を `m` とすると、`triple7` は `39m+65,676`、`split7` は `39m+65,673`。構築を含む差は3命令。`line11` は `71m+65,664`、`split11` は `71m+65,642`。`triple8` は `44m+32,402`。実機の時間には変換しない。10方式で[437,760通りのキャッシュ条件](../row-order/groups/quota/split/summary.csv)を再生した。

[同じ計測規則](../chain-row-rivals-native/README.md)を使った。負荷の印が付いた積のバッチは各7,200のうち[114件](clock.csv)と[201件](repeat/clock.csv)、変換は各4,320のうち57件と75件で、全件を保存した。`python3 -B tools/row_repeat.py --mode row-split --check` と `python3 -B tools/row_split.py --check`、ゲストの集計は `python3 -B tools/row_cache_policy.py --fragments --split --offline --check` で確認できる。
