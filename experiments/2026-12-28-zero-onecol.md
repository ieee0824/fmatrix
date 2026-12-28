# 初代Zeroで毎回右が1列しか届かないときの積

[前の56件](../results/row-order/narrow/cases.csv)の左と符号付き8ビットの右をそのまま使う。右4列を転置して、128 Bの別々のベクトル4本とする。独立した1列ずつの計算を4回含むものを実験の1単位とする。正解も同じように並べ直して32ビット整数の全要素を調べる。アプリの入出力は1本ずつ連続した配列で、USBやホストでの転置は速度に含めない。4本同時に届かないと使えない対照を区別する。

- `dense` は[INT8の4行単位](../docs/TRIT_DENSE_ONE.md)。`raw` は従来の符号別の列番号列に新設した1列の読み方。1行2 B＋非零1個1 Bであり、密な入力では無圧縮より大きい。
- `one` は[固定幅の三値表](../docs/TRIT_ONE.md)。全要素が±1のときだけ符号用の読み方にする。`few` と `fewopt` は[行ごとに三つの読み方を切り替える](../docs/TRIT_FEW.md)。後者は表を1度作る費用を含む静的命令数の予測で選ぶ。
- `pick` は `one` と `fewopt` のうち、積の内部の予測命令数が少ない方を実行前に全行から決める。同数なら左の短い方を選ぶ。`sample` は高々8行、各区間の中央を使って判断し、選んだ方式で全行を符号化する。どちらも左の保持量は32 B/行以下、作業表は最大2 KiB。選択の処理は準備に含め、選ばなかった方の左は作らない。
- `padraw` と `padfive` は既存の4列積を右3列をゼロにして毎回呼ぶ。`batchraw` と `batchfive` は**例外的に4列を同時に使う**。同時に使える場合の参考対照で、右の並べ替えと出力の分離を積に含める。これら4方式には元の作業表に加えて右512 Bと出力16m Bの領域が必要。`five` の付く方式は5項を1 Bで持つ既存の26 B/行版。

全56件を開発で扱う。以前の `hold` も今回の未見入力には数えない。`onecol` の入力に左の圧縮先や選択のヒントは渡さない。命令数の予測は実行時間を保証しない。以下の再利用回数は上記の単位の個数なので、右のベクトル本数では4〜512本に相当する。

## 先に決める対照

全11方式の順序は `dense raw one few fewopt pick sample padraw padfive batchraw batchfive`。左記の候補と右記の基準のそれぞれで、準備と、右を読み直し最後の出力を書き終えるまでの積を別々に比べる。ホストの探索、検算とUSBの転送は除外する。QEMUではARM命令数と領域ごとの読書き量を正逆の順に検査し、実機の時間と区別する。

- 積と準備の比較は `raw/dense one/dense few/dense fewopt/dense pick/dense sample/dense fewopt/few fewopt/one pick/one sample/one pick/fewopt sample/pick pick/raw raw/padraw one/padfive pick/padraw pick/padfive batchraw/raw batchfive/one batchraw/pick batchfive/pick`。
- 準備1回と積1〜128回の合計は `pick/dense pick/raw pick/one pick/fewopt sample/pick sample/dense raw/padraw one/padfive fewopt/few batchraw/pick batchfive/pick`。

全出力を照合した上で、初代Zero用のRAMイメージで全入力をQEMU再生し、ハッシュを固定してから実測する。実機は既存の正逆の対と4巡、独立の2系列、時計異常時のみ追加2系列、5%の判定幅を維持する。
