# 加減算の指示を隣のバイトと共有する効果を測る

[合同検討の第3案](../docs/RIVAL_SYNTHESIS.md)を、実装と速度を見る前に固定する。以前に[9ビットでの復元](../docs/TURNS_RIVAL_CODEC.md)と[最短分解における減算数の範囲](../docs/TURNS_RIVAL_BOUND.md)を検討した。45入力で行を走査する部分だけの推定命令数の比は、端数を最小化した正負別の4項読みに対し中央値1.0106倍だった。右表を作り直す費用、表のサイズ、ロードの待ち時間によって順位が変わり得る。

## 入力と方式

[最短累積和の45入力](../results/row-order/turns/cases.csv)をすべて再利用する。公開14件、列順7件、連続区間の幅4種と補集合4種が各3件ずつ。既知の入力での仮説検証であり、未知の入力への外挿はしない。左は幅128の二値行列、右は符号付き8ビットの4列、答えは32ビット。全45件×15方式。

- `dense direct-or-csr word4 word-rot index shared signed order flip` は従来の対照9方式。
- `aligned` は `signed` と同じ分解を正と負に分け、符号ごとに4項を1語で読み、端数だけバイトで読む。行頭は正負の個数を各1バイト、右表は2,040バイト。1行ずつ正・負の各ヘッダとその端数を高い番地から、4項組を低い番地から読む。先頭を4バイトにそろえれば、行ごとの詰め物は要らない。
- `tuned` は `aligned` と同じ計算手順。最少項数 $F$ を保つ範囲で、正負別に4で割った余りの合計を最小化する。既存の分解が最適ならそのまま使う。改善できる場合は元の負の個数に最も近い最適値を使い、同距離なら小さい方を選ぶ。
- `book` は `tuned` と同じ項と順序。行ごとの二つの長さを1バイトの辞書番号に置き換える。辞書は行列ごとに作る。登場順で正負各1バイト、組数を2バイトで保存。256組超なら組数0とし直接の2バイトに戻す。ヘッダは正負の端数の前に置く。
- `window` は [9ビットの窓](../docs/TURNS_RIVAL_CODEC.md)を実装。列番号7ビットと次の符号1ビット、行ごとに1バイトの長さを持つ。1行目から順に高い番地から長さと端数を、低い番地から4項組を読む。毎回4,096バイトの右表を作る。
- `stagger` は `window` と同じデータ、同じ右表。4項組の途中で次の表位置を計算する命令を移動し、ロード直後の待ちを減らせるか確かめる。命令数が等しいことも検査する。
- `endpoint` は `stagger` に行末の向きを追加。最後のビットが1なら全体和を初期値にし、直前の符号も1から始める。最右端の辺を除いた最小項数 $F_*$ を使い、初期値を読む費用も数える。長さの最上位ビットに初期状態を置く。

## 判定と照合

主比較は `aligned/signed tuned/aligned book/tuned window/order window/signed window/aligned window/tuned window/book stagger/window stagger/tuned stagger/book endpoint/stagger endpoint/flip stagger/shared stagger/index stagger/word4 stagger/word-rot stagger/direct-or-csr stagger/dense`。正負の個数を変えたことで実際に端数が減る行数と、項数を保ったかをPythonで別に求める。Goでは全短行と境界長、固定値、乱数、符号付きの両極値で検算する。QEMUの正順と逆順で全出力、表の読み書き、追加確保0を照合する。さらにRAM計測用イメージをQEMUで全件検査した上で実機に送る。

初代Zero上で、左を圧縮済みの状態からの積を主に比較する。右を準備する時間は毎回含む。左の変換費も別に測り、`tuned/aligned book/tuned window/signed stagger/tuned stagger/index stagger/word4 endpoint/stagger` は左の変換1回と積1、2、4、…、128回の推計合計も出す。USBの転送時間と検査は除く。解釈は[従来の2系列、各4巡×正逆2対、2種類の時計と5%保留の規則](2026-12-27-zero-extensions.md)を守る。入力の中から都合の良い結果だけを取り出して高速としない。
