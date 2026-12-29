# 使う行が少ない表を外し、別の表の空きで補えるか

左は M 行128列の二値、右は128行4列の全域 INT8、積は INT32 とする。左の行ごとに1バイトの番号を G 個読み、右の部分和を G 枚の表から引く[従来法](2026-12-29-zero-regscan.md)を使う。ゼロを含む表があれば、その中でゼロの行が一番多い表を1枚選び、行ごとの走査から外す。

実機の時間を見る前に以下を固定する。QEMUによる命令数と正解、表を外したあとの補正行数はすでに見ている。

- 主比較は公開14入力の積の `profit/events`。`events` は外した表の非ゼロの分だけ従来の積に加算する。`profit` は別の表の空き番号を使い、残る該当行が2つ以上ある番号対を頻度順にそこに入れ、残りを加算する。表を作る右側の処理も積に含める。表を外せなかった7入力を残す。外せた UCI Balance と MNIST 第0〜5区画の7入力も別掲する。MNISTの区画は同じデータセットから来ている。
- `keep` はこの実装で1枚も外さない。同じゲストに従来の `word`、10枚のとき別の番号配置を使う `wide`、ビット単位で補正する `sign-all` も入れた。手法が適用できないときの準備も課す。`copyprofit` は `profit` と同じ処理の順序対照。
- `cover` は1行以上、`space` は6行以上で番号対を置く。`rewrite` は元番号を使う全行の相手が一定で未処理なら上書きも許す。表の間隔や末尾の余白、補正する出力を再度触る費用は個数だけで判定できない。補正行数、左の保存量、右の作業量、準備時の確保量を別に見る。

```text
profit/events events/keep profit/keep cover/profit
space/profit rewrite/profit copyprofit/profit keep/word
keep/track keep/live keep/wide keep/sign-all
profit/sign-all profit/word profit/wide profit/track
profit/live profit/word4 profit/word8 profit/word-rot
profit/direct-or-csr cover/keep space/keep rewrite/keep
```

## 対象と判定

[入力と正解のハッシュ](../results/row-order/relay/cases.csv)と[番号の割当](../results/row-order/relay/assign.csv)を固定した。公開14件に加えて、相手が一つの `single`、複数の表に関係がある `joint`、まれに別の値が入る `sparse`、番号が埋まっている `crowded`、ゼロを含まない `none` を各512、1,021、4,096行。計29件、18方式で522組。合成入力に対しては INT8 の両端を含む右辺を使う。

[判定手順](2026-12-28-zero-stage23.md)に従い、QEMUで正逆に全出力、読書き、確保量を確認したあと、実機用イメージでも522組を検査する。初代 Raspberry Pi Zero のRAM上で実行し、USB転送時間を除く。各系列4巡、順逆2対、2系列。準備または積で印付きの区間が1系列でも15%以上ならさらに2系列。各系列の時間とサイクル数がともに5%の判定を通るかを調べる。準備と積の別測定を足し合わせた1、2、4、8、16、32、64、128回の費用は推定値として示す。
