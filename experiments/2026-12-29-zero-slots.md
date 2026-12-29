# 表を引いた直後の加算を遅らせるだけで効くか

[4個の番号をまとめて読む比較](2026-12-29-zero-regscan.md)から、表の数 G が3または5〜10の入力を取る。左は M×128 の二値、右は全域 INT8 の128×4で、積は INT32。左の区間は `track` と同じで、右辺の表を毎回作り直す。QEMUで正答と命令順を検査してから、初代Zeroで計測する前に以下を固定する。

## 主比較と副比較

- 主比較は公開7件での積の `word-dag/word-src`。従来の `word` と同じ行ループを `src` とし、その命令の順だけを入れ替えた `dag` と比べる。番号を4個ずつ読み、前の段階で4表以下は基点を固定、5表以上は一方向へ進めた。
- `sum` は8 Bの部分和を2レジスタへ読む `LDRD` の結果だけに着目。`dag` は番号の読出し、アドレス計算、スタックから戻す値も考慮する。[ARM1176の技術資料、第16章](https://www.scs.stanford.edu/~zyedidia/docs/arm/arm1176.pdf#page=581)のレジスタ依存を簡略化した。命令の総数、メモリを参照する命令の順、レジスタの値の出所、ループ先頭の32バイト境界からのずれを組内で合わせる。方法を選ぶ分岐だけ、1積あたり `sum` で1、`dag` で2命令増える。
- `turn` は5〜10表だけ4本の基点を行ごとに往復し、3表では `word`。`wide` は10表でだけ3語の位置情報を使い、それ以外は `turn`。往復と固定基点の効果を調べるときは適用範囲を分け、同じ命令の並べ替えだけを比べるときは接頭辞を合わせる。`copydag` は `word-dag` と同じ順序対照。順序を変えたゲストと以前のゲストの時間を直接割らず、一つのイメージに以前の処理も含めた。
- 1行の仕事を増やさないための静的な探索なので、左の準備で差が出るとは予想しない。モデル上の待ちが小さい方式に必ず時間の優位があるとも仮定しない。特に `sum` と `dag` の差が小さい場合は判定を保留する。

```text
word-dag/word-src word-sum/word-src word-dag/word-sum word-src/word
turn-dag/turn-src turn-sum/turn-src turn-dag/turn-sum turn-src/turn
wide-dag/wide-src wide-sum/wide-src wide-dag/wide-sum wide-src/wide
copydag/word-dag turn-dag/word-dag wide-dag/turn-dag wide-dag/word-dag
word-dag/track turn-dag/track wide-dag/track word-dag/word-rot
turn-dag/word-rot wide-dag/word-rot word-dag/direct-or-csr wide-dag/direct-or-csr
```

## 入力と判定

対象の表数に合う前回の24件と、7種類の表数に対し257行と4,096行を用意した14件で38入力。16方式と組み合わせて608組。入力と正解のハッシュは[一覧](../results/row-order/slots/cases.csv)、リンク後の命令列は[照合結果](../results/row-order/slots/arm/loops.csv)にある。

| 区分 | 件数 | 内容 |
|---|---:|---|
| public | 7 | UCI 3件とMNIST第1〜4区画。MNISTは一つのデータセット |
| trap | 7 | 条件付きの共通部分がある入力 |
| suffix | 3 | local 3サイズ |
| width | 7 | 全表256組で1,021〜1,024行 |
| short | 7 | 全表256組で257行 |
| long | 7 | 全表256組で4,096行 |

[判定手順](2026-12-28-zero-stage23.md)に従い、QEMUで正逆に全出力、表の読書き、確保量を確認し、実機用イメージでも608積を検査してからRAMで実行する。USB転送時間を除き、各系列4巡、順逆2対、2系列。準備または積で印付きの区間が1系列でも15%以上ならさらに2系列。各系列の時間とサイクル数がともに5%の判定を通るかを調べる。準備を含む1、2、4、8、16、32、64、128回の費用は別測定の合算で示す。
