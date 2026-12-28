# 和を開いて1語で読めるようにする価値を測る

[前回の42入力](../results/zero-ram/ribbon/README.md)では、短い行の長さをそろえるために和を一部開く `expand` に、積の時間を短くする効果があった。全体を準備し直すのに費用がかかった。ここでは初代Zeroの1コアで、左を作る時間を削れるか、実行命令数が増えても4項を1語にすると速いかを調べる。

## 共通の条件

[従来の左と右](../results/row-order/thread/cases.csv)に同じ列の対を使う。左は二値128列、右は符号付き8ビットの4列で、左の元の項数 $T$ をヒントにする。初期値を含む右表は最大2 KiB、行順は固定。右表の作成、走査、全要素の出力を毎回行う。左の準備中の累積確保と、完成後に保持するバイト数・実際に使うバイト数を区別する。独立な未知入力として数えない。`thread` は実機の2系列目を取得中で、以下の新しい方式の実測値はまだない。

- 比較元は `dense index word4 word-rot sized choose cross greedy expand reed bridge`。`expand` は全体の走査命令を最小化する。`reed` は32行内で、`bridge` は区画境界を越えて、先頭から同じ長さか同じ内容の行を選ぶ。
- `free one bank` は32行ごとに長さを選んで直接保存する。`free` は各区画の走査命令を最小化する。`one` は1行につき1個まで和を開く。`bank` はまず `free` を試し、ここまでの累積バイトが元の行数と項数の和を超える区画だけ `one` でやり直す。32行を再利用するため、やり直しでも入力を読み直さない。`bank` は `expand` より準備が速く、積の差は5%未満と予想する。費用の小さい `reed` からの回収は別に判断する。
- `price round8 round` は区画の長さを同じにし、[実測から決めた単価](../docs/UNFOLD_COST.md)を使う。通常行の幅を $t=4q+r$ とし $P=24+28q+12r$、同幅 $n$ 行を $L=30+n(31q+12r)$、行をまたぐ1語読みを $X=30+31nt/4$、反復を $R=30+31q+12r$ とする。右表や出力数に共通の分は省いた予測値。`price` は元の共通幅の最小値だけを比較。`round8` はさらに3→4、7→8を許す。`round` は通常行でも11→12から123→124まで同じ変更を許す。いずれも番号が3個余って、かつ和があれば1個を開いて1語にする。
- `pad3 pad7 pad` は動的計画法を使わず、散布した直後に同じ操作を幅3のみ、3と7のみ、123までの対象全てで行ってから `reed` と同じ規則で区切る。元の幅が異なる行がそろう場合も、一致していた幅が崩れる場合もある。`round/round8` は8項を超える通常行だけの差になる。`pad/pad7` にも同じことが言える。両者で速度差の符号がそろうかを調べる。項の順は従来通り昇順、最大の番号の和から開く。

## 観測したい量

主要な事前比較を `free/expand one/free bank/free bank/one bank/reed bank/bridge bank/sized price/free round8/price round/round8 round/free round/expand pad3/reed pad7/pad3 pad/pad7 pad/reed pad/round pad/bridge bank/index bank/word4 bank/word-rot bank/choose pad/sized pad/word4` に固定する。積・準備を分ける。1回の準備と1〜128回の積、[共通の探索を含む感度分析](2026-12-28-search-envelope.md)は `free/expand one/free bank/free bank/one bank/reed bank/bridge bank/sized price/free round8/price round/round8 round/expand pad/reed pad/round pad/bridge bank/index bank/word4 bank/word-rot bank/choose pad/sized pad/word4` の対に限定する。全42件と公開14件を区別し、Zeroでの測定は[従来の条件](2026-12-27-zero-extensions.md)に合わせる。各2系列、正逆各2対、4巡。時計、順序、巡を含む判定と5%幅を守る。ホストの負荷による測定差を、Zeroの積の時間に混ぜない。USB転送は除く。

追加で `round/round8` と `pad/pad7` の対象行数を $b$ として、走査命令の差が正確に $4b$ 増え、表の読取りが $8b$ B増え、予測費用が $8b$ 減ることを確かめる。実測サイクル差は各入力の `(変更前−変更後)/b` と、区分ごとの合計差÷合計対象行数を併記する。$b=0$ は同一データの対照。実測の判定には対の規則を使い、差の割り算だけで勝敗を付けない。重みを決めるために使った公開14件について、新しい対照での結果と学習時の再現を混同しない。
