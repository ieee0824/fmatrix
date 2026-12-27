# 木の選択と全ての部分集合和の列挙に関する文献調査

2026年12月27日。ページは特記しない限りリンク先の PDF の先頭から数える。

## 1. どの極値が既に分かっているか

$n=a+b,\ 1\le a\le b$ とする。木 $T$ の $a$ 点集合を配置とし、選択点を空いた
隣接点に一つ動かす辺を持つグラフを $F_a(T)$ と書く。[この計算モデル](../../../../../docs/TOKEN_TABLES.md)
では、最初の和と $n-1$ 本の無向辺に対応する列差が揃った時点が深さ 0 である。
生成した和からは何度でも分岐できる。配置間の距離を $d_T$ とすると、比較対象は

\[
 \min_{T:\ |V(T)|=n}\operatorname{rad}F_a(T)
 =\min_T\min_{|R|=a}\max_{|X|=a}d_T(R,X)
 =\min\{2a-1,\ a+\lfloor(b-1)/2\rfloor\}.
\]

**上の三重の最適化に同じ閉式を与えた一次資料は、今回確認した範囲では見つからなかった。**
星に限定した第1項は既知である。右辺に照らすと星が最適なのは $b\ge 2a-1$ のときに限る。
この境界を含む比較には全ての木に対する下界が要る。
当作業の[達成構成](../modes/WOOD.md)、[遠い配置の構成](WOOD.md)、
[目標数を変えられる森](../one/WOOD.md)を参照。先例が存在しないことや初出を主張するものではない。

[前回の調査](../../sixteenth/graph/RELATED.md)と重なる結果は次の3点である。

