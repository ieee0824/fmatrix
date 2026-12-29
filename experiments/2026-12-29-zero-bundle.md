# 追加に使う表の枚数を減らすと実時間も縮むか

[命令数での仮説](2026-12-29-bundle-model.md)と同じ32入力、20方式。QEMUで命令数を照合してから、初代 Raspberry Pi Zero で測る前に時間の判定条件を固定する。左は二値の M×128、右は全域 INT8 の128×4、出力は INT32。右辺から部分和表を作る処理を積に含める。計画の作成だけを準備で測る。

主比較は新規15件での積の `bundle/profit`。過去の公開14件と合成3件は開発用として別掲する。両方式は同じ乗算関数を使う。`profit` で組を決めた後に、補正が残る行をさらに空きに入れるか、繰り返し使う組を残した表も閉じるかを `bundle` で選べる。命令数の同一性と時間の優劣を区別する。実機時間を見て定数を変更したり、差の出た条件だけで中央値を計算したりしない。

- `edge` は空き合計60枠の前後1行、`release` は閉じた表の番号を復元する場合、`many` と `mixed` は容量や繰り返し方を変えた場合、`full` は空きがない対照。各3件。同じ生成器の異なる行数であり、独立な利用分布の標本とはみなさない。
- `fill`、`paid`、`trim` と比べて、固定費の使い方による差を切り分ける。`copybundle` は `bundle` と同一の順序対照。通常の走査から表を外さない `keep`、番号をまとめて読む `word`、10枚専用の `wide`、補正単位の違う `sign-all` も同じ実行ファイルに入れる。
- [全入力](../results/row-order/bundle/cases.csv)、[割当](../results/row-order/bundle/assign.csv)と正解のハッシュは保存する。主比較以外の対と補助対照は下記の通り。

```text
bundle/profit bundle/events bundle/paid bundle/fill
bundle/trim bundle/cover copybundle/bundle paid/profit
trim/profit fill/profit profit/events cover/events
bundle/keep bundle/word bundle/wide bundle/sign-all
bundle/track bundle/live bundle/word4 bundle/word8
bundle/word-rot bundle/direct-or-csr paid/cover trim/cover
```

[同じ判定手順](2026-12-28-zero-stage23.md)を使う。QEMUで順逆を照合し、実機イメージでも640組を確認する。USB転送時間は除く。各系列4巡、順逆2対、2系列。準備または積で印付き区間が1系列でも15%以上ならさらに2系列。各系列の時間とサイクル数がともに5%の判定を通るかを調べる。準備と積を1、2、4、8、16、32、64、128回分足した値は推定。
