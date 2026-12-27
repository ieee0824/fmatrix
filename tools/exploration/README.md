# 小さい辞書で二値行列と整数の積を取る

基本例は128列中16位置を選ぶ二値行と、符号付き8ビットの右4列。数式は、どのような左行を許し、何を1項として持てるかで結論が変わる。下限を引用するときはこの二つの条件を一緒に読む。検算用のプログラムは速度比較用のカーネルとは分けた。

## 第17回の相互検討

[12月27日の中間報告](../../experiments/2026-12-27-rival-checkpoint.md)に6人の提案と検算をまとめた。二つの語を足す[239語の下界](../../docs/TWO_READ_239.md)、[記録の探索を前後から行う方法](../../docs/ROUTES.md)、[重みごとの表の幅と任意の区切りでの下界](../../docs/COLEX_NESTED.md)を扱う。

## 単独・ペア・3項の非重複分割

- [区画の幾何と3項和](triples/README.md)、[均等な区画](triples/BALANCED.md)、[等号](triples/EQUALITY.md)、[安定性](triples/STABILITY.md)、[符号付き拡張](triples/SIGNED.md)。実験への接続は[7参照と8参照の境界](../../docs/TRIPLE_LIMITS.md)。
- [色ごとに使う表を分ける](triples/MODES.md)。一度に置く件数、右が変わるたびに作る件数、行を元順に戻す費用は別々に数える。

## 連続区間で覆える行とその他の制約

- [24個の窓から穴を引く](windows/README.md)、[正負の符号](windows/SIGNS.md)、[必要な入力行数とゲスト命令数](../../docs/WINDOW_LIMITS.md)。
- [左の固定長ビット数](bits/README.md)と[改良](bits/REFINE.md)、[列の並べ替え](columns/README.md)、[右行列の読出し下限](streams/README.md)。独立した任意行、複数行の共有、並べ替えを許す例を混同しない。

## 3組の相互検討

| 競った点 | 片方の提案 | 相手からの検討 | 合流した点 |
|---|---|---|---|
| 7参照のまま表を減らす | [二分した円](rivals/build/README.md) | [列ごとのペアの下限](rivals/graph/NOTES.md) | 直線の内部からペアを消す反例を利用。別々の2範囲で11,977件が最小 |
| 1枚で処理するか段階的に作るか | [7回以下になる行の割合](rivals/one/ONE.md) | [新旧を一時的に重ねる切替](rivals/modes/TRANSITION.md) | 残数3がつなぐ成分の奇偶を検算。固定幅の一部だけ狭い欄にする |
| 左4 Bの復元と右の部分和 | [4組の位置と距離の同時復元](rivals/codec/README.md) | [両端の部分和を合わせる](rivals/table/README.md) | [折返しの反例と補正](rivals/table/EXCHANGE.md)。左の復号表も含めて比較 |

