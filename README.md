# FMatrix　圧縮したまま行列を掛ける

一般の長方形の行列積 **C = AB** で、入力を圧縮したまま計算するGoライブラリと実験記録です。FP32の差分、整数の混合差分、桁を詰めた整数の積を扱います。入力は行優先で渡すか、変化点から直接作れます。対応する方式では結果を1行ずつ受け取れます。

## 初代 Raspberry Pi Zero での実測

[12月28日の実測一覧](results/zero-ram/README.md)には、1コア・OSなしで行った22実験をまとめました。左の行列を一度圧縮し、右辺からの表作成と出力を毎回行います。速度比には左の変換とUSB転送を含めていません。

[公開14入力](results/zero-ram/corpus128/README.md)では二値128列を8列単位に分け、空の群を取り除き、最大3群をまとめて1バイトで参照しました。非零の位置を直接読む方式に対し、積は**中央値2.78倍、13件で速く1件で遅い**という結果でした。速かった13件で左の変換費も回収できるのは中央値80回目の積です。空の群を外して2群までまとめた方式と比べると、3群に増やす効果は5件で確認でき、残り9件は保留でした。

[表の間隔を変えた39件](results/zero-ram/hinge/README.md)では積の命令数が全く同じまま、中央値で約1.92倍になりました。一方、[番号の読み方を変えた27件](results/zero-ram/rotor/README.md)では、命令数を減らしても遅くなる条件がありました。[頻出する256語の選び方](docs/HOT_BOUND.md)、[未観測語を使える場合との比較](docs/HOT_GAP.md)、[正負の補正を別々に数えた追試](results/row-order/a32/README.md)は理論とQEMUでの検証です。初代Zeroでの速度は未測定です。

### 1行あたり2〜3項の初期実験

[128列のうち2〜3個が1になる18入力](results/zero-ram/paint/README.md)では、従来の直接加算が全件で最速でした。密な積に対する速度比の中央値は直接加算が13.13倍、2語を足す `paint16` が7.45倍。15,360行の整列例では、`paint16` の左と作業領域を合わせた容量は直接加算の26.4%です。8列ずつ表を引く方法は4列ずつより命令が少ないのに、実際には遅くなった例が10件ありました。[生データから再集計する手順](tools/zeroprobe/README.md)も掲載しています。

[同じ列を二つの表に入れる実験](results/chain-row-biaxis-native/README.md)では、M2の1スレッドで従来の片側だけを使う方式より60件中6件で速くなりました。6件はいずれも人工入力です。左行列の準備時間を含めると、元を取るにはこの6件の中央値で3,028回の積が必要でした。

## 表を小さくする費用と、積を速くする費用

[12月27日の中間報告](experiments/2026-12-27-rival-checkpoint.md)では、表の置き場と足し方を変えた40入力で、従来の圧縮版に対する積の速度比の中央値がM2の1スレッドで1.118倍と1.172倍でした。両起動で速い15件、遅い0件、保留25件です。[2語で計算する表と直接加算](docs/PAINT.md)、[左の変換経路](docs/ROUTES.md)、[組合せを出す表の最小幅](docs/COLEX_NESTED.md)、[任意の区間数への拡張とGoで表を一度だけ埋める方法](docs/COLEX_IDEALS.md)では、容量、ARM1176のゲスト命令数、数学上の保証を個別に検討しています。

## 16個の位置を8回の参照で足す実験

[12月26日の続き](experiments/2026-12-26-quota-checkpoint.md)では、左が二値で各行128列中16列を一様に選び、右が符号付き8ビットの4列の場合を調べました。左の変換が済んでいれば、Apple M2の1スレッドで65,536行は[円周上で隣り合う列を組にする方法](results/chain-row-circle-native/README.md)が密な整数積の**2.44倍**、前回の27枠の**1.56〜1.58倍**。257行は[ペア和を4件ずつ必要な場所にだけ用意する方法](results/chain-row-fragments-native/README.md)が密の**1.25〜1.27倍**でした。右の準備は毎回含めています。

