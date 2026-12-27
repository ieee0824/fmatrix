# 3r 列の部分和を作るのに、列差は何本要るか

[部分和の表](TOKEN_TABLES.md)を作るとき、一つの列集合から始め、選択中の列を一つ外して別の列を一つ加える。列 i と j の差を一度用意すれば、どちらの向きにも1手で使えるとする。全ての r 列の組合せを、初期値から最大 2r−2 手の依存で作るための差の最小本数を考える。

## 結論

初期の r 列を赤、残り m 列を青と呼び、n=r+m とする。以下は r≥3 の結果である。

|列数|最小本数|
|---|---:|
|2r≤n≤3r−2|n−1|
|n=3r−1|n|
|n=3r で r=3,4,5|n|
|n=3r で r≥6|n+1|
|n=3r+1,3r+2 で r=4,5|n+1|

さらに **r≥6、n≥3r では常に n+1 本以上** 必要になる。r=4,5 でも n≥3r+1 なら同じ下限が成り立つ。この下限が n>3r で常に達成できるとは主張しない。たとえば r=6 なら、16列までは木で足り、17列では17本、18列では19本。1本余計に使う境目は単純な辺数の計算だけでは分からなかった。

上の表は全ての r 列を作る場合に限る。初期値を複数許す、一度に2列以上を替える、差の途中値を任意に再結合する、使う項目だけを作るといった方法は範囲外。1手ごとのレジスタやキャッシュへの負担も数えていない。

それより大きい範囲では、[二閉路の判定](../tools/exploration/rivals/seventeenth/cycle/BICYCLE.md)と[青い根の列挙](../tools/exploration/rivals/seventeenth/anchors/)でさらに境界が分かる。例えば赤8点で $n=25$ なら27本、$n=26$ なら29本を要する。赤9点では $n=27$ の28本から、[28列で30本](../tools/exploration/rivals/seventeenth/anchors/r9q2.csv)に増える。

## なぜ閉路が一つの場合を調べるのか

各列を点、用意する列差を辺にすると、赤い点に置いた区別のないトークンを隣の空き点へ送る問題になる。連結性は必要である。木なら n−1 本、木に1辺足すと n 本で閉路が一つできる。これ以外に連結で n 本以下のグラフはない。

- [木で足りる上限](../tools/exploration/rivals/sixteenth/graph/THRESHOLD.md)と[木では足りない下限](../tools/exploration/rivals/sixteenth/one/PROOF.md)の境目は m=2r−1。
- [達成するグラフ](../tools/exploration/rivals/seventeenth/one/FAN.md)は m=2r−1 で星形の赤の木に1辺を追加する。m=2r では r=3,4,5 の場合、赤い閉路の各点に青い葉を2枚ずつ付ける。r≥6 では赤い星に2辺追加し、青い葉の配分を変える。
- 残る問題は r≥6、m≥2r のとき、閉路が一つでも最悪 2r−1 手が必要かどうかである。
- [初期の赤4点と5点](../tools/exploration/rivals/seventeenth/graph/SMALL_EXTRA.md)では、m≥2r で閉路が一つの解は、赤の閉路に各2枚の青い葉を付けたものに限られる。m=2r+1,2r+2 での上限は、4点の完全グラフから1辺を除いたグラフ、または5点の完全二部グラフ K₂,₃ に、各点の次数と同数の葉を付け、必要に応じて葉を1枚外すことで達成する。

## 輸送と部分和

[閉路の厳密な距離計算](../tools/exploration/rivals/seventeenth/one/CYCLE.md)では、閉路についた木で目標を何点取るかを先に決める。木の辺それぞれの費用は、切った片側の初期点数と目標点数の差の絶対値。閉路に残った過不足には、順に並べて累積した値を使う。全辺に同じ流量を加えても各点での収支は変わらない。そこで累積値の中央値を引いて絶対値の和を取ると、閉路上で必要な最小費用になる。整数の流れから実際の合法な操作に戻せることは[構成の第2節](../tools/exploration/rivals/seventeenth/one/FAN.md)で示している。

短い閉路で有効だったのは、閉路だけを見た次の下限である。長さを ℓ とし、位置 i=0,…,ℓ−1 の整数の供給量を vᵢ とする。負の供給も許す。総和を h として 1≤h<ℓ なら、閉路上の h 点を目標に選び、少なくとも ⌊ℓ/2⌋ 手を必要とさせられる。

実際、位置の番号の加重和 Σi·vᵢ は、1手で ℓ を法として ±1 だけ変わる。目標の h 点を左端の連続 h 点から右端の連続 h 点へ、右の点から順に1マスずつ動かすと、その番号の和は h(ℓ−h)+1 種類の連続する整数を通る。これは ℓ 以上なので、初期の加重和から最も遠い剰余を持つ目標も選べる。実際に目標を選ぶときは、木からの供給を先に決め、残りの h 個についてこの議論を使う。

## 証明の対応表

ℓ は閉路の長さ、C は閉路上の赤の数。元の各稿では ℓ を L と書く。表は全体で r≥6、m≥2r を扱う。どの長さでも全体の赤が閉路上だけにあると仮定していない。