[比較計画](../../experiments/2026-12-26-rivals.md)。研究メモに挙げた代案全てを実時間測定したわけではない。部分和の事前計算そのものは既知の発想で、例えば [T-MAC の Algorithm 1](https://arxiv.org/pdf/2407.00088#page=5) は小区画で全符号パターンを事前に作る。[RegLUT](https://arxiv.org/abs/2612.08817) は三値の重みを扱うバッチ計算で、部分和をレジスタに保つコストに着目する。本実験では右が変わる度の構築、左のバイト数、読出し、行の復元を分けて比べている。上の構成を世界初と主張する調査ではない。

## 第2段階で相手の条件を緩めた結果

- 同じ右表7参照で、[任意ペアの下限11,244件](rivals/second/graph/NOTES.md)と、[区画間を型単位で選ぶ二重分割で11,977件が最小](rivals/second/build/README.md)を得た。後者で達成した構成を[実測](../../results/chain-row-split-native/README.md)した。任意ペアの場合に最適かは未確定。
- [12小組での別の3項構成](rivals/second/one/CYCLES.md)は閉路21種類を調べた。[切替を伴う2モード](rivals/second/modes/TWO.md)と[3モード](rivals/second/modes/THREE.md)は、出力順を戻す情報も考慮する。表が1枚のときに必要な量と、複数の表で同時に必要な最大量は異なる。
- [等間隔の基点から右の複数の番号を復元する](rivals/second/codec/README.md)案を[15方式の比較](../../experiments/2026-12-26-offsets.md)に採用した。[半分だけの表を使う案](rivals/second/table/README.md)は[補正項と符号の実装手順](rivals/second/table/IMPLEMENTATION.md)も用意した。件数の最適性を述べるのは個別の辞書制約下に限る。

### 再検算の入口

プロジェクト直下で `python3 -B tools/exploration/verify.py` を実行すると、各Python検算を別々のプロセスで順番に実行する。`--cpp` を付けるとC++17による順位の検算と閉路探索、`--all-rotations` では順位の検算を全128開始位置に広げる。コンパイラは `--compiler clang++` などで指定できる。全て実速度を測る作業から分離する。有限個の条件の検算と任意入力での証明の違いは各研究メモに記した。

## 第3段階の共同検討

- [7参照での閉路の分類](rivals/third/one/ADAPTIVE.md)では3項を選び直しても、12小組の制約下で11,977件が最小。[個別のペアを加える試み](rivals/third/build/README.md)はその表を改善するのに必要な変更の条件を示し、[非隣接点による証明](rivals/third/graph/NOTES.md)と[端点の条件](rivals/third/graph/SHORT.md)は6区画の自由なペアに対する下限を11,328件まで上げた。[二つの範囲の違い](../../docs/SPLIT_LIMITS.md)に注意。
- [使う和だけを作る](rivals/third/table/README.md)担当と[3参照の半表を使い回す](rivals/third/modes/README.md)担当が、隣接する二つの半表の寿命を交換した。[左に保持する作り方を含めた容量](rivals/third/table/VARIANTS.md)、[同時に置く全表の条件付き下限](rivals/third/modes/BOUND.md)、[加算だけでの案](rivals/third/modes/POSITIVE.md)がある。
- [16行を48 Bか52 Bで保存する](rivals/third/codec/README.md)案は、[14段で順序を戻す情報量](rivals/third/codec/MODES.md)も調べた。選別表と16行符号の[実測用の設定](../../experiments/2026-12-26-used.md)と[追加の40入力](../../experiments/2026-12-26-transfer-local.md)では、左のデコーダや右表のために必要な計画も計上している。

`python3 -B tools/exploration/verify.py --go --all-rotations` はPython、独立したGoの16行符号、全128開始位置のC++検算を実行し、閉路探索のログと保存版の一致も調べる。
## 第4、第5段階の共同検討

- [内部ペアも1件ずつ省ける12小組](rivals/fourth/one/INTERNAL.md)は、[異なる探索順](rivals/fourth/one/REVIEW.md)で追試した。[6区画の変更に必要な追加ペア](rivals/fourth/build/README.md)とは許す3項が異なる。
- [予約の流入](rivals/fourth/graph/INCOMING.md)を[行先の偏り](rivals/fifth/graph/NOTES.md)で補強した。[一般下限11,475件](rivals/fifth/graph/GENERAL.md)には[査読による訂正](rivals/fifth/graph/GENERAL_REVIEW.md)を反映。[カクタス](rivals/fifth/build/README.md)と[密な場合](rivals/fifth/build/REVIEW.md)の条件、残る502件の差を[同じ記号で整理](../../docs/SPLIT_LIMITS.md)した。
- [段番号の照合](rivals/fourth/codec/README.md)、[右表をさらに縮める分割](rivals/fourth/modes/README.md)、[使う開始位置の選択](rivals/fourth/table/README.md)から、[ピーク容量を固定した比較](../../results/chain-row-phases-native/README.md)と[開始位置が5種類の比較](../../results/chain-row-few-native/README.md)を作った。
- [定数と選択ビットで行を表す条件](rivals/fifth/codec/README.md)、[3参照](rivals/fifth/modes/BOUNDS.md)、[4・5参照](rivals/fifth/table/BOUNDS.md)の検討を合わせ、[基準列を省く式と丸めの境界](../../docs/PIVOT_LIMITS.md)を得た。`check_parity.py` と `check_multiplier.py` は有限不等式や復元範囲を調べる。任意の辞書に対する探索を行ったものではない。

## 第6、第7段階の共同検討

- [汎用レジスタでの符号操作](rivals/sixth/modes/README.md)と[SIMDでの丸め](rivals/sixth/table/README.md)を競わせた。[置換の影響](rivals/sixth/modes/PERMUTATION.md)、[符号を取る前の範囲](rivals/sixth/table/REVIEW.md)、[6 B記録の追試](rivals/seventh/table/README.md)、[先例](rivals/seventh/codec/PRIOR.md)、[境界試験の査読](rivals/seventh/one/REVIEW.md)を交換した。[演算と係数表](../../docs/SIGNED_SCANS.md)には、2行の係数の先頭が末尾1行の係数にもなる理由を記した。
- [1列以上を消す条件](rivals/seventh/graph/MULTI_PIVOT.md)と[組ごとの表の項数](rivals/seventh/build/MULTI_SHARE.md)を分けた。前者を任意の二値の行集合に適用し、[有理数の検査と16ビット積](../../docs/AFFINE_ROWS.md)に実装した。後者は表の設計を固定した場合の検算で、任意の行番号符号に対する下限ではない。
- 同じ担当者が[使用する組だけを置く案](rivals/seventh/modes/README.md)から、[全ての行に対応できる辞書](rivals/seventh/modes/UNIVERSAL.md)へ進んだ。20〜22列から16列を選ぶと、2参照で足りる。第8段階で[21列の2窓の幅を247に縮める案](rivals/eighth/modes/WINDOWS.md)を取り入れ、[2通りの計算方法](../../docs/HOLE_TABLES.md)で検算した。
