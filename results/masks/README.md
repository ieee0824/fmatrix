# 疎なマスクを使った整数積の記録

[結果の解説](../../docs/MASK_RESULTS.md) · [理論と範囲](../../docs/MASK_BASIS.md) · [生データ](unified.csv) · [1積1行](summary.csv) · [版と対象](runs.json)

再現に必要な環境は [測定器の説明](../../tools/armprobe/README.md)にある。公開の2ファイルは[出典と利用条件](../../docs/RESULTS.md)を参照。左右の行の選び方と低ビット化は[今回の定義](../../experiments/2026-12-24-public.md)を使う。全方式を比較した回は `0edf91a`、準備表を追加した追試は `99526f1`。ルートで順に行う。

```sh
mkdir -p build
sh tools/chess.sh
sh tools/mnist.sh
# 0edf91a
python3 -B tools/armprobe/columns.py --timeout 3600 \
  mask-public mask-edges mask-fill >build/masks-unified.csv
# 99526f1
python3 -B tools/armprobe/columns.py --methods memo4,basis4,unrolled-pairs,csr \
  mask-public mask-edges mask-fill >build/masks-memo.csv
# 現行ツリーで各回のファイルを検査
cmp results/masks/unified.csv build/masks-unified.csv
cmp results/masks/memo.csv build/masks-memo.csv
python3 -B tools/armprobe/column_report.py --masks --check
```

異なる版は別の作業ツリーを使い、比較するCSVを共通の場所に置く。上記は同じ出力先を参照できる場合の例。過去の全測定については [runs.json](runs.json) の source がゲスト作成時点。methods の文字列と products のキーを使って再測定できる。complete の配列は当時の全手法名で、個々の形状と値域の制限は別に検査する。use が空なら現行の主比較には含めない。

## [共通の列](../columns/README.md)に加わる情報

- terms は左から読んだマスクと係数の組数。cuts は内積を取り出す区間の総数。1列または2列を同時に処理する場合はこれを列組ごとに1回たどる。dual 系では4列を1走査し、端数を2列以下ずつ処理する。2語を読むマスク1個も terms では1個である。対照の列では両方0。
- reuse_vs_csr は左の準備費込みで CSR を厳密に下回り続ける最初の正の回数。0の意味は reuse_vs_byte と同じ。右を毎回作り直し、各回が今回と同じ命令数になるという仮定で計算する。
- distinct4 と distinct8 は同じ値をまとめる比較対象。basis4 と basis8 はマスクの本数をブロックごとに最小にする。sparse-pairs は表を作らず、右の2列の値を1語にして非ゼロだけをたどる。dual-direct、dual4、dual8 はそれぞれ sparse-pairs、basis4、basis8 と同じ左で2語を同時に計算する。dual4-half は参照先を最大2,048個に制限する。direct4 は[行和を持たない密な4列処理](../../docs/COLUMN_RESULTS.md)であり、dual-direct とは異なる。lowbit2 は Chess だけで右も符号付き2ビットとする。
- left の arena_B は一時的な配列を含む。スタック上の表は含めない。memo4 では準備に8 KiBの一時的な表が加わり、保持量は basis4 と同じ。リリース版のGoヒープを使った場合の常駐量は測定していない。
