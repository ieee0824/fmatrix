# 行ごとに違うペアを、一つの表から取る

2026年12月26日。5方向から先行研究を調べ、さらにグラフ理論・整数列の符号化・ARM64の3方向を掘り下げた。ここでは、何を既存の研究から借り、どの仮定を変え、その結果どんな検証を追加したかを区別する。

左辺は128列の二値行列で、各行の1はちょうど16個ある。右辺は128行4列の符号付き8ビット整数。左の1が付いた位置に対応する右の16行を足せばよい。あらかじめ2行ずつの和を置いた表があれば、例えば6ペアと4個の単独項、計10回の参照で済む。右辺を取り替えるたびに表を作り直す。行列を特定のモデルや学習済みの分布に限定しない。

## 1. 部分和の選択は既にマッチングで扱われている

| 文献 | 何を選ぶか | 今回への含意 |
|---|---|---|
| [Porter・Wootters、定義10、補題11、定理12](https://arxiv.org/pdf/2102.01730#page=7) | グラフの各出力ごとに、その出力に使える中間和を超辺とし、頂点を共有しないものを選ぶ。 | 1段の2項和に限ると、ある行の16列が誘導するグラフ上のマッチングになる。この帰着自体には先例がある。 |
| [Bilgili・Yurdakul、III節、図2](https://arxiv.org/pdf/2303.16106#page=2) | 疎な定数行列で複数の行に現れる列のペアを選び、共通部分式を再利用する。 | 何度も使う左辺を先に調べる時間と、実際に省ける加算を別に数える。 |
| [GraphACT、3.2節、算法1〜3](https://hanqingzeng.com/publication/graphact/GraphACT.pdf#page=4) | 同時に現れる頂点の重み付きグラフで貪欲にマッチングを作る。 | 同じ列が行によって別の相手と組める条件と、全体で一つに固定する条件を区別する。 |
| [Ferragina ら、文法圧縮行列積](https://arxiv.org/pdf/2203.14540#page=11) | RePair で隣接する繰り返しを階層化し、対応する中間結果を再利用する。 | 今回は補助ノードを再帰的に組み合わせず、任意の入力で参照回数を一定にする。 |
| [Nagahara ら、3.2.2節](https://arxiv.org/pdf/2612.22645#page=5) | ビットに分けた重みの中で、再利用への寄与が大きい組を窓ごとに選び、専用キャッシュの容量までまとめる。 | キャッシュを意識した2項和の選択で特に近いプレプリント。今回は表の内容を全行で固定し、どの組から選ぶかで先頭部分の利用を増やす。 |
| [BiQGEMM、式5と図6〜7](https://arxiv.org/pdf/2005.09904#page=5)・[T-MAC、算法1](https://arxiv.org/pdf/2407.00088#page=5) | 低ビットの重みのパターンから現在の入力に対する部分内積を引く。 | 表作成を積の外に追い出すと性能を過大評価する。今回も右辺ごとに表を全件作る。 |

**加算だけで比較する場合。** 行数 m、1行のペア数 p、表の件数 L とする。右辺1列で、最初の項を初期値に使えば、直接は15m回、表を使うと L+(15−p)m 回。加算を省けるのは pm>L のときである。5ペアは222行、6ペアは263行、7ペアは382行、全ペア表を使う8ペアは1,017行から。命令数には番号の復元や読出しも入る。時間には表の配置、キャッシュ、依存関係が影響する。[QEMUでの6ペアの逆転点](../../results/row-order/groups/quota/README.md)は展開した直接加算に対して503行だった。

## 2. どの16列でも保証するという条件

[Liu・Yu](https://doi.org/10.1016/S0012-365X%2800%2900328-9) が導入し、[Jin・Yan・Yu が定義と定理1.2を紹介した条件](https://arxiv.org/pdf/math/0609756#page=2)は、頂点を削除した残りでどれだけマッチングが必要かを表している。列数 n、行に現れる列数 d、ペア数 p の場合は (n−d,0,d−2p)-graph に一致する。8ペア単独の最小辺数は [Zhang らの定理2.2](https://arxiv.org/pdf/1707.07288#page=3) で達成できる。

[次数和の定理](https://arxiv.org/pdf/math/0410218#page=6)と[本の大きさの不等式](https://arxiv.org/pdf/math/0405080#page=4)は、補グラフのクリークに共通する隣接点を調べるために使える。[Simonovits の定理4.2](https://www.renyi.hu/~miki/Turan2013W.pdf#page=18)には十分大きい頂点数での一意性がある。[Li・Liu・Zhang の定理1.4](https://arxiv.org/pdf/2508.14366#page=3)も一般化した本を扱う。[Yu・Li の定理1.4](https://arxiv.org/pdf/2508.07533#page=3)は完全多部グラフ以外に対象を絞る。これらの漸近的な記述から128列での結論を読み取ることはできない。

今回の[有限サイズの証明](../PAIR_QUOTA_EXACT.md)では、最小次数の頂点の閉近傍を除き、残った2組に本の不等式を使った。[切断辺を重みで数え直した証明](../PAIR_QUOTA_BOOKS.md)は6ペアで124列以上の最小性、1〜7ペアで128列以上の最適グラフの一意性を示す。結果として最小7ペア表を先に固定して8ペアまで延ばすと、全8,128件が必要になる。

## 3. 昇順という条件に何ビットの価値があるか

[Ottaviano・Venturini の Partitioned Elias-Fano、4節](https://pages.di.unipi.it/rossano/assets/pdf/papers/SIGIR14.pdf#page=4)にある高位と低位の分離、[Claude・Navarro の RRR の説明](https://dcc.uchile.cl/~gnavarro/ps/spire08.1.pdf#page=3)にある1の個数を固定した順位表、[Ruskey の式4.10](https://page.math.tu-berlin.de/~felsner/SemWS17-18/Ruskey-Comb-Gen.pdf#page=87)を手掛かりにした。単独4列の上位3ビットを hᵢ とすると、hᵢ+i は0〜10の相異なる4個になる。上位が330通りとは、この11ビット中の4個の1の選び方である。[Stream VByte の4節・図4](https://arxiv.org/pdf/1709.08990#page=6)は、制御情報を別に並べ、複数の整数をまとめて展開する。

[Franceschini・Grossi の2.1節](https://pages.di.unipi.it/grossi/PAPERS/jfit.pdf#page=5)には、異なる2要素の並び順に1ビットを持たせる手法がある。今回は整数加算の順序を変えられるので、2組の比較と空き1ビットで、単独4列のうち64未満の列数を持たせた。[表を使う方法と順序を使う方法の比較](../../results/chain-row-eleven-native/README.md)では補助表をなくせたが、比較と復元の命令が増えた。

[Pătraşcu の補題3](https://people.csail.mit.edu/mip/papers/succinct/succinct.pdf#page=4)は情報を固定幅の語と範囲の小さな残りに分ける。今回は6ペアの上位をまとめ、状態数に応じて区画を割り付けた。[区画と復元の検算](../../tools/row_ten_bound.py)では二分探索を使わず、35万8,995通りを2種類の表で復元する。[RecSplit](https://arxiv.org/pdf/1910.06416#page=1)の最小完全ハッシュは既知のキーから番号を得る方向であり、番号から列を得るための情報を別に要する。

## 4. SIMDで列を分類し、汎用レジスタでペアを取り出す

[simdjson の ARM64 実装](https://github.com/simdjson/simdjson/blob/master/include/simdjson/arm64/simd.h#L116-L135)は比較結果に各桁の重みを付けて足し、マスクに変える。[Langdale・Lemire の3.1.1節、図3](https://arxiv.org/pdf/1902.08318#page=7)では、連続した1の始点の奇偶と桁上がりを使う。[今回の変換](../../internal/indexpanel/local_arm64.s)は、列を半区間の番号に変える TBL と TBX、比較、ADDP の後に、左右の連続区間で選ぶ向きを変える。汎用レジスタでは RBIT、CLZ と最下位ビットの消去で位置を取り出す。

[NEON マイクロカーネルの研究、4.2節、Listing 8・9](https://link.springer.com/article/10.1007/s11227-024-05955-8)ではループの展開と次のロードの先行を別に示している。[Apple の CPU Counters の解説](https://developer.apple.com/videos/play/wwdc2025/308/)と照らすと、同じ行の ADDP から汎用レジスタへ渡す経路には依存がある。今回の時間だけから、二種類の実行器が同じサイクルで動いた割合は分からない。

## 5. 初代Zeroで想定するデータキャッシュ

[ARM1176JZF-S の仕様7.2.1節](https://documentation-service.arm.com/static/5e8e294efd977155116a6ca3#page=375)には、読出しでのみ新規のラインを割り当てること、擬似乱数またはラウンドロビンによる置換が記載されている。[制御レジスタの RR ビット](https://documentation-service.arm.com/static/5e8e294efd977155116a6ca3#page=178)と[ライン長・構成](https://documentation-service.arm.com/static/5e8e294efd977155116a6ca3#page=154)も確認した。

この調査を受け、書込み時にも割り当てる従来の LRU を対照に残し、[全てのアクセスを記録して再生する実験](../../results/row-order/groups/quota/locality/README.md)を加えた。16 KiBという容量、乱数列、置換カウンタの更新時点、空の状態から始めることはモデルの選択である。[QEMU の命令数に関する説明](https://www.qemu.org/docs/master/devel/tcg-icount.html)のとおり、実時間の推定に使っていない。

## 6. 円周の2択と、上位の桁の圧縮

[Gallai の区間の定理](https://publications.mfo.de/bitstream/handle/mfo/3583/OWR_2017_19.pdf?isAllowed=y&sequence=1#page=60)から、互いに交わらない未収録ペアの最大数を、全ての未収録ペアを刺す点の最小数に置き換えられる。この性質を使ったのが、[昇順で隣り合うペアに固定した場合の90ビット下限](../ADJACENT_PAIRS.md)である。

[Zhang らの定理2.2](https://arxiv.org/pdf/1707.07288#page=3)にある Harary グラフを使えば、8ペアだけに必要な7,232辺を達成できる。今回の[円周上の表](../CIRCULAR_PAIRS.md)は同じ辺数で、入力の昇順に沿う二つの交互配置から選ぶ。追加した64辺は [Dalfó・Fiol の chordal ring](https://www.mdpi.com/2073-8994/16/9/1135) の弦と一致する。グラフを辞書式積として見ると、[Bai らの定理2.2・2.3](https://cfc.nankai.edu.cn/_upload/article/files/82/f7/9b26e5e44864af9b3068dc2e4f43/08cd8efb-828a-4907-865f-e5bfc266df77.pdf#page=3)が頂点削除後の完全マッチングという点で関連する。二つの向きから1行ずつ定数個の比較で選べることは、距離の和と偶奇で直接示した。

[NIST DLMF、式26.9.5](https://dlmf.nist.gov/26.9.E5)の整数分割を合計28以下で数え、0で埋めると、[上位の8個の桁の候補](../QUARTET_LOOKUP.md)を数えられる。その順位を8項の和として計算し、辞書を二つ引くためのタグと、下位バイトの順番を求めた。整数分割の数え方と、今回のタグの構成や圧縮時間の測定は区別する。

## 7. 実際に使う距離の選別

小さい行列の追試がきっかけで、対角線記憶方式と、二択から必要な項目を選ぶ方法を追加で調べた。[Fukaya らの3.3〜3.4節](https://arxiv.org/pdf/2105.04937#page=4)は、非零を含む対角線をまとめて保存する DIA と、密度により CSR と使い分ける HDC を扱う。[図14〜16](https://arxiv.org/pdf/2105.04937#page=10)には行のブロックごとに選ぶ方式もある。今回の[距離ごとの選択](../../experiments/2026-12-26-circle-bands.md)は、右辺のペア和を並べた仮想的な正方表の循環対角線に適用したもの。採用した対角線の中では、参照されない和も作る。[Nagahara ら](https://arxiv.org/pdf/2612.22645#page=5)のように頻度で個々のペアを選ぶ操作とは粒度が違う。

各行の向きを表す変数を消す手順は [Davis・Putnam、4節の規則III](https://web.stanford.edu/class/cs357/DP60.pdf#page=10)で説明できる。結果が正のリテラル二つの節になると、[Porschen・Speckenmeyer、4節](https://kups.ub.uni-koeln.de/54908/1/zaik2007-534.pdf#page=5)が述べる単調な最小重み2SATと重み付き頂点被覆の対応を使える。今回の重みは、通常の始点128件と、偶数だけの64件が必要とする容量の比から定めた。

## 今回の位置付け

部分和の共有、行内マッチング、表引き、順位符号、要素の順序で情報を保持する考え方には先例がある。今回の五つの調査方向から実験や導出に結び付いた点をまとめる。

| 調べた分野 | FMatrixで検証したこと |
|---|---|
| 疎行列積・共通部分式 | 平均的に再利用する頻度に加え、[未知のどの16列にも同じ参照回数を保証できる表](../PAIR_QUOTA.md)を調べた。 |
| グラフ・マッチング | [128列での最小件数](../PAIR_QUOTA_EXACT.md)、[6ペアで124列以上に通る証明](../PAIR_QUOTA_BOOKS.md)、[円周上の2択に限定したときの偶奇の違い](../CIRCULAR_PAIRS.md)を導いた。 |
| 昇順列・整数圧縮 | [上位の桁の候補10,660通り](../QUARTET_LOOKUP.md)を調べ、左を10 Bにしたときに必要な復元表と時間を実測した。 |
| SIMD・汎用レジスタ | [位置の変換](../../results/chain-row-lookup-series-native/README.md)と[積の中での参照](../../results/chain-row-quartet-native/README.md)を分けた。表の項目を4 Bから8 Bに広げる方が速い条件があった。 |
| ARM1176・L1 | [先頭756件への参照を増やす選択](../../results/row-order/groups/quota/locality/README.md)を試し、[始点をまとめる幅](../CIRCLE_FRAGMENTS.md)によってメモリと命令数の優劣が逆転する条件を求めた。 |

追加で調べた対角線形式のうち、B-DIA のようにブロックごとに使う対角線を選ぶ方法は、始点を区間に分ける考え方にも近い。ここでブロック化した対象は、右の値が変わるたびに生成するペア和の表である。左の各行から取り出す8件は区間を詰めた後の番号で直接引く。この条件まで同じ実装を今回の調査では確認できなかった。先取性は断定できない。上記各論文の実装との直接ベンチマークは行っていない。
