# 三値行列の左の番号を1バイトに縮めてどこまで残せるか

初代Zero、単一コア。三値128列×符号付き8ビット4出力の整数積。[gray](2026-12-28-zero-gray.md) と同じ56フレームを用いる。次の3つの仮説を同一条件で比べる。

1. 右に置いた列の辞書の番号を2 Bから1 Bに変える。列の和差を作る指示、辞書の中身と順序は同じ。右の表に256項を超えて置くときは256項ごとに行の列挙を分ける。短い番号を使う効果と、表を分ける損失を測る。
2. 疎な行には符号付きの番号列、長い行には256ビットの表現を使って、最長の行も32 B以内にする。元の行を直接表す場合と、前の出力を使う場合を比べる。前の出力は `ref2` と同じ候補距離を受け取り、使うかどうかはデータから決める。
3. 5桁の三値を全て列挙しても243項なので1 Bで指定できる。128列なら5桁が25個、3桁が1個で1行26 B。表を小さくすると走査が増え、途中結果がかさむ。4桁の巡回と3桁の絶対番号・差の両方に対して調べる。

`gray` の結果を見た上での追試である。右の表の上限は確保量で2 KiBまたは4 KiB。左の保持本体を `26m`、`30m`、`32m` B以内に制限する場合と制限しない場合を比べる。`m` は行数。最大行と総量を区別する。前回までの方式のみ、今回の8案のみ、全てに分け、候補がない場合は空欄。左の情報だけで導いた積のカーネル命令式で選ぶ。同点は掲載順の先頭。実行結果と照らし、選択を外した率と損失も調べる。

## 先に決める対照

全27方式の順序は `dense csr raw ref2 ref4 mix2 mix4 tile2 tile4 skip2 skip4 walk2 walk4 delta2 delta4 tri2 tri4 tdual2 tdual4 byte2 byte4 bytedual2 bytedual4 escape escaperef five2 five4`。左記の候補と右記の基準のそれぞれで、準備と、右を読み直し最後の出力を書き終えるまでの積を別々に比べる。ホストの探索、検算とUSBの転送は除外する。QEMUではARM命令数と領域ごとの読書き量を正逆の順に検査し、実機の時間と区別する。

- 積と準備の比較は `byte2/tile2 byte4/tile4 bytedual2/tdual2 bytedual4/tdual4 byte2/byte4 bytedual2/bytedual4 bytedual2/byte2 bytedual4/byte4 byte2/skip2 byte4/skip4 byte2/walk2 byte4/walk4 byte2/raw byte4/raw escape/raw escaperef/raw escaperef/escape escaperef/ref2 escaperef/ref4 escape/skip2 escaperef/skip2 escape/skip4 escaperef/skip4 escaperef/mix2 escaperef/mix4 escaperef/byte2 escaperef/byte4 five2/five4 five2/walk2 five4/walk4 five2/delta2 five4/delta4 five2/tri2 five4/tri4 five2/byte2 five4/byte4 five2/tile2 five4/tile4 five2/escaperef five4/escaperef five2/raw five4/raw byte4/dense byte4/csr escaperef/dense escaperef/csr five4/dense five4/csr walk2/walk4 skip2/skip4 tile2/ref2 tile4/ref4 tile2/raw tile4/raw`。
- 準備1回と積1〜128回の合計は `byte2/tile2 byte4/tile4 bytedual2/tdual2 bytedual4/tdual4 byte2/byte4 bytedual2/bytedual4 bytedual2/byte2 bytedual4/byte4 byte2/skip2 byte4/skip4 byte2/walk2 byte4/walk4 byte2/raw byte4/raw escape/raw escaperef/raw escaperef/escape escaperef/ref2 escaperef/ref4 escape/skip2 escaperef/skip2 escape/skip4 escaperef/skip4 escaperef/mix2 escaperef/mix4 escaperef/byte2 escaperef/byte4 five2/five4 five2/walk2 five4/walk4 five2/delta2 five4/delta4 five2/tri2 five4/tri4 five2/byte2 five4/byte4 five2/tile2 five4/tile4 five2/escaperef five4/escaperef`。

全出力を照合した上で、初代Zero用のRAMイメージで全入力をQEMU再生し、ハッシュを固定してから実測する。実機は既存の正逆の対と4巡、独立の2系列、時計異常時のみ追加2系列、5%の判定幅を維持する。