左の変換から測ると結果が変わります。一様257行では[異なる右を128回使ったとき](results/chain-row-part-series-native/README.md)に密の1.12〜1.13倍で、64回は保留でした。初代Zero向けの[QEMUでの比較](results/row-order/groups/quota/circle/bands/fragments/controls/README.md)では、小さい24入力のうち15件で16位置の直接加算が最少命令でした。

[Goで試す](internal/indexpanel/circle_example_test.go) · [共通表の最小件数](docs/PAIR_QUOTA_EXACT.md) · [距離と始点で右表を小さくする方法](docs/CIRCLE_FRAGMENTS.md) · [10 Bで保持する方法](docs/QUARTET_LOOKUP.md) · [先行研究](docs/literature/PAIR_QUOTA_2026-12-26.md) · [計測履歴](results/row-order/groups/quota/runs.csv)

## 組分けと行順、27枠の辞書

[12月26日の研究まとめ](experiments/2026-12-26-checkpoint.md)では、順位別の組分け、行順を変える差分走査、4ビットの列番号を検証しました。左が二値の65,536行×128列で各行16個の1を一様に選んだ例では、[3候補の辞書](docs/MATCH_PRODUCT.md)で右4列を掛けると、Apple M2 の1スレッドで密な整数積の[1.573〜1.591倍](results/chain-row-match-native/README.md)でした。左の準備は別計測です。256行では密な積の方が速く、初代 Zero の [ARMv6 の計測](results/row-order/groups/match/README.md)でも直接加算より命令数が増えました。

[組分けで節約できる上限](docs/RANK_GAP.md) · [行順と三つの費用の保証](docs/ROW_BALANCE.md) · [公開データでの実時間と準備費](results/chain-row-spread-native/README.md) · [行列全体で例外をなくせる条件](docs/MATCH_RELABEL.md)

[組分けと差分走査の研究](docs/SCAN_BOUNDS.md)では、順位ごとの距離上限を満たす組を最大数作る方法と、行の走査を端から始める費用を調べました。区間数の上限が同じなら最適参照数の最悪比は3/2倍、端から始める側に3分の1の追加区間を許せば4/3倍に収まります。[QEMUでの90入力の追試](results/scan-bounds/README.md)も掲載しています。

[14実験のまとめ](docs/COMPARE.md)では、同じ係数をまとめて保存することと、同じ足し算を省くことを分けて調べました。符号付き8ビットの左行列と右4列をApple M2の単一スレッドで掛けています。公開行列 `lock-700` では行間で部分和を引き継ぐと1積2.356 µsで、3バイトCSRの2.731倍、行ごとに8項を処理する方式の1.597倍でした。ほかの公開3件ではどちらにも届きませんでした。左の圧縮は計時外で、右の準備は含みます。

[再現手順と負荷検査](docs/CONTEST_RUN.md) · [同じ問題を測り直した結果](results/chain-repeat/README.md) · [ARMv6のQEMU命令数とM2の時間](results/chain-portability/README.md) · [同じ左を何度使えば得か](results/chain-reuse-intervals/README.md)

[汎用レジスタとSIMDの実験](experiments/2026-12-25-checkpoint.md)では、整数の位置計算とSIMDの内積を1スレッドの中でどう分担できるかを検証しました。Apple M2で同じ38命令の順番を変えただけでは1.040倍。位置が散った同一の12入力で、取り出し方と命令数も変えた圧縮行列の積は、右の準備込みで従来の圧縮版の1.813倍、密な整数内積の0.345倍です。左が大きく、値が固まった4入力では密な内積の1.319倍でした。いずれも入力別の速度比の中央値です。

[レジスタだけの追加費用](results/chain-capacity/README.md) · [M2での実時間と負荷検査](results/chain-native/README.md) · [ARMv6の命令とメモリ](results/chain-stream/README.md) · [位置の圧縮の先行研究](docs/literature/BASE8.md) · [行差・部分和・左右の木を扱う三つの論文](docs/PAPER_CONNECTIONS.md)

