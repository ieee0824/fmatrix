# 右と掛ける前に、一度の転置で列の和の番号まで作れるか

[4項読み](../results/row-order/quads/README.md)は、学習済みの列の組を使うと、2項読み `early` より積の命令数を公開14入力全てで減らした。番号の並べ替えを含めると、準備に費やした分を取り戻す回数は命令数の中央値で41回になった。[列の展開に絞った対抗案](../docs/ARBORED_PIPE_RIVAL.md)を元に、左を読むところから変える。前回QEMUと `arbor` 実機の結果を確認済み。`bias` は実機取得中、`tiles quads` はまだ実機に載せていない。この入力集合での継続的な探索として記録する。

## 入力と出力をそろえる

[既存42行列](../results/row-order/arbor/cases.csv)をそのまま使う。左は128列の0か1、右は符号付き8ビット4列、出力は32ビット整数。初代Zeroの1コア、OSなし。`center` と同じ反転列と最大127個の正の2項の組を使う。追加する左の生成法は全て [`jump`](../internal/indexpanel/quads_arm.s) と同一の圧縮列を生成し、同一の積を呼ぶ。保持する左は1行1 Bと項あたり1 B、行列ごとに17 Bと対ごとに2 Bと0〜3 Bの整列。右表の上限は初期値込み2,048 B。

- 対照は `dense index word4 word-rot early jump choose tile-jump`。`early jump` は既存の手順で左を作る。`choose tile-jump` は8列の形を機上で選ぶ。ホストの探索は必要ない。
- `scalar` は32行ずつ、正の列だけを処理するGo版。1ビットへの一括圧縮、負の項の管理、従来の行番号中間列を作る段階を通さない。`stripe` は最初の検査と転置をARMの4列単位に替える。
- `block` はさらに2項の組み合わせ、各行への番号の列挙、整列した前端と端数を置く後端への転記もARMで行う。`sweep` は転置の入力読取を16列ずつに広げ、複数レジスタをまとめるロードと一時保存を交換する。仕上がりは同一。
- 上の4案は仮配列を用意してからちょうど必要な大きさの配列にまとめる。列ごとに多数側を引いたとき、学習元での残る項数は初め高々 $64m$。使った対はそれぞれ11回以上の置換なので最終的な項数は $T\le64m-11d$。ここで $m$ は行数、$d$ は採用した対の数。別の左でこの見積もりを超える場合も、範囲外に書く前に検出して再試行する。
- `twice` は `block` と同じマスクで先に個数だけ数え、2回目に確定した配列へ直接書く。`sized` は別にホストで `center` を設計している途中で得られる4 Bの $T$ を予約のヒントにする。これは行別の長さも、出力も渡さない。合わない場合にも正誤は変わらない。比較の際は、正しいヒントを渡した入力だけであることを明示する。
- ストレージを変更せずに既存のフレームと区別する。補助領域1,088 Bのうち先頭4 Bを予約ヒントに、従来と同じ位置に `center` を置く。同じフレームから読む他の方式はヒントを見ない。計測範囲はZeroの検査・変換・積。ヒントの計算を含むホストの探索時間はここに加えない。

## 判定

主要な対比は `block/jump sized/block twice/block stripe/scalar block/stripe sweep/block scalar/jump sized/early sized/index sized/word4 sized/word-rot sized/choose sized/tile-jump sized/dense block/early block/choose block/word-rot`。いずれも変換と積を分けて測る。`block/jump sized/block twice/block sweep/block sized/early sized/index sized/word4 sized/word-rot sized/choose sized/tile-jump block/early block/choose block/word-rot` は変換1回と積1、2、4、…、128回の両系列の比較も残す。準備の確保量、最終的な保持量、右作業表、スタック上の作業領域を区別する。

0〜128項、0、1、31、32、33行などの境界、転置の単一ビット、不正入力、少な過ぎる・多過ぎるヒント、再利用時に反転列が合わない入力、出力や作業領域の前後を検査する。既存の3種類のバイト列のうち `jump` と完全一致を確かめる。QEMUで全42入力を正逆両順で照合し、RAM用の実行イメージも転送経路と復旧を含め検査。[従来の時計の条件](2026-12-27-zero-extensions.md)で4巡×正逆各2対を独立2系列、5%の幅と順序に対する一貫性を満たすときだけ勝敗を付ける。USB転送と照合は含めない。