* Yamanaka ほか [Swapping Colored Tokens on Graphs §4.2、補題5・定理6、pp.8–9](https://arxiv.org/pdf/1803.06816#page=8)
  は2色間の最少交換数を最小費用の対応で求める。赤を選択、青を空きと読めば同じ問題になる。
  [§4.3、補題7・定理8、pp.10–11](https://arxiv.org/pdf/1803.06816#page=10)
  では、木の各辺 $e$ の片側を $U_e$ として
  $d_T(R,X)=\sum_e\big|\,|R\cap U_e|-|X\cap U_e|\,\big|$ を得る。両端が指定された距離は線形時間で求まる。
* Fabila-Monroy ほか [Algorithmic Distance Problems in Token Graphs §4、命題4.1・定理4.2、pp.7–9](https://arxiv.org/pdf/2612.12351#page=7)
  は $T,R$ を固定し $X$ を最大化する動的計画を時間 $O(na^2)$、空間 $O(na)$ で与える。
  [補題4.3・定理4.4、pp.9–11](https://arxiv.org/pdf/2612.12351#page=9) の直径では $R$ も最大化する。
  そこでの互いに素な両端の存在を、指定した $R$ から最も遠い配置には仮定できない。
  なお [WOOD §4.1](WOOD.md) は全ての木で上式の下界以上に遠い配置を一つ $O(n)$ で作る。
  指定した木の真の最遠点を返す保証はない。
* Acosta Troncoso、Hernández-Cruz、Trujillo-Negrete
  [Token graphs of stars 補題3.5・系3.6、pp.9–10](https://arxiv.org/pdf/2611.11191#page=9)
  は $a\ge2$ で星 $S_{n-1}$ の半径 $2a-1$ と直径 $\min(2a,n-1)$ を明記する。
  添字は葉数。$a=1$ の半径は星自体の 1 である。

## 2. 対称冪、重複配置、移送での読み替え

**同じ配置グラフ。** Audenaert、Godsil、Royle、Rudolph
[Symmetric Squares of Graphs §1、p.1](https://arxiv.org/pdf/math/0507251#page=1)
の symmetric $k$-th power は $k$ 点集合を頂点とし、対称差が辺のときに隣接する。
[Token Graphs §1、p.1](https://arxiv.org/pdf/0910.4774#page=1) の配置グラフと一致する。
対称冪のスペクトルや隣接行列のスペクトル半径は、上式のグラフ距離による半径と区別した。

**同じ場所に集めてよい配置。** Baskoro ほか
[On some metric properties of supertoken graphs 命題3.3(ii)、PDF p.7](https://combinatorialpress.com/article/um/Volume%20123/on-some-metric-properties-of-supertoken-graphs.pdf#page=7)
の半径上界は $a\operatorname{rad}(G)$。同じ点に複数個を置けるので、星の中心に全て置けば高々 $a$ 手で済む。
今回の相異なる点に置く星の半径は $a\ge2$ でこれを超える。

**木の最適輸送。** Evans–Matsen
[The phylogenetic Kantorovich–Rubinstein metric for environmental sequence samples、式(5)、p.9](https://arxiv.org/pdf/1005.1699#page=9)
は部分木の質量差の絶対値を長さに沿って積分する。
Mathey-Prevot–Valette [Wasserstein distance and metric trees 定理1.4、p.3](https://arxiv.org/pdf/2110.02115#page=3)
では有限木の辺ごとの和が明示されている。各辺の長さを 1 とし、
$\mu_X=\mathbf 1_X/a$ とすれば、上記の2色の等式と合わせて $d_T(R,X)=aW_1(\mu_R,\mu_X)$ となる。

ここから得られる緩和の範囲を確認しておく。$P_a=\{\mu:\sum_i\mu_i=1,\ 0\le\mu_i\le1/a\}$ の
極点は $\mu_X$ に尽きる。上下限の間にある成分は一つだけでは済まず、二つあれば微小量を相互に移せる。
固定した $R$ からの移送費は絶対値の和なので凸であり、**目標側**を $P_a$ に広げても最大値は変わらない。
一方、初期配置まで $P_a$ に広げると $n=2,a=1$ の1辺で両端に半分ずつ置け、半径は 1 から $1/2$ に落ちる。
連続な中心の最適化だけでは上式の離散下界にならない。

森の各根に同じ親を付け、初期に $a$ 点、目標に $t$ 点を森の中に置く場合も、
親に初期 $(t-a)_+$、目標 $(a-t)_+$ を足して両辺の総量を $\max(a,t)$ に揃えれば辺ごとの式を使える。
総量が正ならそれで正規化し、最後に掛け戻す。親の質量は外との流出入を数えるためだけに使い、
その親を容量 1 の新しい選択点とは扱わない。

**パズルの並列手。** Aichholzer ほか
[Hardness of Token Swapping on Trees §1、pp.1–2](https://erikdemaine.org/papers/TokenSwappingTrees_ESA2022/paper.pdf#page=1)
では識別できる駒に対する指定置換を扱い、並列版の1回はマッチング上の同時交換である。
今回の一つの更新は一交換であり、同一親の和を複数の子が同時に読める。マッチングの条件は課していない。

## 3. 全ての和を生成する手順と実装

1. **和の直接更新。** Robin Nunkesser
   [Revisiting Generalized Median Estimators、Algorithm 2、p.6](https://arxiv.org/pdf/2611.26848#page=6)
   は固定サイズの全組合せを revolving door 順で列挙する。5行目で初期和を作り、22–27行目で
   定期的に浮動小数の誤差を取り除きながら、通常は脱落項を引き、加入項を足して次の平均を格納する。
   この論文は原版 PDF を直接開けず、検索索引に表示された[著者・要旨](https://arxiv.org/abs/2611.26848)と
   [同論文の PDF の当該ページ](https://borowiecki.dev/pdf/2611.26848#page=6)のアルゴリズム部分を照合した。
   交換する2点を列挙する既製の実装には SageMath の
   [sage.combinat.gray_codes.combinations(n,t)](https://doc.sagemath.org/html/en/reference/combinat/sage/combinat/gray_codes.html#sage.combinat.gray_codes.combinations)
   もある。交換対を出す部分と、和を保持する部分は別である。
2. **星の辺だけの更新。** $a=b\ge2$ で、中心を除く $2a-1$ ビットの重みは $a-1$ または $a$。
   中心のビットを $a$ からその重みを引いたものにすれば、中間層の1ビット反転が中心との交換になる。
   この同型と閉路の成立条件は上記の星の論文の
   [式(3)・定理3.8、p.11](https://arxiv.org/pdf/2611.11191#page=11) に明記されている。
   Mütze–Nummenpalo [A constant-time algorithm for middle levels Gray codes §1.1、定理3と直後、p.2](https://arxiv.org/pdf/1606.06172#page=2)
   には次の $L$ 配置を $O(L+a)$ 時間、$O(a)$ 領域で出す方法と C++ 実装の案内がある。
   したがって反転位置 $i$ と向きから中心 $c$ との差 $\pm(B_i-B_c)$ を選ぶ逐次列挙にそのまま利用できる。
3. **組合せをまとめる実装。** Xi He、Zhenjiang Hu、Max A. Little
   [Functional design of efficient and parallelizable combinatorial generators using convolution、v4 §4.1、pp.6–7](https://arxiv.org/pdf/2507.03980v4#page=6)
   は二つの部分列から何個ずつ選ぶかで組合せ配列をブロック化し、行列演算で生成する。
   [§4.2、pp.8–9](https://arxiv.org/pdf/2507.03980v4#page=8) では逐次版と revolving door 順との関係も示す。
   [TREE_ORDER §§1–3](../graph/TREE_ORDER.md) と共通するのは、群の大きさを二項係数から事前に決める点である。
   後者では各子に加える差を木の辺に限り、同じ差を使う子ごとに、親の和をどの連続区間から読むかまで指定する。

**逐次と分岐の差。** $N=\binom na$ とすると、1本の列挙順で直前の和を使い続けると $N-1$ 回の依存が直列になる。
木の配置グラフで各配置に最短路上の親を一つ選んでも、更新総数は同じ $N-1$。
このとき最大依存長は初期配置の離心率になる。例えば $a=b=3$ なら、星の閉路を一列でたどると19、
星で分岐すれば5、木も選べば4である。全ての更新差を別に集めて並列に累積和を取る方式は、
複数ステップの差の和も中間値にでき、ここでの一交換の親子関係の制約から外れる。

$b>a\ge2$ では星の配置グラフの二部の大きさの差が
$\binom{n-1}a-\binom{n-1}{a-1}=\frac{b-a}{a}\binom{n-1}{a-1}\ge2$。
実際 $\binom{n-1}{a-1}\ge n-1\ge2a$ である。従って星では重複なしの一列の道さえ存在しないが、
分岐なら全配置を作れる。閉路の存在や次の組合せの列挙時間を深さの下界には使えない。

## 4. 和を逐次消費できるときの記憶量

元の $n$ 頂点の木 $T$ とは別に、全 $N$ 配置について採用する親を一つずつ決めた依存木を考える。
その木で「葉は 1、各子の値の最大値が一意ならその値、最大値が複数なら 1 増やす」
という再帰は **Strahler 数**である。Daviaud、Jurdziński、Thejaswini
[The Strahler Number of a Parity Game、p.5 冒頭](https://arxiv.org/pdf/2003.08627#page=5)
はこの一般次数での定義と、含まれる完全二分木のマイナーの最大の高さによる定義を併記している。
従って根から各経路に $h$ 回の二択を保証する細分二分木を示せば、葉を 1 と数える値は $h+1$ 以上である。

計算上の解釈も明示しておく。各和は一度だけ作り、葉も生成時に 1 語使う。出力は直ちに消費してよく、
親の最後の使用でその語を上書きできる。差の記憶を別勘定とすると、この値が和の作業語数の最小になる。
子の値を $r_1\ge r_2\ge\ldots$ とすると、最大の子を最後に回す深さ優先順で
$\max(r_1,1+r_2)$ 語で足りる。子が一つならその値で足りる。下界は実行順の混在を許しても同じである。
上位二つの子のうち先に完了する側の処理に注目する。他方が未開始なら親の和がまだ要る。
他方が開始済みなら、その部分木内に未生成の子を持つ計算済みの和が一つ以上ある。
従って先に完了する側の最大使用時には外にもう 1 語要る。各部分木単独の下界と合わせて再帰が従う。
この数え方は [TREE_ORDER](../graph/TREE_ORDER.md) の固定した親規則の検討に使える。
全結果を保存する場合や、同じ和を再計算できる場合には別の条件が要る。

調査語は token graph の radius、eccentricity、symmetric power、supertoken、2色交換、
木の Wasserstein 距離、middle levels、固定サイズの組合せ和と並列列挙。
文献と公開仕様の比較に限り、ここでは外部実装の実行や速度の比較は行っていない。