| 用途 | 実装と導出 | 判断の材料 |
|---|---|---|
| 行の間で同じ位置と係数を使う | [行集合から作る部分和](docs/INCIDENCE.md)・[共有の範囲を選ぶ](docs/PARTIAL_DICT.md) | [全共有の費用](results/chain-factors/README.md)・[4列をまとめて復元](results/chain-gather/README.md) |
| 隣り合う行で一部だけ値が変わる | [木をたどる順番の表を省く](docs/ROW_ROUTE.md)・[部分和の参照表を圧縮する](docs/REFPACK.md) | [木の費用と順序](results/rowroute/summary.csv)・[走査方向の上限](experiments/2026-12-25-reference-scans.md) |
| 位置が広く散っている、または同じ値が多い | [8件の選び方](docs/RIGHTMOST.md)・[幅262と幅1030](docs/SPACING_CODE.md)・[係数をまとめる](docs/PALETTE4.md) | [命令数に上限を設けた比較](results/chain-direct-entry/README.md)・[共通比較の条件](experiments/2026-12-25-contest.md) |
| 各行に3本以上の密な区間がある | [任意の区間数を選ぶ計算](docs/ROW_CHAINS.md)・[LocalChain](docs/PANEL.md) | [2本制限との比較](results/chain-stream/README.md)・[M2での実測](results/chain-native/README.md) |
| 4列の中で非ゼロが対になって現れる | [組み方を選ぶ原理](docs/CELL_PAIRS.md)・[LocalPairsの使用例](panel/example_test.go) | [初回と再利用](results/chain-native/pairs/reuse.csv)・[準備のメモリ](results/chain-pairs-aligned/README.md) |
| 位置を詰めたまま内積を取る実験 | [8件の位置を64ビットに](docs/BASE8.md)・[4件組を続ける方法](docs/FRAMES.md) | [ARMv6の命令差](results/chain-base8/README.md)・[M2での実測](results/chain-native/base8/groups.csv) |
| 各行の値が離れた位置に集まる整数行列 | [Goで4列ずつ計算](docs/PANEL.md)・[密区間を2本まで選ぶ理論](docs/TWO_RANGE_THEORY.md) | [同じ表での21方式](results/product-final/README.md)・[入力先頭のずれ](results/product-carry/README.md) |
| FP32で縦・横に同じ値が続く | [残差の外積](docs/GENERAL.md)・[Goの例](residual/example_test.go) | [値を正確に戻せる条件](docs/RUNS.md)・[実測](docs/SINGLE.md) |
| 基準値の周囲に例外がある | [状態と補正](docs/STATES.md) | [例外の数と速度の関係](docs/STATES_RESULTS.md) |
| 縦の差をさらに横に引くと多くが0になる | [混合差分](docs/CORNER.md)・[Goの例](corner/example_test.go) | [位置が固まっている場合](docs/SPANS.md)・[規模と前処理の実測](docs/CORNER_RESULTS.md) |
| 1、2、4、8ビットの整数で保存し、1〜数列を掛ける | [桁をまとめた積](docs/LOWBIT.md)・[タイル](docs/TILES.md) | [毎回新しい右辺](docs/LOWBIT_RESULTS.md)・[BLASの配置を選んだ比較](docs/TILE_RESULTS.md) |
| 格納済みの整数をさらに小さくする | [辞書](docs/INDEX.md)・[順位](docs/RANK.md)・[rANS](docs/ENTROPY.md) | [局所表と作業メモリ](docs/SHARED.md) |
| 4ビット重みを基本値と補正に分ける | [3候補辞書](docs/MATCH_PRODUCT.md)・[rANS](docs/ENTROPY.md) | [Qwen全169行列の補正位置と26条件の容量](results/qwen-residual/README.md) |
| 実数の重みを4ビットに近似してよい | [倍率](docs/SCALES.md)・[可変幅の分割](docs/BLOCKQUANT.md) | [行列誤差と保存量](docs/BLOCKQUANT_RESULTS.md)・[準備](docs/CHORD.md)・[積](docs/SHORT.md) |
| 行ごと・列ごとに周期や読み順が異なる | [二値列の検出](docs/CYCLIC.md)・[多段の区間表](docs/CYCLIC_RUNS.md)・[Goの例](cyclic/example_test.go) | [足す順番](docs/CYCLIC_WALK.md)・[作業量を制限した選択](results/periodic-budget/README.md) |
| 非ゼロが一部の列に集まる | [行の最適分割](docs/BANDS.md)・[距離別の組数](docs/PROXIMITY.md) | [ARM向けCSR](results/armcsr/README.md)・[近い列をまとめる](results/near/README.md) |
| 入力を独立に準備し、結果を分割して渡す | [差分の併合と出力の復元](docs/STREAMS.md)・[Goの例](corner/example_test.go) | [左辺を8回再利用](results/repeat/README.md)・[32 GiB相当の出力を検算](results/large/README.md) |

