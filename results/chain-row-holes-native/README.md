# 選ばなかった列を2組にして足す

[21入力](../row-order/groups/quota/holes/inputs.csv)は128列中、全行を通じて使う列が20、21、22本。各行はそのうち16本を選ぶ二値行で、右は符号付き8ビット4列。正解は32ビット4成分で書き出す。全体の和と未選択の4〜6本の差を、1行2回の表引きで求める。

[組分けの根拠](../../docs/HOLE_TABLES.md) · [測定計画](../../experiments/2026-12-27-holes.md) · [2回の判定](paired.csv) · [変換の計測](../chain-row-holes-pack-native/paired.csv) · [何回で回収できるか](../row-order/groups/quota/holes/recovery.csv)

## Apple M2の1スレッド

右の値から表を作る時間を含める。基準時間÷候補時間を入力ごとに求めた中央値。`hole8` は必要な組を絞った8 B表、`hole6` は同じ2個の番号で読む6 B表、`all8` は列挙できる組を全て用意する。`short2` と `short3` は有効列を1本省き、残りを2群または3群に分けて群ごとに全ての部分和を用意する。

| 候補 / 基準 | 1回目 | 2回目 | 速い / 保留 / 遅い |
|---|---:|---:|---:|
| `hole8` / `dense` | 7.596 | 7.570 | 20 / 0 / 1 |
| `hole8` / `direct16` | 8.688 | 8.645 | 20 / 0 / 1 |
| `hole8` / `slimdense` | 3.008 | 2.995 | 17 / 0 / 4 |
| `hole8` / `skip` | 1.894 | 1.899 | 16 / 1 / 4 |
| `hole8` / `all8` | 1.047 | 1.048 | 9 / 12 / 0 |
| `hole8` / `short2` | 1.020 | 1.019 | 2 / 15 / 4 |
| `hole8` / `short3` | 1.271 | 1.269 | 14 / 0 / 7 |
| `hole6` / `hole8` | 0.330 | 0.332 | 0 / 0 / 21 |
| `unique` / `short2` | 0.720 | 0.721 | 2 / 2 / 17 |

密な積はゼロが多いことを利用しない。未使用列を除いた `slimdense` と比べると倍率は約3倍まで下がる。さらに参照回数をそろえた `short2` に対しては、20列の127、513行で速く、22列の127〜8,195行で遅かった。22列の127行は密な積にも負け、倍率は0.681と0.682だった。

たとえば8,195行の[1回目](timings.csv)は次の通り。どちらの列数でも表は小さくなるが、22列の時間は長くなった。

| 有効列 | 方式 | 左 B | 右の作業 B | 1積 µs |
|---|---|---:|---:|---:|
| 20 | `short2` | 24,605 | 12,288 | 3.087 |
| 20 | `hole8` | 16,750 | 1,360 | 3.028 |
| 22 | `short2` | 24,607 | 24,576 | 3.207 |
| 22 | `hole8` | 26,319 | 6,848 | 3.422 |

左の準備は `slimdense` と `short2` に全21件で負けた。`slimdense` より積が速い17件で、左の準備を回収する最初の回数を各測定から求め、大きい側で見ると8〜216回、中央値30回。`short2` より積が速い2件では44回と189回である。左を固定して右だけを入れ替える場合の点推定として読む。

積は各13,104バッチ中[67](clock.csv)と[65](repeat/clock.csv)、左の準備は各9,072バッチ中[74](../chain-row-holes-pack-native/clock.csv)と[50](../chain-row-holes-pack-native/repeat/clock.csv)に注意印。いずれも除去なし。[実行ファイルの識別値](program.sha256)も記録した。

## 初代Zero向けのARM1176をQEMUで動かした結果

各列数の小さい4入力、12方式。2回の起動で順と仮想時刻の進め方を変え、全出力、命令数と読み書きの系列の一致を検査した。[命令と読み書きの記録](../row-order/groups/quota/holes/armv6.csv)と[キャッシュの再計算](../row-order/groups/quota/holes/summary.csv)は、搭載機での時間を与えない。

| 8,195行 | `hole8` 命令 | `short2` 命令 | `direct16` 命令 |
|---|---:|---:|---:|
| 20列 | 130,821 | 188,789 | 581,917 |
| 21列 | 136,600 | 191,368 | 581,917 |
| 22列 | 187,936 | 196,507 | 581,917 |

22列では1行3 Bから番号を取り出す。20、21列の1行2 Bより命令が増える。[次の比較](../../experiments/2026-12-27-hole-width.md)では同じ6本の分割のまま符号の長さを変えた場合と、分け方も変更した場合を区別する。

~~~sh
python3 -B tools/row_holes.py --check
python3 -B tools/row_holes_opcodes.py --clang clang
python3 -B tools/row_cache_policy.py --holes --offline --check
python3 -B tools/row_repeat.py --mode row-holes --dir results/chain-row-holes-native --check
python3 -B tools/row_repeat.py --mode row-holes-pack --dir results/chain-row-holes-pack-native --check
~~~
