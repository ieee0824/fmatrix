# 円周の8ペアを10バイトにし、復元時のレジスタ間の受け渡しを変える

[円周版の12 B](../../docs/CIRCULAR_PAIRS.md)から2 Bを削る。右表の順番と使用する和の集合を保ち、各行の8組を違う順番で格納する。左は128列中の16位置。右は128行4列の符号付き8ビット整数。元の16位置全てを使って符号付き32ビットで出力する。

[最初の計画](../../experiments/2026-12-26-circle-ten.md) · [Go実装](../../internal/indexpanel/circle_ten.go) · [検算](../../internal/indexpanel/circle_ten_test.go) · [QEMUの結果](../row-order/groups/quota/circle/README.md) · [4件ずつ引く改良版](../chain-row-quartet-native/README.md)

## 1ビット足りないときに順序を使う

時計回りの距離を d として y=d−1、始点を x とする。距離が57のときだけ、x は偶数なので x/2 を記録する。表の番号は 128y と記録した始点の和。選んだ8組の距離の合計は64以下なので Σy≤56。番号を512で割った商 q=⌊y/4⌋ の合計は14以下になる。

8個の q を昇順にしたときの状態数は、0から14までの各整数を高々8個の正の整数に分ける方法の数の和。[NIST の母関数 26.9.5](https://dlmf.nist.gov/26.9.E5)の0〜14次の係数を足すと463通りになる。上位表に各 q を4ビットずつ置いて463×4 B=1,852 B。行には表の番号9ビットを置く。下位は9ビット×8で72ビット。合わせると81ビットで1ビット足りない。

そこで同じ q の2件を先頭にする。全て違えば最小でも0+1+…+7=28となり上限14を超えるので必ず重複する。最小の重複値を使えば復元表の並びも一意。距離57の q=14 は重複できないので先頭2件の始点は異なる。番号の下位8ビットも必ず異なる。先頭の2バイトの大小で、第8ペアに残った1ビットを保存できる。順序にビットを持たせる考え方は[Franceschini・Grossi 2.1節](https://pages.di.unipi.it/grossi/PAPERS/jfit.pdf#page=5)にもある。

結果として、8バイトに各番号の下位8ビット、2バイトに9ビットの表番号と残り7個のビットを置く。合計10 B。実際に現れない組合せも含めて463×256通りの復元と計算を検査した。

## 変換済みの積

M2の1スレッド。事前の左変換を除き、毎回の右表作成と出力までを計測。ランダム65,536行では左と右表の合計は10×65,536+1,852+57,856=715,068 B。スライスのヘッダとスタックの一時領域は別。最初の[対照試験](paired.csv)では、10 B版は密の1.137 / 1.140倍、16直接の1.296 / 1.296倍、[6ペアの10 B](../chain-row-ten-native/README.md)の1.095 / 1.095倍。27枠に対しては0.735 / 0.737倍、円周12 Bの1行処理に対しては0.477 / 0.475倍だった。

[変換だけ](../chain-row-circle-ten-pack-native/paired.csv)では[1回目](../chain-row-circle-ten-pack-native/timings.csv)の円周10 Bは9.770 ms、12 BのGo版は3.677 ms、12 BのSIMD版は0.271 ms。初期の10 B版は並べ替えと上位表の検索を各行で行う。

## SIMDから汎用レジスタへの受け渡し

[追加計画](../../experiments/2026-12-26-circle-transfer.md)では、同じ符号列を[4通りの命令列](../../internal/indexpanel/circle_transfer_arm64.s)で読んだ。次は別の[同一バイナリ内の比較](../chain-row-transfer-native/paired.csv)。時間はランダム65,536行の[1回目](../chain-row-transfer-native/timings.csv)。`circle10` は先頭2バイトを汎用レジスタで比べ、復元後に8個の16ビット値を一つずつ渡す。

| 方式 | 時間 µs | 対元の10 B、1回目 / 2回目 | 対密 |
|---|---:|---:|---:|
| 元の10 B | 211.640 | 1 | — |
| 64ビットずつ2回移し、汎用側で切り出す | 184.818 | 1.137 / 1.131 | 1.301 / 1.293 |
| 比較もNEON側で行い、64ビットずつ2回移す | 170.756 | 1.228 / 1.236 | 1.405 / 1.421 |
| 番号は汎用側で復元し、加算はNEON | 197.447 | 1.067 / 1.070 | 1.221 / 1.221 |

比較もNEONで行う版は[全15入力](../chain-row-transfer-native/repeated.csv)で元の版より速く、15倍率の中央値は1.202 / 1.208倍。なお先頭4件と後半4件のロード配置も一部変わる。実行器がどれだけ同時に動いたかをこの計時からは決められない。

[2行ずつの追加試験](../../experiments/2026-12-26-circle-dual.md)は2行分の上位を一度に復元した。65,536行の[直接比較](../chain-row-dual-native/paired.csv)で、1行のNEON比較版に対し2行逐次は0.994 / 1.016倍、交互は0.999 / 1.003倍でいずれも保留。27枠に対し2行逐次は0.892 / 0.897倍で遅かった。これを受けて次に[番号の取り方を変更した](../../experiments/2026-12-26-circle-four.md)。

## 再検算

[判定条件](../chain-row-quota-native/README.md)は全試験で共通。同じ試験の2回で比較し、負荷の範囲外も全件残した。個別の試験をまたいで絶対時間を割っていない。

| 試験 | ソース | バッチ数 / 回 | 範囲外の数 |
|---|---|---:|---:|
| [最初の10 B](paired.csv) | `b00ca9f` | 5,760 | 26 / 33 |
| [左の変換](../chain-row-circle-ten-pack-native/paired.csv) | `b00ca9f` | 384 | 5 / 1 |
| [レジスタ間の受け渡し](../chain-row-transfer-native/paired.csv) | `ebcd704` | 5,040 | 39 / 31 |
| [2行](../chain-row-dual-native/paired.csv) | `de70d56` | 5,040 | 50 / 78 |

```sh
go test ./internal/indexpanel -run 'Circle(Ten|Transfer)'
for mode in row-circle-ten row-circle-ten-pack row-transfer row-dual; do
    python3 -B tools/row_repeat.py --mode "$mode" --check
done
```