特定のモデルやハードウェアを仮定しない式と、特定のCPUで測った時間を区別しています。近似を許す場合の誤差も、元から短い整数に収まる積とは別に評価しています。

## 単一コアのARMv6で何を減らせるか

[5方向の先行研究](docs/literature/README.md) · [QEMUの測定条件と実験一覧](tools/armprobe/README.md) · [交代回数の理論](docs/THEORY_CANDIDATES.md) · [反例と適用範囲](docs/THEORY_REVIEW.md) · [ランクを推定できる範囲](docs/WINDOW_RANK.md)

この節は初代Zero向けにコンパイルしたGoをQEMUで動かした結果です。**命令数の比は実機の速度比に換算できません。** 同一入力の全要素を検算し、方法の実行順と仮想時計を変えた起動でも計数値が一致することを確認しました。

- [離れた2区間の8入力](results/product-final/README.md)では、1区間版から左の保持量が中央値27.0%、準備後の積の命令数が11.0%減りました。従来17方式の最小値を下回るのは左を1回使う場合0件、10回で5件、100回で7件です。対照も含む56入力では準備済みで18件でした。[調査と検算の記録](experiments/2026-12-24-checkpoint.md)に適用条件と不利な例をまとめました。
- [配置と分岐](results/layout/README.md)では、32バイトの塊を1個おきに読む例で、先頭の4バイトのずれを解消すると仮想L1で左の読みミスが3,468から1,927に減りました。連続して全て読むときは1回の差です。[データ自体を詰めた比較](results/indexed/README.md)もあります。
- [近い列を1語にまとめる方法](results/near/README.md)では、4ビット化したMNISTの1,024行×784列で、右辺の準備を含めて396,199命令。ARM向けCSRの522,530命令より24.2%少なくなりました。左の準備も数えると同じ左で5回の積が必要です。距離1でCSRを下回ったのは72条件中22条件でした。
- [周期表の比較](results/periodic/README.md)では、長さ262,144、左右12区間ずつ、出力3行3列で、表からの準備込みで630,808命令。連続配置済みの密行列は3,834,529命令でした。短い内積や区間の多い入力では密行列が有利です。

保存済みの結果は `sh tools/armprobe/check.sh` で再集計できます。コードの検査は `sh tools/check.sh` と `python3 -B -m unittest discover -s tools -p 'test_*.py'` です。

## 1スレッドでの結果

[速度と適用範囲](docs/SINGLE.md) · [Goの使用例](residual/example_test.go) · [変化点の合成と数値保証](docs/RUNS.md) · [最適な木の探索](docs/WEIGHTS.md) · [基準値と一時的な例外](docs/BASELINE.md) · [公開時系列](docs/EVENTS.md)