|ℓ|C|使う議論|
|---|---|---|
|3|全部|[三角形への集約](../tools/exploration/rivals/seventeenth/one/CYCLE.md)|
|4,5|全部|[森の供給と受入れ](../tools/exploration/rivals/seventeenth/one/FOUR_FIVE.md)。例外条件 ℓ=C=r は r≥6 では起きない|
|6,7|0〜3|[位置の番号の剰余](../tools/exploration/rivals/seventeenth/graph/SHORT_LOW.md)|
|6,7|4|[受取りの位置と送る距離](../tools/exploration/rivals/seventeenth/one/SIX_SEVEN_FOUR.md)|
|6,7|5以上|[各起点からの得点と等号](../tools/exploration/rivals/seventeenth/modes/SHORT_HIGH.md)|
|8|全部|[対蹠点の対](../tools/exploration/rivals/seventeenth/modes/EIGHT.md)|
|9,10|全部|[高さの反転](../tools/exploration/rivals/seventeenth/modes/TEN.md)|
|11|全部|[境界の補足](../tools/exploration/rivals/seventeenth/modes/ELEVEN.md)|
|12〜15|全部|[全起点の評価](../tools/exploration/rivals/seventeenth/modes/TWELVE.md)|
|16以上|全部|[長い閉路に共通の評価](../tools/exploration/rivals/seventeenth/one/LONG.md)|

長い閉路の議論では、隣り合う位置の差が1以下の高さを作る。どの1手でも高さの総和を1より大きく増やせないので、高さが大きい場所に目標を集めるほど手数の下限は高くなる。木の内部で得られる手数は、目標をいくつ選ぶかの関数で挟む。まずどの選択にも共通の部分を除いて議論することがある。そのままでは複数の木を中途半端に使う恐れがある。高さを決めたら元の全ての候補に戻り、同点を位置ごとに詰めて目標を選び直す。これで通常の枠を途中まで使う場所を高々一つに抑えられる。

## 別の経路で検査する

1. [森と閉路の動的計画法](../tools/exploration/rivals/seventeenth/cycle/README.md)は、木の形を母集団として、赤数と青数が同じでどの目標数でも手数が少ない候補を残す。[小規模検査](../tools/exploration/rivals/seventeenth/cycle/frontier_test.go)はラベル付きグラフの全列挙と、実際に1点ずつ動かす幅優先探索を対照とする。
2. ℓ=4〜7 では仮に反例があるときの[最小の赤数の上限](../tools/exploration/rivals/seventeenth/one/REDUCE.md)が max(14ℓ−14,8ℓ+13) になる。[長さを固定した計算](../tools/exploration/rivals/seventeenth/cycle/LIMITED.md)で ℓ ごとに r=6 から順に45、56、70、84まで、[計235条件](../tools/exploration/rivals/seventeenth/cycle/limited.csv)を再検査した。反例はなかった。この検査は木に関する補題を共有している。上表の短い閉路に対する直接の証明はこの計算結果に依存しない。
3. [境界の検査](../tools/exploration/rivals/seventeenth/cycle/boundary_test.go)は r=3〜6、n=3r−1,3r,3r+1 の12条件を初めから独立に判定する。さらに r=4,5 の赤い閉路の各点に青を二つずつ付ける48通りについて、葉を2枚ずつ付けた場合だけが条件を通ることを実際の移動で検査した。

```sh
go test -count=1 ./tools/exploration/rivals/seventeenth/cycle
python3 -B tools/exploration/rivals/seventeenth/cycle/check_limited.py --check
```

[星の半径を計算した Acosta Troncoso ほか](https://arxiv.org/pdf/2611.11191#page=9)、[木の上で一番遠い目標を求めた Fabila-Monroy ほか](https://arxiv.org/pdf/2612.12351#page=9) はグラフを与えて距離を調べる。ここでは列差をどの組にするかも選ぶ。[既知の公式と対象の違い](../tools/exploration/rivals/sixteenth/graph/RELATED.md)を参照。調査した範囲で上表と同じ境界を示す原典は見つかっていない。初出の断定や外部査読はしていない。

## 赤が少ない場合の分類

m≥2r の範囲で閉路が一つだけの解について、[r=3](../tools/exploration/rivals/seventeenth/one/THREE.md) では m=6 の三角形と五角形の二種類、[r=4,5](../tools/exploration/rivals/seventeenth/graph/SMALL_EXTRA.md) では m=2r の r 角形に2枚ずつ葉を付ける一種類が残る。三角形は同じように各点に2枚ずつ付ける。五角形で赤が3個の場合は連続した3個の赤に順に1枚、2枚、1枚の葉を付ける。

[5個の初期点で残った区間](../tools/exploration/rivals/seventeenth/graph/FIVE.md)の検討は、閉路が一つという制限も外し、m=13〜16 で順に20、21、23、24本となることを示す。このとき上限の構成は赤の隣接を増やす。[テスト](../tools/exploration/rivals/seventeenth/cycle/boundary_test.go)では葉を1枚減らす全ての位置を試し、全目標への距離を調べる。

[別の列挙](../tools/exploration/rivals/seventeenth/census/README.md)では木の費用による候補の置換を使わず、n=9,12,15 の単閉路の形を全て作った。15点では色を付ける前の110,381種類に対する初期集合は計331,474,143通り。1手で和が高々1しか変わらない距離関数で除外できなかった1,986,371通りは、全て実際の1手を使って調べた。合格したのは同型を除いて五角形に各2枚ずつ葉を付けた形だけだった。

## 閉路を増やすとき

[独立な閉路が2本の場合の列挙](../tools/exploration/rivals/seventeenth/cycle/BICYCLE.md)では、合流点の色を固定してから間の道を合成し、青8点を超える場合も検査した。[独立な閉路の本数から許される点数を求める式](../tools/exploration/rivals/seventeenth/table/SURPLUS.md)は、全赤と隣接する赤があるときに等号まで決まる。赤8点、青18点の場合は、[青を葉に移す方法](../tools/exploration/rivals/seventeenth/one/ANCHORS.md)を使うと、全青が赤に高々1点ずつ接する場合にも29辺が必要になる。
