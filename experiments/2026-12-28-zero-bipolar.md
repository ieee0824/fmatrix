# 全要素が±1のとき、1ビット表と変位を持つ表を比較する

行列の幅128、右の4列は符号付き8ビット整数。左に0が一度も出現しない場合を切り出す。既存の `book-sign` 2件に加え、1、8、31、63、127、257、1,021、4,096行で、独立な符号、8個の符号の繰り返しに少数の逆転、直前の行からの少数の反転の3系列を作る。24件は新しい合成入力。合成データにおける行数・構造への依存と一般の三値の場合を明確に区別する。

4列の値を選ぶ方式は左に16 B/行、6・7列を選ぶ方式は20 B/行。右の表が2 KiBと4 KiBの場合に、表作成を含む積でどこから逆転するかを見る。前者が持つ情報量は各係数1ビットで、後者は番号を辿るために記憶量を増やす。右を一度固定する試験は含めない。列辞書と前行参照の比較も行い、メモリの小ささと速さを分ける。

## 先に決める対照

全18方式の順序は `dense raw ref2 ref4 tile2 tile4 byte2 byte4 walk2 walk4 mask2 mask4 five2 five4 signs42 signs44 signs672 signs674`。左記の候補と右記の基準のそれぞれで、準備と、右を読み直し最後の出力を書き終えるまでの積を別々に比べる。ホストの探索、検算とUSBの転送は除外する。QEMUではARM命令数と領域ごとの読書き量を正逆の順に検査し、実機の時間と区別する。

- 積と準備の比較は `signs42/signs44 signs672/signs674 signs672/signs42 signs674/signs44 signs42/walk2 signs44/walk4 signs672/walk2 signs674/walk4 signs42/mask2 signs44/mask4 signs672/mask2 signs674/mask4 signs42/five2 signs44/five4 signs672/five2 signs674/five4 signs42/tile2 signs44/tile4 signs672/tile2 signs674/tile4 signs42/byte2 signs44/byte4 signs672/byte2 signs674/byte4 signs42/ref2 signs44/ref4 signs672/ref2 signs674/ref4 signs42/raw signs44/raw signs672/raw signs674/raw signs42/dense signs44/dense signs672/dense signs674/dense walk4/five4 walk2/five2 tile2/byte2 tile4/byte4`。
- 準備1回と積1〜128回の合計は `signs42/signs44 signs672/signs674 signs672/signs42 signs674/signs44 signs42/walk2 signs44/walk4 signs672/walk2 signs674/walk4 signs42/mask2 signs44/mask4 signs672/mask2 signs674/mask4 signs42/five2 signs44/five4 signs672/five2 signs674/five4 signs42/tile2 signs44/tile4 signs672/tile2 signs674/tile4 signs42/byte2 signs44/byte4 signs672/byte2 signs674/byte4 signs42/ref2 signs44/ref4 signs672/ref2 signs674/ref4 signs42/raw signs44/raw signs672/raw signs674/raw signs42/dense signs44/dense signs672/dense signs674/dense`。

全出力を照合した上で、初代Zero用のRAMイメージで全入力をQEMU再生し、ハッシュを固定してから実測する。実機は既存の正逆の対と4巡、独立の2系列、時計異常時のみ追加2系列、5%の判定幅を維持する。