- [Apple M2の単一スレッド測定](docs/SINGLE.md)では、密でフルランクの段差4,096角について、2入力を128 MiBから約192.5 KiBに縮めました。出力の64 MiBは別です。Accelerate SGEMM比で準備後の積が49.72〜58.51倍、圧縮から初回の積までが21.75〜25.97倍でした。サイズ順を逆にした2回の中央値です。
- 独立乱数、UCI Chess、MNISTでは同じ自動選択が圧縮を見送りました。密な計算に戻る費用や小行列で遅くなった場合も記録しています。**形状だけでは速度向上を予測できません。**
- [縦と横で差を取る整数積](docs/CORNER_RESULTS.md)では、隣の値同士が常に異なる4,096角の合成行列で、準備後10.92倍、圧縮込み6.07倍でした。比較先は同じ整数の答えを返す倍精度BLASです。512角では準備後1.23倍、圧縮込み0.63倍でした。独立乱数では時間と保存量の両方が増えます。
- [出力を行ごとに処理](docs/ROWS.md)できる場合、16,384角の段差を変化点から直接作り、全行の二乗和を求める試験で最大常駐量が1,032.73 MiBから7.67 MiBになりました。全出力を再度使う処理にはこの削減は適用できません。
- [桁を詰めた整数の比較](docs/TILE_RESULTS.md)では、4,096角に2列を掛けると、BLASの11通りの呼び方から別の3巡で選んだ方式に対して5.20倍、同じ整数を8ビットで持つ方式に対して1.15倍でした。1,024角同士の積ではBLASの方が速く、4ビット側は0.28倍です。
- [記事の行間隔の検証](docs/STRIDE.md)と[OSなしのQEMUでの検算](docs/ARM_CHECK.md)は別の試験です。この節の時間はPCで測りました。

## 初代 Raspberry Pi Zero / Zero W とMac

- **Go** で行列ライブラリ、圧縮、比較計測、USBクライアントを実装しています。Apple M2ではNEONと、対応CPUでのみSDOTやSMMLAを使います。
- **Zero** はOSなしで起動します。常駐モニターと計算アプリはCとARMアセンブリで、VFP11のスカラ積和・短ベクトル積和とARMv6の整数命令を使います。初代ではNEONを使いません。
- **16 GBのSD** に起動用ファイルとアプリを2世代分保持します。通常のアプリ更新はUSBで完了します。元の `kernel.img` と起動設定のバックアップは残してあります。

SDの第5世代に計算アプリ第27版を保存し、第25版を予備のスロットに残しました。USBでの更新と読み戻し、保存後の110件の実機検査を済ませました。電源投入時の第27版の起動と旧版への切り戻しは仮想SDで確認しました。ここまでが実機での記録です。以後のPC向けの研究でSDや実機は変更していません。

[12月22日06時の初回報告](docs/FIRST.md) · [実測と負荷の検査](docs/RESULTS.md) · [出力位置とL1ミス](docs/PLACEMENT.md) · [左辺の保持と転送量](docs/REUSE.md) · [数式・先行研究](docs/ALGORITHM.md) · [整数積への可逆変換](docs/AXES.md) · [画像と疎な積](docs/PIXELS.md) · [USB・SDの手順](docs/DEVICE.md) · [作業記録](docs/LOG.md)

## 一般の行列積で差分をどう選ぶか

[図で読む6ページの理論ノート](output/pdf/fmatrix-theory-ja.pdf) · [式と具体例](docs/GENERAL.md) · [下界と最適性の証明](docs/TREE_OPTIMALITY.md) · [メモリ、時間、丸め誤差](docs/TREE_COST.md)

左の行と右の列をそれぞれ親との差分で保存し、残った値だけを掛けた後、積の上で復元する。任意の長方形で使える。内積の位置ごとに「左の残差列の非ゼロ数 × 右の残差行の非ゼロ数」を足した値が、生成する積の個数になる。左右を合わせて最小化できる条件を導いた。密でフルランクでも大きく減る例と、まったく減らない反例の両方がある。

[Goの実装](residual)は倍率を±1に限定して探索する。順序が既知なら木を探索せず、直前との差を使って計算できる。以下のZero実機の速度は以前の各方式を使った記録である。

## 利用例　文字モデルでの実測

[幅96・中間320・語彙4,352の実測表](docs/PIXEL.md)に、Zeroの計算時間、圧縮後の容量、候補の変化を記録した。FP32の学習用行列積と推論用の非可逆なINT8・INT4を分けて測っている。W2全体を動かすにはアプリ第33版以降、分割したFP32積には第35版以降が必要。

