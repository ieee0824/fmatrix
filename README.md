# FMatrix　圧縮したまま行列を掛ける

FMatrixは、入力を圧縮したまま長方形の行列積 **C = AB** を計算するGoライブラリと実験記録です。FP32の差分、整数の混合差分、桁を詰めた整数の積を扱います。入力は行優先の配列や変化点から作れます。対応する方式では結果を1行ずつ受け取れます。

例えば A の値が0か1なら、出力の各行は、1が立っている列に対応する B の行を足したものです。同じ列の組み合わせが何度も現れるときは、その和を一度だけ計算して複数の行で使い回せます。

[Goから使う](#goから使う) · [入力に合う方式を選ぶ](#まず何を使うか) · [初代Zeroの実験一覧](results/zero-ram/README.md) · [三値とINT8の積](#三値の左とint8の右を掛ける) · [左の再利用回数と速度](#左の行列を何回使えば元が取れるか) · [M2の実測](#1スレッドでの結果) · [ビルドと検査](#ビルド検査更新)

## 何が効いて、何が逆効果だったか

**同じ足し算を何回省けるか、表を読むたびにどれだけ待つか、圧縮した行列を何回使うか**で結果が変わりました。以下の速度比は、同じ入力で基準の時間を候補の時間で割った値です。1倍を超えると候補の方が速くなります。

| 試したこと | 効果があった条件 | 逆効果だった条件・限界 |
|---|---|---|
| [隣の行・列との差だけを掛ける](docs/SINGLE.md) | M2の1スレッドで、段差のある4,096角のFP32合成行列は圧縮込みでもAccelerate SGEMMの**21.75〜25.97倍** | 同じ規則の256角では圧縮込みで**0.70〜0.73倍**。独立乱数では自動判定が圧縮を見送りました。 |
| [16項を8組のペア和で求める](results/chain-row-circle-native/README.md) | M2で、128列から毎行16列を一様に選ぶ65,536行の積は密な整数積の**約2.44倍** | 256行では**約0.64倍**。どちらも左は変換済みで、右の表は毎回作ります。 |
| [初代Zeroで表の間隔を詰める](results/zero-ram/hinge/README.md) | 命令数が同じでも積は中央値**1.92倍**。39件中、速くなった34件全てでデータキャッシュミスも減りました。 | さらに表を並べ替えると23件で容量が減りましたが、速度差は全39件で判定を保留しました。 |
| [初代Zeroで4個の番号をまとめて読む](results/zero-ram/rotor/README.md) | 8列ずつの表では従来の8列版に対し、全27件で速くなり中央値**1.14倍** | 6列ずつの表では2本の経路を交互に読む方式に対し、命令数が約16%減っても全27件で遅くなり中央値**0.84倍** |
| [初代ZeroでFP32の保存量を減らす](docs/RESULTS.md#第27版で個々の変更を比較する) | 繰り返す行に対角の補正がある512角では、辞書と補正で両入力を約90%削減し、積は367.8 msから65.9 msに短縮 | 一様乱数の512角では、同じ配置のままビットを詰めて入力を24.22%削減しても、積は359.5 msから391.0 msに延びました。 |

初代Zeroの時間は実機で、命令数はARMv6向けのコードをQEMUで動かして測りました。機種や比較相手が違う行どうしの倍率は直接比べられません。一般の密な乱数行列で、最適化されたBLASを安定して上回る結果は得ていません。

## 初代 Raspberry Pi Zero での実測

[実験一覧](results/zero-ram/README.md)に、初代Zeroの1コアをOSなしで使った結果をまとめました。[系列ごとの計測時刻と件数](results/zero-ram/runs.csv)も公開しています。積の時間には、右の行列から必要な和の表を作り、出力を全て書く処理を含めます。左の変換は原則別に測り、USB転送は除きました。全系列で5%の判定幅を超え、時計、測定順、各巡の結果がそろった場合にだけ速い・遅いと判定しました。

### 左の準備と表引きで何が効いたか

同じ列の組が複数の行に現れたら、その和に1個の番号を付けます。左を128列の二値行列、右を符号付き8ビット4列とした実験です。右表の上限は2 KiBで、右を替えるたびに作り直します。

- [32行ずつ直接圧縮する](results/zero-ram/sprout/README.md)と、公開14入力で左の準備が従来の中央値**3.15倍**速くなりました。同じバイト列を読む積は全42件で差を保留しました。
- [12命令の順序だけを変える](results/zero-ram/bias/README.md)と、2個目の表位置を先に計算する方式が積の中央値で**1.17倍**、42件中37件で速くなりました。
- [2項ずつの処理を4項ずつに広げる](results/zero-ram/quads/README.md)と、積の命令数が減っても42件で17勝21敗4保留でした。4項そろわない行にかかる処理が残ります。
- [端の列を予測して誤りだけ直す](results/zero-ram/votes/README.md)と、予測を使わない対照に比べて公開14件の積は全件保留でした。左の準備は全42件で遅くなりました。予測しやすい人工入力では4件で積が速くなりました。

[辞書の探索費まで含めた試算](results/zero-ram/sprout/README.md)では、Macの各時計の48区間の観測範囲を使いました。探索も含めて、4列ずつの小表を使う `word4` に5%を超える差がついたのは、公開14件で1回の積なら4件、2回なら14件でした。人工入力を加えると、独立乱数の3件では何回増やしても届きません。

### 左が −1 と +1 だけのとき

この実験の左は1行128個の符号を16バイトに圧縮し、右は符号付き8ビットの4列です。

- [表の境目を共有する](results/zero-ram/seams/README.md)と、1行で表を引く回数を24回から20回に減らせました。表を作る回数は2回から4回に増え、途中の出力も読み書きします。それを含む積は初代Zeroの全42件で速く、2系列の中央値は**1.2882倍と1.2883倍**でした。
- [4個ずつ検査して圧縮する](results/zero-ram/lanes/README.md)と、1,024行以上の9件で**左の準備**が2巡版で9.97倍、4巡版で6.50倍になりました。圧縮後のデータも積の処理も同じで、準備方法だけを替えたときの積の差は42件とも5%以内でした。小さい行列では準備が短いため、時計の分解能に注意が必要です。

[右の全表と作業領域の関係](docs/SIGN_TABLE_CAPACITY.md)も調べました。最終巡に出力を借りず、各巡の全表を同時に持つ4巡のモデルでは、512行なら1行17回、768行なら16回の表参照が最少です。[最後にまとめて広げる方法](results/row-order/bytepasses/README.md)と[符号反転で表を半分にする方法](results/row-order/reflected/README.md)は別の制約で16回にします。ここでの命令数と領域は実機時間とは別の指標です。

### 公開データで積が2.78倍になった条件

[公開データ14入力](results/zero-ram/corpus128/README.md)はUCIの7件と、同じMNIST画像群を列方向に分けた7区間です。左は必要に応じて0を補った二値128列、右は符号付き8ビットの128行4列です。左を8列ずつの群に分け、全行が0の群を外します。複数の群を合わせても実際に現れる組み合わせが256種類以内なら、各行から1バイトの番号で和を引けます。

最大3群をまとめる `active3` は、非零位置を直接読む `direct-or-csr` に対し、**積が中央値2.78倍、13件で速く1件で遅い**という結果でした。圧縮した左と積の作業域を合わせた容量は、入力ごとの比の中央値で直接法の25.82%でした。準備中の一時領域は別です。

- **空の群を外す効果**　最大3群のまま、空の群も残す `ops` と比べました。空の群があった9件は全て高速化し、中央値は1.71倍でした。空の群がない5件は全て保留でした。空の群には、幅をそろえるために補った0も含みます。
- **2群から3群に増やす効果**　空の群を外した `active2` と比べると、表の数をさらに減らせた5件で速く、9件は保留でした。14件の中央値はほぼ1倍です。
- **次にもう1群を足せるか先に調べる効果**　[組み合わせを選ぶ追試](results/zero-ram/pairtrap/README.md)では、目先の費用の減少だけで選ぶ方式に対し、9表を2表に減らせた人工例で約2.35倍、表の項目が増えた反対例で約0.86倍でした。公開14件は全て保留でした。

### 左の行列を何回使えば元が取れるか

同じ14入力で、左の準備を1回だけ行い、積を繰り返す場合の**総時間から求めた速度比の試算**です。基準の直接法にも左の準備を含めました。密な積は0を補った列も全て計算します。

| 同じ左を使う回数 | 密な積 | 1群ずつ | 最大2群 | 最大3群 |
|---:|---:|---:|---:|---:|
| 1回 | 2.24倍 | 0.50倍 | 0.32倍 | 0.22倍 |
| 32回 | 0.31倍 | 0.86倍 | 0.77倍 | 0.64倍 |
| 128回 | 0.23倍 | 1.25倍 | 1.34倍 | 1.08倍 |
| 1,024回 | 0.21倍 | 1.59倍 | 2.43倍 | 2.12倍 |

この4方式の中で、速度比の中央値が最も高いのは、1回なら密な積、128回なら最大2群の方式です。

[計測記録](results/zero-ram/corpus128/timings.csv)から、実測中央値を使って各方式の総時間を `左の準備時間 + 回数 × 積の時間` と見積もりました。入力ごとに直接法の総時間を各方式の総時間で割り、14件の中央値を取りました。2系列を別々に計算し、小数第2位までの値が一致しました。各回数での連続実行時間は測っていません。

直接法より積が速かった13件で、最大3群の方式が準備費を回収するまでには[50〜992回、中央値80回](results/zero-ram/corpus128/effects.csv)かかる計算です。比較相手を変えると回収回数も変わります。例えばConnect-4で最大2群から最大3群に変えると、積は749 µsから594 µsに縮みましたが、準備は157 msから760 msに増えました。両系列で総時間が短くなるのは**3,909回目**です。

### 表の読み方と準備の費用

- [差分を2本に分けて交互に読む](results/zero-ram/hop/README.md)と、1本で順に読む場合より全27件で速く、中央値は1.39倍でした。命令数は約0.8%増え、データキャッシュミスはほぼ同じでした。読み出し順と命令の依存関係が同時に変わるため、個別の寄与は分かりません。
- [各行で非零の要素が2〜3個の18入力](results/zero-ram/paint/README.md)では、初期の比較で従来の直接加算が全件最速でした。同じ入力で[位置を4行分まとめて読む直接加算](results/zero-ram/fast/README.md)に変えると、従来の直接加算より全件で速く、中央値は3.37倍でした。右の作業表は不要です。
- [汎用レジスタで1の位置を取り出す](results/zero-ram/stage23/README.md)と、同じ圧縮結果を作る準備は全60件で速く、中央値は2.82倍でした。変換後の積は全60件で保留でした。

[生データからの再集計手順](tools/zeroprobe/README.md)と[QEMUでの照合一覧](results/zero-ram/replays.csv)を公開しています。[実験一覧](results/zero-ram/README.md)では実機で時間を測ったものと、QEMUで照合した段階のものを分けています。[頻出する256語の選び方](docs/HOT_BOUND.md)、[未観測語を使える場合との比較](docs/HOT_GAP.md)、[正負の補正を別々に数えた追試](results/row-order/a32/README.md)で、辞書に入れる項の選び方も調べました。

## 三値の左とINT8の右を掛ける

左の係数が −1、0、+1 なら、右の行を引く、飛ばす、足すの3通りで積を計算できます。右の値は −128〜127 のどれでも使えます。

- [初代Zeroで右を1列ずつ渡す実験](results/zero-ram/onecol/README.md)では、内積長128の開発用56入力で、左の読み方を選ぶ `pick` が、4行ごとに右を共用するINT8実装より全件で速く、2系列の中央値は**2.2232倍と2.2224倍**でした。左は準備済みで、4本を順に渡しています。命令数が増えた入力も34件ありました。
- [M2で三値5個を1バイトに詰めた追試](results/row-order/ternary/carry.md)では、10行単位なら左の保持量が2ビット版より**20%**減りました。比較したINT8の速い方に対し、初回と追試の両方で負荷の検査を通ったのは150形状中6件で、6件とも遅く、残りは判定に必要な対が不足しました。
- [M2で2列の部分積を直接足す](results/row-order/ternary/sum2/README.md)実装を `ternary.Options{Strategy: ternary.VectorAdd}` で選べます。内積長が128の倍数で複数の区画にまたがる31形状では、同じ2ビット形式の `Vector` に対して中央値**1.258倍**、一番速いINT8対照に対しては**0.717倍**でした。既定の `Auto` は変えていません。
- [表引きを整数乗算にできる三値の入力](results/row-order/ternary/linear.md)をM2で調べました。全ての組で置き換えられる40条件では表引き比の中央値が**1.2352倍**で全件が速くなりました。最速のINT8比では12勝22敗6保留です。適用できる組が半分でも、交互に置くと表引き比0.7571倍、まとめて置くと1.1013倍でした。
- [端数の行で右を共有](results/row-order/ternary/together.md)すると、426形状のうち負荷検査を通った40形状で23件が高速化、3件が低下しました。低下した3件は全て左3行、右4列です。[追試で判定が揃った形状](results/row-order/ternary/fringe.md)も分けて残しました。

[行の向きで表引きを省ける条件](docs/TRIT_ORIENT28.md)と[例外の補正方法](docs/TRIT_REPAIR28.md)には、同じ精度を保つための条件と反例を記載しました。[置き換えの式](docs/TRIT_LINEAR28.md)と[次の実験の判定方法](experiments/2026-12-29-ternary-rescue.md)も公開しています。

任意の行数や列数で使うには [`fmatrix/ternary`](ternary/) の [Goの実行例](ternary/regression_test.go) を参照してください。`Pack` で左を一度圧縮し、右の列数 `n` を `Sizes(n)` に渡して作業領域を確保します。以後は同じ左と作業領域を使い、`Mul` で行優先の `int32` の答えを得られます。内積長の上限は `ternary.MaxInner` です。[M2での方式別比較](results/row-order/ternary/README.md)には既定の経路も含めました。

### 何本の内積で元の値を復元できるか

三値5個を1バイトに詰めて、どの位置でも同じ定数倍と定数の加算を使い、下位8ビットを右と掛ける場合を考えました。復元に使えるのは右と各内積の結果です。

- [5行で必要な本数](docs/TRIT_K2.md)は内積長1なら1本、2以上なら6本です。[10行を2バイトにする場合](docs/TRIT_TWELVE.md)も、長さ12以上では10本では全入力を扱えません。途中で半和や表引きを使う方式はこの条件から外れます。
- 5本の射影から同じアフィン式で復元できる列は、[全243種類のうち最大219種類](docs/TRIT_AFFINE_AGREEMENT.md)です。非零が3個までなら[全131種類のうち最大129種類](docs/TRIT_SPARSE_AGREEMENT.md)です。
- [5行の順番と符号を変える](docs/TRIT_SIGNED_HEADERS.md)と、219種類を扱う一つの方式で、どんな9列でも共通の1バイトの見出しを選べます。10列には失敗例があります。これは必要な保存量と復元の保証で、実行時間は未測定です。

## 表を小さくする費用と、積を速くする費用

[同じ列を二つの表に入れる実験](results/chain-row-biaxis-native/README.md)では、M2の1スレッドで従来の片側だけを使う方式より60件中6件で速くなりました。6件はいずれも人工入力です。左行列の準備時間を含めると、元を取るにはこの6件の中央値で3,028回の積が必要でした。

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

12月22日の実機検査では、SDの第5世代に計算アプリ第27版を保存し、第25版を予備のスロットに残しました。USBでの更新と読み戻し、保存後の110件の検査を済ませました。電源投入時の第27版の起動と旧版への切り戻しは仮想SDで確認しました。

[初代Zeroの追加実験](results/zero-ram/README.md)では、[開発用のローダー](tools/zeroprobe/README.md)でRAM上のプログラムを切り替え、GoとARMv6アセンブリで実装した積を測りました。この実験ではSDの起動ファイルを変更していません。

[12月22日06時の初回報告](docs/FIRST.md) · [実測と負荷の検査](docs/RESULTS.md) · [出力位置とL1ミス](docs/PLACEMENT.md) · [左辺の保持と転送量](docs/REUSE.md) · [数式・先行研究](docs/ALGORITHM.md) · [整数積への可逆変換](docs/AXES.md) · [画像と疎な積](docs/PIXELS.md) · [USB・SDの手順](docs/DEVICE.md) · [作業記録](docs/LOG.md)

## 一般の行列積で差分をどう選ぶか

[図で読む6ページの理論ノート](output/pdf/fmatrix-theory-ja.pdf) · [式と具体例](docs/GENERAL.md) · [下界と最適性の証明](docs/TREE_OPTIMALITY.md) · [メモリ、時間、丸め誤差](docs/TREE_COST.md)

左の行と右の列をそれぞれ親との差分で保存し、残った値だけを掛けた後、積の上で復元する。任意の長方形で使える。内積の位置ごとに「左の残差列の非ゼロ数 × 右の残差行の非ゼロ数」を足した値が、生成する積の個数になる。左右を合わせて最小化できる条件を導いた。密でフルランクでも大きく減る例と、まったく減らない反例の両方がある。

[Goの実装](residual)は倍率を±1に限定して探索する。順序が既知なら木を探索せず、直前との差を使って計算できる。以下のZero実機の速度は以前の各方式を使った記録である。

## 利用例　文字モデルでの実測

[幅96・中間320・語彙4,352の開発用モデル](docs/PIXEL.md)で、FP32の学習用行列積と、推論用に量子化したINT8・INT4を分けて測りました。初代Zeroで先頭64位置を処理したとき、重みと係数はINT8の1,067,152 BからINT4の572,560 Bに縮みましたが、1トークンの平均処理時間は24.54 msから25.31 msに延びました。[量子化による予測の変化](docs/PIXEL.md#量子化の影響)も記録しています。W2全体を動かすにはアプリ第33版以降、分割したFP32積には第35版以降が必要です。

## まず何を使うか

| 入力の特徴 | 試す方式 | 何を節約できるか |
|---|---|---|
| 行の部分列が符号や2のべき乗だけ違う | `fused`、`row16` | 部分積を共有し、左辺を代表行と参照に置換 |
| 同じ条件で右辺も圧縮したい | `combined`、`row16-combined` | 右辺全体を復元せず、使う順に小分けで展開 |
| 部分列の一部だけが違う | `patch16-combined`、`patch16`、`patch` | 倍率付きの代表行と差分に分ける。第27版では両方の積で同じ右辺の断片を使う |
| 両辺が整数または二進の尺度を持つ | `dsp-slab`、`scaled8-slab` | 両辺を可逆に1バイト化できる場合に整数で積和 |
| 左が −1, 0, +1、右が符号付き8ビット | [`fmatrix/ternary`](ternary/) | 圧縮した左を再利用し、32ビット整数で正確に積を出力 |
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
