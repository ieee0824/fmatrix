# 256組を超えそうなとき、再走査を減らせば速いか

左の M×128 の0/1行列を圧縮し、右の128×4の INT8 と掛け、元の行順に INT32 を書く。[8列ずつ試す前回の方式](2026-12-29-zero-jump.md)と同じ66入力を使う。実機用の比較を、QEMUで動的命令を数えた後、初代Zeroでの測定前に固定する。

## 比較

- 主比較は公開14入力での左の準備 `stream/flat`。`flat` は8列で組数を超えると番号をもとに戻し、1列ずつやり直す。`stream` は未登場の親ごとに1枠ずつ確保し、超えた時点で有効な列数を短縮し、以前の番号からの写像を残す。両者とも各組に共通する1を取り、原型を除いた残りを次に分類する。圧縮後のバイト列は `batched` と同じ。
- `flat/batched` は行全体のコピーの削減、共通部分と残差の取り方などを合わせた変更である。個々の寄与を分離しない。`stream/batched` はこれに分類方法も含める。
- `prefix16` は先頭の区間内の列だけを辞書に入れる既存の方式。組数が256に達しても同じ番号から分かる列は取り続ける。`plain`、`codes`、`track` は同じ表を作る。左の全行はそのまま保ち、代表行のうち区間に含まれる部分を原型にする。`plain` は番号を戻す対照、`codes` は短縮して最後に番号列を読んで代表行を選び、`track` は分類中に記録した添字から原型を取る。`copytrack` は順序対照。`track/prefix16` を同じバイト列に対する準備の副比較とする。
- `track/batched` と `track/stream` では積の違いも調べる。共通部分を広く拾うかどうかも変わるため、積の差を分類のやり直しの有無には帰属させない。既存の `peel16`、`small`、`word4`、`word8`、`word-rot`、`direct-or-csr`、`fast4`、`rot8` を残す。

QEMUでは公開14件で `stream/flat` の準備命令数比が中央値1.0043、減少7件、増加7件だった。短縮法の優位は仮定しない。`track/prefix16` は準備の命令数が全件で減った。初代Zeroでの時間については両方を改めて判定する。

```text
stream/flat flat/batched stream/batched codes/plain
track/codes track/plain track/prefix16 copytrack/track
track/stream track/batched track/word4 track/word8
track/word-rot track/peel16 track/direct-or-csr prefix16/peel16
```

## 入力と判定


[以前の30入力](2026-12-28-zero-peel.md)と[原型の規則を調べた36入力](2026-12-29-zero-splitvote.md)を全て使う。入力と正解のハッシュを再検査した。66件×16方式で1,056組。同じ入力の再測定を含む開発用の比較である。

| 区分 | 件 | 条件 |
|---|---:|---|
| public | 14 | UCI 7件とMNIST 7区画。区画は独立のデータセットではない |
| trap | 10 | 列の順と条件付きの共通部分に依存する例 |
| suffix | 6 | local / plane、それぞれ3サイズ |
| independent | 13 | clean / all4 / burst / heavy、最初の8列が独立な原型から作る |
| dependent | 23 | repeat / scramble / missing / plus / minus / mixed / uneven、最初の8列の真の階数が4 |

[時間とカウンターの基準](2026-12-28-zero-stage23.md)に従う。通常とpuregoのGoテストで分類結果と保持するバイト列を確認。Pythonで共通部分を使う場合と使わない場合の両方で原型を作り、QEMUは正逆に全出力、作業表の読書き、追加確保の有無を検査する。実機用イメージの1,056積を再生後、RAMに転送する。計時からUSBを除く。各系列4巡、順逆2対、2系列で準備または積の印付きが1系列でも15%以上ならさらに2系列。5%の判定を両系列の時間とサイクル数に求める。準備を含めて1、2、4、8、16、32、64、128回での結果も別測定の合算で算出する。