## まず何を使うか

| 入力の特徴 | 試す方式 | 何を節約できるか |
|---|---|---|
| 行の部分列が符号や2のべき乗だけ違う | `fused`、`row16` | 部分積を共有し、左辺を代表行と参照に置換 |
| 同じ条件で右辺も圧縮したい | `combined`、`row16-combined` | 右辺全体を復元せず、使う順に小分けで展開 |
| 部分列の一部だけが違う | `patch16-combined`、`patch16`、`patch` | 倍率付きの代表行と差分に分ける。第27版では両方の積で同じ右辺の断片を使う |
| 両辺が整数または二進の尺度を持つ | `dsp-slab`、`scaled8-slab` | 両辺を可逆に1バイト化できる場合に整数で積和 |
| 両辺が −1, 0, +1 | `ternary`、`signs` | 符号とゼロの位置をビット列に集約 |
| 0〜255の画像で背景が重なる | `pair8-2x2`、`pair8-match-2x2` | 2項の外積をまとめてゼロを飛ばす。左右の一致した範囲は入力と積を共有 |
| 0〜255の値がまばらに分散 | `csr8`、`tile8-128` | 位置と値を集約し、ゼロ同士の積を省略 |
| 通常のFP32 | `panel4`、`vector4-w32h128-24`、`panel4-24` | 局所的に共通するビットがあれば保存量を削減。圧縮で遅くなる場合もある |

`auto` は入力から実行可能な表現を選びます。`memory` は複数の候補を実際に作り、入力バイト数が最も小さいものを選びます。処理時間は入力の分布と形状に依存します。最速の保証や、任意の密行列で計算量が減るという主張はありません。

## 実測の読みどころ

### データをRAMに置いて何度も掛ける場合

Mac側で表現を作り、初代ZeroのRAMに置いたまま計算アプリ第27版で6巡ずつ掛けました。下の時間は積だけの中央値です。

- **一様乱数512角**では、非圧縮で4要素ずつ並べた `panel4` が359.51 ms、従来の `packed` が515.89 msでした。圧縮した `panel4-24` では両入力が2 MiBから1,589,252 Bへ縮み、積は390.98 msに延びました。2⁻²³刻みの乱数を使い、より広い指数範囲では削減率が24.22%から1.95%に下がりました。
- **繰り返す行に対角の差分がある512角**では、非圧縮367.80 ms、左辺を圧縮する `patch` が48.10 ms、両辺を圧縮する `patch16-combined` が65.90 msでした。両辺圧縮は入力206,324 Bで、この3方式で最小です。両行列はフルランクですが、左辺には意図的に共有しやすい構造を入れています。
- **MNISTの異なる1,024枚ずつ**では、`pair8-match-2x2` で入力6,422,528 Bが410,388 B、積は2.219秒から0.662秒に短縮。同じ圧縮データを1行ずつ処理する `pair8-match` は1.076秒でした。

[入力と方式ごとの実測](docs/RESULTS.md#第27版で個々の変更を比較する)と、[準備からUSB返送まで含むファイルの計測](docs/RESULTS.md#usbでファイルを渡す)を分けています。

### 最初の圧縮も含める場合

第25版で同一シードの行列をZero内部で作り、8角から4,096角まで20種類を6巡ずつ計測しました。左辺の64列ごとに最大8種類の行を倍率付きで共有できる合成データです。圧縮と行列積の両方を含め、入力生成・検算・USB転送は除きます。3種類の非圧縮実装のうち辺長ごとに中央値が最小のものと比較しました。

![初代Zeroにおけるサイズごとの圧縮込みと再利用時の速度比](results/v25-crossover.svg)

- 24角は0.81倍、32角は1.04倍、36角は0.97倍。今回の入力では40角以降の全測定点で6巡とも速くなりました。境目は代表行の種類、グループの幅、端の処理でも変わります。
- 1,024角は非圧縮2.894秒、完全一致だけを共有した辞書0.687秒、倍率を含む辞書0.241秒。非圧縮に対して12.02倍、同じ計算ループを使った完全一致辞書に対して2.85倍でした。
- 4,096角は非圧縮182.224秒、完全一致辞書27.438秒、倍率共有10.773秒で、圧縮込みでそれぞれ16.92倍、2.55倍でした。左辺は64 MiBから655,632 Bへ縮み、右辺と出力の計128 MiBはそのままです。この左辺のランクは最大512です。

測定の種類、入力の定義、速度が落ちたケースも含めて[レポート](docs/RESULTS.md)で確認できます。倍率は同じ巡で求めた時間比の中央値です。元の論文と今回の実装上の工夫は[方式ごとの解説](docs/ALGORITHM.md)に分けて記載しています。学術上の新規性は未確認です。

## USBで行列を送る

MacとZeroのUSBデータ端子をつなぎます。実機での計測や転送中は同じポートへほかのコマンドを送らないでください。プロジェクトのルートで実行します。

```sh
mkdir -p build
go build -buildvcs=false -o build/fmctl ./cmd/fmctl
go build -buildvcs=false -o build/fmfiles ./cmd/fmfiles
build/fmfiles -dir build/demo
build/fmctl -m 64 -k 64 -n 64 -a build/demo/a.f32 -b build/demo/b.f32 plan
build/fmctl check
build/fmctl -m 64 -k 64 -n 64 -a build/demo/a.f32 -b build/demo/b.f32 \
  -out build/demo/c.f32 -verify mul
```

最初の `plan` までは実機なしで使えます。`check` は4方式で小さな積を照合します。`mul` に渡す入力はAがm×k、Bがk×n。ヘッダのないリトルエンディアン、行優先、4バイト浮動小数点です。`-verify` はMacで全出力をFP64から検算します。大きな入力では `-progress` を付けるとUSB送受信と検算の進み具合が分かります。既存の出力ファイルやデモディレクトリは上書きしません。

各次元の上限は8192です。**1要求あたり**の上限は2³⁶積和、入力はヘッダ込み129 MiB、出力は64 MiBです。これより大きな積は `-tile-rows` と `-tile-cols` で分割できます。実機は先頭256 MiBのRAMを使います。行列全体を展開したりSDに作業ファイルを作ったりする必要はありません。第20版以降では `-pack-output` を付けると、USBで返す結果も可逆圧縮できます。PiのRAMと出力ファイルには通常のFP32を保持します。

### 入出力だけで768 MiBになる8,192角

次の例は両入力がフルランクで、左辺に繰り返しと少数の差分がある合成データです。第27版の `patch16-combined` で、1回の要求と部分出力を合わせて40 MiB以内に収めます。まず `plan` で手元のファイルを圧縮し、各要求が実機の制限に収まるかを確認できます。

```sh
build/fmfiles -kind diagonal -seed 2011 -m 8192 -k 8192 -n 8192 -dir build/big
build/fmctl -m 8192 -k 8192 -n 8192 -a build/big/a.f32 -b build/big/b.f32 \
  -format patch16-combined -tile-mib 40 -tile-packed -pack-output plan
build/fmctl -m 8192 -k 8192 -n 8192 -a build/big/a.f32 -b build/big/b.f32 \
  -format patch16-combined -tile-mib 40 -tile-packed -pack-output -out build/big/c.f32 -progress -verify mul
```

この例では1,024列ずつ8回に分かれ、[入力を繰り返し送る分を含めて約61.57 MiB](results/v27-budget.csv)です。40 MiBの上限にアプリのコードやUSBバッファは含みません。辞書に収まらない通常のFP32には `-format vector4-w32h128 -tile-mib 145` で16回に分ける方法もあります。[分割時の転送量とメモリ、検算の高速化](docs/DEVICE.md#行と列を分割する)を参照してください。

[初代Zeroでの実測](docs/RESULTS.md#初代zeroでの8192角の実測)では、入力と部分出力の最大が39.70 MiB、Zero上の積が計97.89秒、USB往復込みで372.24秒でした。全67,108,864要素をMacの倍精度積と照合し、別に整数積で計算したファイルとも一致しました。全体を1回実行した値です。

### 画像どうしの積を再現する

次の例はMNISTのテスト画像の末尾から、重複しない2群を読み込みます。初回の画像取得にはネットワークが必要です。ファイル名は新しいものを指定してください。この例では第26版以降を使います。

```sh
sh tools/mnist.sh
build/fmfiles -kind mnist-tail -dir build/image-demo -m 512 -k 784 -n 512
build/fmctl -m 512 -k 784 -n 512 -format pair8-match-2x2 \
  -a build/image-demo/a.f32 -b build/image-demo/b.f32 plan
build/fmctl -m 512 -k 784 -n 512 -format pair8-match-2x2 -pack-output -verify \
  -a build/image-demo/a.f32 -b build/image-demo/b.f32 -out build/image-demo/c.f32 mul
```

深さ784のうち、両辺ともゼロの組を除いた614項をPiに送ります。出力は512×512のままです。どのデータでも同じだけ縮むという意味ではありません。

## Goから使う

このモジュールの中で `import fm "fmatrix"` として利用できます。以下は同じ入力に対する選択肢です。各呼び出しはCを上書きします。

```go
c := make([]float32, m*n)
fm.Mul(c, a, b, m, k, n)

d := fm.Compress(a, m, k, 32)
var work fm.DictionaryWorkspace
work.Mul(c, d, b, n)
if rows, ok := d.PackRow16(); ok {
    work.MulRow16(c, rows, b, n)
}
if pair, ok := fm.Patch(a, m, k, 64).PackPatch16(b, n); ok {
    work.MulPatch16(c, pair)
}

var panels fm.Workspace
panels.MulCompact(c, fm.PackLeftAdaptive(a, m, k), fm.PackRightAdaptive(b, k, n))

if pair, ok := fm.PackScaledBytes(a, b, m, k, n); ok {
    pair.Mul(c)
}
if pair, ok := fm.PackSigns(a, b, m, k, n); ok {
    pair.Mul(c)
}
if pair, ok := fm.PackMatchedBytes(a, b, m, k, n, true); ok {
    pair.Mul(c)
}
```

[実行可能なGoの例](example_test.go)では、同じ圧縮済み行列に二つの右辺を掛ける、両辺の原本を解放してから掛ける、二進の小数を整数で掛ける、という3通りを試せます。`go test -run Example -v .` で期待値との一致を検査します。`Patch16` の `Bytes()` が両入力の符号長、`Unpack(a, b)` が左右の原本の復元です。

各スライス長は寸法と一致させ、Cと入力の領域は分けます。圧縮済みの表現を複数回利用できます。`DictionaryWorkspace` は呼び出しごとに10 KiBの作業配列を再利用します。作業配列を複数のgoroutineから同時に使うときは別々に用意します。圧縮中の一時領域、圧縮済みデータ、出力のメモリは別に必要です。

**精度**　入力の圧縮は可逆です。辞書方式で加算順が変わるため、FP32逐次積和と結果が異なる場合があります。ファイル経由で受け付けるのは有限な正規値とゼロです。Zeroでは非正規値がゼロ化されるため、中間値の範囲にも注意が必要です。整数経路の積は32ビット整数で累積して最後にFP32に丸めます。

## ビルド・検査・更新

```sh
sh tools/check.sh
sh firmware/app.sh
build/fmctl ram
build/fmctl check
build/fmctl install
build/fmctl status
build/fmctl check
```

`ram` は一時実行、`install` は現在使っていない方のSDスロットに保存し、読み戻して切り替えます。再起動は不要です。更新は信頼できるアプリとこのカードに対応するローカルの `.local/update.key` を使います。鍵、SDイメージ、試験用の行列はGitに含めていません。仮想機で試す方法、LEDの見方、更新が途切れたときの手順は[実機ガイド](docs/DEVICE.md)にあります。
