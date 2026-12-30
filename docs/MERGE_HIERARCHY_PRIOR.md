# 順序階層の設計を既存の区間被覆、木ナップサック、整数計画と照合する

[転置の被覆数](MERGE_SCHEDULE_TRANSPOSE.md) ・ [階層の容量](MERGE_DEGREE_COVER.md) ・ [予算付き設計](MERGE_BUDGET_COVER.md) ・ [整数の厳密解](MERGE_FIXED_COVER.md) ・ [中間値の転送](MERGE_TRANSFERS.md)

行列をまだ見ていない段階で、左からどの範囲の列をまとめてよいかを決める。行列が来たら各範囲の中で二分の括弧付けを最適化する。探索の量と、できた回路を転置したときの加算数の両方を抑えるには、どのような範囲を用意すればよいか。

この問題のうち、**許された階層を型の揃った森に変換できた後は、先行制約付きナップサックの既存理論が直接使える**。価格を付ける方法、最適な部分木の入れ子性、剰余グラフの最短路、少数の選択を変える整数補正にはそれぞれ先例がある。個別に根拠が要るのは、区間被覆からその森への変換、森の特殊な形を使う誤差評価、そして全ての候補を列挙せずに選択肢を小さくできる理由である。第 7 節では、計算順を決めた後に中間値を何回読み書きするかを別に検討する。

## 1　何を比較するか

$d$ 個の有効な入力を、順序を固定した根付き階層 $H$ の葉とする。以下は $d\ge2$、最大分岐数 $B\ge2$、被覆数の上限 $w\ge1$。一子の親は縮める。各親の子を並び順のまま自由に二分化した木の集合を $\mathcal W(H)$ とする。同じ二分木を全ての出力行で使い、ある節点の列範囲に制限して係数が等しい部分和を共有する。零の部分は省く。

- $D_T(A)$ は木 $T$ で行列 $A$ を掛けるときの加算数。各内部節点で両方の子が非零になる相異なる係数列の数を足す。
- $h$ は非空の出力行数、$u$ は使用する入力位置の数。重複する出力も物理的に別の出力なら別に数える。回路を転置した加算数は $D'_T=D_T+h-u$。
- 子が $m$ 個の親で、連続部分列の全ての二分位置を調べる回数は $f(m)=(m^3-m)/6$。合計 $S=\sum f(m)$ が探索予算の単位である。$d-1=\sum(m-1)$ を引いた額を超過費 $E$ と呼ぶ。

$S$ は分割候補の個数、$D'$ は一つの右辺に対する加算回数である。いずれも実行時間、キャッシュ転送数、転置した密行列に別の回路を設計した場合の最少演算数を表す量ではない。

一つの非空区間 $I$ を、その中に丸ごと含まれる極大な $H$ の部分木で覆う。同じ親の子は連続しているので一群と数える。結果を $k_H(I)$、根全体のときは 1 とする。比較の中心は次の等式である。

$$
 C(H)=\max_I k_H(I)
 =\max_{A:\min_T D'_T(A)>0}
 \frac{\min_{W\in\mathcal W(H)}D'_W(A)}
 {\min_T D'_T(A)} .
$$

分母では列順を守る全ての二分木を許す。行列を見てから分子の $W$ を選ぶ。階層の設計時に一本の二分木まで指定してしまうと別の問題になる。

### 転置、連続子群、同時実現

転置で $h-u$ が現れる原理には、Bostan・Lecerf・Schost [Tellegen’s Principle into Practice, §3, Proposition 1](https://cs.uwaterloo.ca/~eschost/publications/p33-bostan.pdf#page=3) がある。零行と零列を除いて用いる。加算だけの補正も、単項演算が $q$ 個なら反転する辺が $2D+q+h$ 本あり、反転後は $D+q+u$ 個の節点で最初の値を加算せず受け取れることから分かる。分割の共通細分を木で計算して加算数を数える近例は Khanipov [Ensemble Computation Approach to the Hough Transform, Corollary 3.18, Algorithm 2](https://arxiv.org/pdf/1802.06619#page=11) にある。対象は集合の分割族である。

ある親の連続した子を一つにできる表現は、Bérard ほか [Perfect Sorting by Reversals Is Not Always Difficult, §3, Theorem 1, Proposition 1](https://www.cecm.sfu.ca/~cchauve/Publications/TCBB-WABI05.pdf#page=4) の線形節点における共通区間の表現と重なる。また、同じ葉集合上のクラスタの和集合が交差しなければ同時に実現できる。Schaller・Hellmuth・Stadler [A Simple Linear-Time Algorithm for the Common Refinement of Rooted Phylogenetic Trees, Lemma 0.1](https://arxiv.org/pdf/2107.00072#page=3) がこの事実を扱う。

ここで必要な接続は、比較木 $T$ と $H$ の区間が交差しても、$H$ の各親で $I\in T$ に**完全に含まれる子だけ**を残すと、任意の二つの射影は互いに素か包含関係になる点である。従って一本の $W$ が $T$ の全区間に対して最小被覆を同時に達成できる。先行行と共有できた区間をこの被覆で分ければ上界が出る。逆に全 1 の行と最悪区間の指示行の二行なら、分母は 1、分子はちょうど $C(H)$ になる。[二行での達成と各行の増分](MERGE_DEGREE_COVER.md) に詳細がある。

## 2　左右の深さだけでは決まらない

部分階層の真の非空接尾区間と真の非空接頭区間で、被覆数の最大をそれぞれ $s,p$ とする。葉では両方とも 0。子を左から $1,\ldots,m$ とすれば

$$
 s=\max_i(s_i+[i<m]),\qquad p=\max_i(p_i+[i>1]).
$$

区間の両端が別の子に入るときは

$$
 s_i+p_j+[j\ge i+2]\le w \qquad(i<j)
$$

も満たす必要がある。二つの端の間に丸ごとの子がいくつあっても一群で済む。ここが個々の葉までの深さで評価する木との違いである。

| 既存の対象 | 一致する部分 | 比較で変わる条件 |
|---|---|---|
| [Gagie, A New Algorithm for Building Alphabetic Minimax Trees, §1](https://arxiv.org/pdf/0810.5064#page=1) | 葉順と最大分岐数を固定する | 目的は $\max_i(\text{重み}_i+\text{深さ}_i)$。端の異なる二つの部分木を足す制約がない |
| [Bremler-Barr・Hendler, Space-Efficient TCAM-Based Classification Using Gray Coding, §III.A](https://faculty.runi.ac.il/bremler/papers/tcam11.pdf#page=3) | 自然二進順の接頭辞による区間分割は完全二分木での被覆。$2^q$ 葉、$q\ge2$ で最悪 $2q-2$ | 完全二分木を固定している。例えば 8 葉で 4 群、形を選べば 3 群 |
| [Rottenstreich・Keslassy, On the Code Length of TCAM Coding Schemes, Figs. 1–2, Theorem 2](https://webee.technion.ac.il/~isaac/p/isit10_code.pdf#page=3) | $q$ ビットの接頭辞符号で最悪 $q$。数値は $2^q$ 葉での最良二分木と一致する | 優先順位のある拒否と許可を重ねられる。区間 $[1,6]$ で 0 と 7 を先に拒否して全域を許可する三規則は、互いに素な三つの部分和を作る手順にはならない |
| [Alon・Schieber, Optimal Preprocessing for Answering On-Line Product Queries, §§2.1–2.2](https://arxiv.org/pdf/2406.06321#page=5) | 連続区間を既計算の積に分ける。均等二分木による方法も扱う | 半群上の一般の線形前処理では $O(\alpha(d))$ ステップで答えられる。複数の重なり合う範囲を前計算でき、単一階層の下界は適用できない |

とくに近いのは Bentley・Brown [A General Class of Resource Tradeoffs](https://doi.org/10.1016/0022-0000%2882%2990005-8) の [§2.5, pp.220–222, Definition 3, Theorems 4, 7 と §3.2.1, pp.231–232, Theorems 17–19](https://www.academia.edu/107206514/A_general_class_of_resource_tradeoffs) である。二分木では $s,p$ は根から葉までの左枝、右枝の最大本数に等しい。それぞれの上限 $a,b$ が $a+b\le w+1$ なら交差制約は自動的に満たされ、最大葉数は $\binom{a+b}{a}$。これは同論文の $(a+b,a)$ 二項木の問題と一致する。§3.2.1 の脚注が引く Sznyter の可変上限に関する学内レポートは原本未確認である。

### 多分岐の容量と対角の使い方

$N=w+1$ とし、型 $(a,b)$ は接尾・接頭のそれぞれの上限を表す。型の片側が 0 なら葉。両方が正で $a+b\le N$ のとき、次の親を使う。

$$
 (a-1,b),\quad
 \underbrace{(a-1,b-1),\ldots,(a-1,b-1)}_{0\le t\le B-2},
 \quad(a,b-1).
$$

$a+b>N$ のときは $(i,N-i)$ を $i=N-b,\ldots,a$ の順に二分だけでつなぐ。根では $i=1,\ldots,w$ の森になる。**任意形状の階層を、葉数を減らさず超過費を増やさず、この形に移せる**ことが[標準形の補題](MERGE_SMALL_COVER.md)である。形を設計する段階なので、移す前の各葉の所属まで保存する必要はない。余分な葉は連続する先頭部分への射影で落とせる。

常に $t=B-2$ を選べば、座標和が $N$ 以下の型での葉数は重み $1,1,B-2$ の Delannoy 数になる。この格子路自体は Dziemiańczuk [Generalizing Delannoy Numbers via Counting Weighted Lattice Paths, §4, p.15](https://math.colgate.edu/~integers/n54/n54.pdf#page=15) の定数重みの場合である。各歩の座標和は 1 または 2 増えるから、軸端も含む対角和は

$$
 A_0=1,\quad A_1=2,\quad A_j=2A_{j-1}+(B-2)A_{j-2}.
$$

実際に置ける最大葉数が $N_B(w)=A_{w+1}-2$ になるには、軸端二つを除いた対角全体を同時に置け、交差制約を満たす他の木でもこれを超せないことの両方が要る。数列の同定だけではこの上界は従わない。

## 3　標準形からは、先行制約付きナップサックに直接帰着する

親の中央の子を $t$ 個とすると超過費と限界費用は

$$
 g(t)=f(t+2)-(t+1)=t(t+1)(t+5)/6,\qquad
 c_j=g(j)-g(j-1)=j(j+3)/2.
$$

各親に $B-2$ 個の候補を用意し、$j$ 番目を費用 $c_j$ で開く。番号の飛びを許しても最小費用は同じである。同じ親の候補は同型の子を作るので、選んだ子を内部の選択ごと安い番号に移せる。

### 木を全て展開した場合の正確な対応

強制されている左右の二分だけで作る部分木の葉数を $\beta(a,b)=\binom{a+b}{a}$ とする。中央の候補一つを開くと、それに付随する無料の左右の二分も含めて

$$
 M_{ab}=\beta(a-1,b-1)=\binom{a+b-2}{a-1}
$$

枚が増える。さらに開ける中央の候補は別の品物として数える。各候補から根への道で最初に出会う別の中央候補を、その候補の前提にする。該当しなければ森の根である。これで全展開した問題は、各頂点 $v$ の利益 $M_v$、費用 $c_v$ を持つ森で

$$
 \min \sum_v c_v x_v,\quad
 \sum_v M_v x_v\ge d-(2^{w+1}-2),\quad
 x_v\le x_{\mathrm{parent}(v)},\quad x_v\in\{0,1\}
$$

となる。親への不等式は根以外に課す。葉数の下限を超えてよいのは、余りを最後に射影できるからである。逆に任意の標準形はこの品物選択に戻せる。なお、安い番号に詰める前の割高な選択も全て実費そのままで対応する、という主張ではない。

これは Wierz [Algorithms and Complexity Results for Packing and Covering Problems…, §2.3, pp.53–54, 式 (2.5)](https://publications.rwth-aachen.de/record/720159/files/720159.pdf#page=56) の先行制約付きナップサック被覆そのものである。費用に上限を置いて葉数を最大化する向きは Boland ほか [Clique-based facets for the precedence constrained knapsack problem, §1](https://optimization-online.org/wp-content/uploads/2006/01/1322.pdf#page=1) の設定に入る。一般の場合の計算困難性を、二項係数の利益と同型の兄弟しかない今回の部分族へそのまま移すことはできない。

### 価格を付けると何が既知か

葉 1 枚の価格を $\rho\ge0$ とし、得点を $\rho\,\text{葉数}-E$ とする。候補の重みは $\rho M_v-c_v$ である。根からの連結性を守って正味の価値のある部分木だけを開く計算は、Carlson・Eppstein [The Weighted Maximum-Mean Subtree and Other Bicriterion Subtree Problems, §§4.1–4.2, Lemma 4, Theorem 3](https://arxiv.org/pdf/cs/0503023#page=7) のアフィン重み付き部分木に一致する。明示された $T$ 頂点の木では全価格の折れ点を $O(T\log T)$ 時間で求められる。

同じことを最大閉包と見ると、$\rho>0$ のとき得点を $\rho$ で割り、パラメータ $\lambda=1/\rho$ で $M_v-\lambda c_v$ を使えばよい。Dose・Furini・Locatelli [Parametric Maximum Closure on Precedence Forests, v2, §1, 式 (1), Proposition 1.1, Definition 1.2](https://arxiv.org/pdf/2606.22018v2#page=2) の入れ子の最大解と各頂点の閾値が使える。容量一つを足した線形緩和と価格の関係は Byun・Dimitrakopoulos [§§3.1–3.2, 式 (8)–(10), Theorem 2](https://www.gerad.ca/en/papers/G-2013-60.pdf#page=8)、上の三著者の[旧稿 v1, §4, Theorem 3](https://arxiv.org/pdf/2606.22018v1#page=16) に明示されている。旧稿と改訂稿では題名と定理番号が異なる。

ここでの計算上の利点は、同型の部分問題を毎回展開せず、価格を固定したら $O(w^2)$ 個の型で値を共有できることにある。最高得点 $V$ は両軸で $\rho$、内部で

$$
 V_{ab}=V_{a-1,b}+V_{a,b-1}
 +\sum_{j=1}^{B-2}\max(0,V_{a-1,b-1}-c_j).
$$

全体は対角の和。限界費用の順序から最後に開く番号を探せる。全展開した品物数は $d$ に制限されず、全開時の葉数 $N_B(w)$ とともに大きくなり得る。明示された森を入力とする既存計算量の $T$ に型数だけを代入するのは正しくない。

## 4　数え上げの圧縮と整数性の境目

型 $(a,b)$ の親が $m_{ab}$ 個あり、その全てで中央の子の合計が $u_{ab}$ 個とする。両座標が正で $a+b\le N$ の型について、領域外の変数を 0 とすれば

$$
 m_{ab}=[a+b=N]+m_{a+1,b}+m_{a,b+1}+u_{a+1,b+1},\qquad
 0\le u_{ab}\le(B-2)m_{ab}.
$$

葉数は $2^{w+1}-2+\sum u_{ab} M_{ab}$。$m>0$ 個の親に $u=qm+r$ 個、$0\le r<m$ の中央の子を置く最小費用は $(m-r)g(q)+r g(q+1)$ である。$r=0$ なら後項を省き、$m=u=0$ の費用は 0。限界費用が増えるので、大きい親から小さい親へ移す交換で分かる。この一段は分離可能な限界配分の古典的な場合で、Federgruen・Groenevelt [The Greedy Procedure for Resource Allocation Problems, p.909, Theorem 2](https://business.columbia.edu/sites/default/files-efs/pubfiles/4071/federgruen_greedy_procedure.pdf#page=1) が理論的背景を整理している。すべての親に同一の決定を強制すると、余り $r$ の選択が失われる。

**整数の出現回数からの復元。** 型を非終端、$t$ の選択を一つの生成規則とする。人工的な開始記号から対角の全型を生成し、軸上は葉として終端にする。Kopczyński [Complexity of Problems of Commutative Grammars, p.7 の Euler 条件と連結性、§2.4 の Lemma 2.8 と Theorem 2.9](https://arxiv.org/pdf/1501.04245#page=7) は、規則の使用回数と導出木の対応を与える。ここではどの生成でも $a+b$ が減るため、正の出現は必ず開始記号まで遡れる。回数を対角から小さい型へ配り、各規則で左右の順を元に戻せばよい。順序木を忘れて回数だけにできるのは、同型のコピーを交換しても費用も葉数も変わらないためである。

**実数に緩めたとき。** $t$ を選ぶ親の個数を $x_{abt}$ として $m_{ab}=\sum_t x_{abt}$、$u_{ab}=\sum_t t x_{abt}$ とする。非負性と上の収支だけなら、実数解は整数の森の凸結合である。実際、各型が出現するたびに確率 $x_{abt}/m_{ab}$ で $t$ を選ぶ。出現しない型は無視する。大きい対角から期待値を取ると、生成回数の期待値は与えた $x$ に一致する。有限の木だけが出るので、これで凸結合が得られる。**その後に葉数の下限を一つ加えると、期待値だけが下限を満たす混合も許される。** 例えば $B=4,w=4$ で $(E,\text{葉数})=(4,36),(8,40)$ の混合は $(7,39)$ を与える。整数の森で 39 葉には 8 が必要である。

動的計画の 0–1 拡張定式化を直接引用する際にも条件がある。Martin・Rardin・Campbell [Polyhedral Characterization of Discrete Dynamic Programming](https://doi.org/10.1287/opre.38.1.127) の定理を載せた Buchanan・Butenko [Theorem 2, p.13, 条件 3(b)](https://optimization-online.org/wp-content/uploads/2014/09/4540.pdf#page=13) では、同時に使う子問題の参照集合が互いに素である。Loos [§5.1, Definition 5.1 の条件 (*), Theorem 5.7](https://d-nb.info/1047203405/34#page=124) にも枝間の非交差条件がある。型を共有した表では左右の子から同じ型へ降り、同じ中央型が複数回現れる。出現回数が 1 を超えるこの表には、上の直接証明を使う方が明確である。

## 5　予算の丸めは何を守るかで分かれる

価格付きの対角和を $V^*(\rho)$ とし、$E_{\rm LP}(d)=\sup_{\rho\ge0}(\rho d-V^*(\rho))$ と置く。これは前節の収支に葉数制約を加えた線形緩和の値である。第 3 節で番号を飛ばした選択肢を含めた場合も、個々の森を安い番号に詰めてから混合できるため、この下限値は同じである。最大分岐数と被覆数を固定したときの最小超過費を $E_{\min}(d)$ と書く。以下は $B\ge3$、$d\le N_B(w)$ の場合である。

### 既存の木ナップサックの丸めをそのまま用いる

Linhares・Swamy [Improved Algorithms for MST and Metric-TSP Interdiction, §3, Theorem 4, Corollary 6](https://www.math.uwaterloo.ca/~cswamy/papers/mst-interdiction-icalpfnl.pdf#page=6)（[長い版の Theorem 3.1, Corollary 3.3](https://www.math.uwaterloo.ca/~cswamy/papers/mst-interdiction-arxiv-nocomt.pdf#page=6)）は、頂点を選ぶと子孫を全て選ぶ問題を扱う。第 3 節では逆に祖先を要求したが、**選ばなかった候補**を変数にすれば直接適用できる。

全開の森から、失う葉数を $N_B(w)-d$ 以下に抑えつつ節約額を最大化する。候補の重みを $M_v$、価値を $c_v$ とすれば、同論文の木ナップサックである。仮想根を加えて森を一本にする。同論文の丸めで失う価値の上限は、一つの祖先鎖上の価値の合計の最大値である。中央の子に降りるたびに両座標が 1 以上減るので、$c_{\max}=c_{B-2}$ と書けば

$$
 E_{\min}(d)\le E_{\rm LP}(d)
   +\max_{\text{鎖 }J}\sum_{v\in J} c_v
 \le E_{\rm LP}(d)+\lfloor(w+1)/2\rfloor c_{\max}.
$$

この対照は、森が明示されている場合の多項式時間と、鎖の長さに依存する費用保証を与える。同論文の系では、解で全て節約済みの深さを鎖の課金から外せる。

### 被覆数を固定したまま費用差を抑える

[固定分岐数の厳密解の第 3 節](MERGE_FIXED_COVER.md) は

$$
 \lceil E_{\rm LP}(d)\rceil\le E_{\min}(d)
 \le \lceil E_{\rm LP}(d)\rceil+c_{\max}-1
$$

を示す。ここでは鎖の長さが消える。価格最適な二つの森の間を移る際に、ある候補を開いて子をまだ完成していない段階でも、その部分の得点が次の支払いに足りることを使う。最初の安い候補と同じ親の後続候補で、開いた先が同型であることが効く。

この強さは、利益が下降する一般の先行制約付きの森からは出ない。反例として、費用 20、利益 4 の根、その下に費用 20、利益 2 の子を一つ、その下に費用 2、利益 1 の葉を 15 個置く。要求利益 6 には整数で 40 必要である。全てを $2/7$ ずつ選べば利益 6、費用 20 で、線形緩和値は高々 20。最大費用は 20 なので上の式の右側は高々 39 になり矛盾する。各辺で利益は半減し、費用も実際の $c_1,c_5$ である。この森には高価な候補と同型の安い兄弟がない。

### 費用を固定し、被覆数の方を高々一つ増やす

[二つの予算の下での設計](MERGE_BUDGET_COVER.md) は別の丸めを使う。最後の大きな追加部分木だけが必要葉数を超えるとき、そこから $k$ 枚を取り出す。$R$ 葉の木で、子が $m$ 個の親の超過費 $g(m-2)$ を $m-1$ 個の隣接境界に等分する。末尾と先頭の間の架空の境界は 0 とする。長さ $k$ の循環窓の内部境界の重みは平均で元の超過費の $(k-1)/R$ 倍。最小の窓を選び、折り返したときは二つの連続部分への射影を二分で結ぶ。

平均以下の窓の存在は二重計数である。別途必要なのは、射影後に残った境界で親の新費用を払えることと、被覆上限を $w+1$ とした**新しい対角の一枠**に断片を移して元の親の追加料金を避けることである。Ravi・Goemans [The Constrained Minimum Spanning Tree Problem, §3, Theorem 3.1, Lemma 3.2](https://math.mit.edu/~goemans/PAPERS/RaviGoemans-1996-TheConstrainedMinimumSpanningTreeProblem.pdf#page=6) も支持価格を挟む解を使って一方の資源を加法的に緩めるが、全域木の一辺交換を使う。森の中で候補を一つ開くことは部分木全体の追加を伴い得る。二つの加法保証は単位も異なる。

## 6　整数解を得るための二つの既存手段

### 小さい候補一覧への分解と多肢選択

[固定分岐数の厳密解の第 4～5 節](MERGE_FIXED_COVER.md) は、最高得点からの不足 $\delta$ を候補ごとの非負な不足に分ける。閉じるだけで不足が $c_{\max}$ 以上なら、到達時には必ず開く。逆も同様に判定する。決まらない候補で初めて止まり、そこから下の選択全体を一つの一覧にする。一覧が互いに独立になって初めて多肢選択ナップサックが使える。

この段階で重要なのは、得点の低さから実費の小ささを直ちには言えないことである。得点は葉数の価値と費用の差だからである。ここでは任意の型 $U$ の内部の超過費 $p$ に対して

$$
 p\le V(U)^2+(5+4c_{\max})\delta
$$

を別に証明し、必要な一覧の実費を $8c_{\max}^2+6c_{\max}$ 以下に抑える。これにより葉数や総予算が大きくても、分岐数だけで候補の費用幅を制限できる。

この後の近接性は既知の理論に近い。Polak・Rohwedder・Węgrzycki [Knapsack and Subset Sum with Small Items, Lemma 2.1](https://arxiv.org/pdf/2105.04035#page=7) は、差を正負交互に足し、同じ途中和が出たら交換する議論で、最大品物サイズの 2 倍の個数差を得る。Pawlewicz [Multiple-Choice Knapsack with Small Items, Proposition 3, Lemmas 7–8, Proposition 9, Corollary 10](https://drops.dagstuhl.de/storage/00lipics/lipics-vol388-esa2026/LIPIcs.ESA.2026.29/LIPIcs.ESA.2026.29.pdf#page=5) は、各クラスから一品選ぶ問題で、基準解、変更候補の削減、符号付き費用差の DP を与える。Theorem 1 による値の計算量は明示された候補総数 $n$、クラス内重量幅の最大 $L$ に対して $O(n+L^4)$ で、連続する複数の容量の値も得られる。

利用するなら、各一覧の費用を重量、葉数を利益とし、余分な葉を許す。総費用の上限ごとに最大葉数を調べ、$d$ に届く最初の容量を選ぶ。一方、[実装](../factorgrid/merge_budget_fixed_menu.go)は、目標を超える側に実現可能な基準解を取り、そこから下に費用を修正する。基準の超過と各一覧の費用を $L$ 以下に抑え、費用差の和が 0 の非空部分を基準に戻すことで変更数 $2L$ 以下を直接示す。全てのコピーを明示せず同じ一覧・同じ基準ごとに $2L$ 個だけ残す。上の論文の計算量を実装の計算量と読み替えることはできない。

### 剰余グラフで下界を強くする

[整数費用の剰余下界](MERGE_RESIDUE_INTERVAL.md)では、同じ最高得点を取る二つの森が目標葉数を挟む価格 $P/Q$ の直前の森を基準に、葉数と超過費の変更 $(\Delta\ell,\Delta E)$ に差額 $Q\Delta E-P\Delta\ell$ を付ける。葉を一枚捨てる変更は差額 $P$。差額 0 で増やせる最小の正の枚数を $G$ とし、差額を辺長として葉数の変化を法 $G$ で追う。

合同式と非負整数変数を剰余上の最短路にする部分は古典的である。Aráoz ほか [Cyclic Group and Knapsack Facets, §1.1, 式 (1.3)–(1.5)](https://doi.org/10.1007/s10107-003-0390-x) は基底変数の非負性を外す群緩和を述べる。Lyu・Nosrat・Schaefer [Inverse of the Gomory Corner Relaxation of Integer Programs, §2.2, Lemmas 1–3](https://arxiv.org/pdf/2410.22653#page=3) に剰余を頂点にする明示的な構成がある。

ここでの追加作業は、実際の木の全ての変更を、下界を弱める向きでこの辺に分解することである。最短路で同じ安い変更を何度でも使えても、実際の親の個数が足りるとは限らない。下界に一致する森の復元まで確かめたときに限り、最小費用が確定する。特定の整数計画の単体法基底から出る群緩和と完全に同じであるとの同定までは行っていない。

## 7　計算順を固定した後の転送数

[転送の独立した検査モデル](MERGE_TRANSFERS.md)は、既に作った回路の定義と使用の順序を入力にする。ここでの $F$ は高速側の位置数、$P$ は同時に生きる値の最大数とする。前節までの価格の記号とは別である。一時的な演算レジスタは別枠で、各時刻に作るか読む中間値は一つ。再計算と、同じ値を両側に持ち続けることを許さず、正転と転置で同じ配置記録を逆向きにたどる。

同じ値の連続する二時刻を結ぶ半開区間を「間隔」とする。全体で $G$ 間隔、$V$ 個の値がある。高速に保ち通せなかった間隔を $r$ 個、同じ値についてそうした間隔が続くまとまりを合計 $b$ 本とする。低速側の明示的な読み書きは次のように数えられる。

| 向き | 読出し | 書込み | 条件 |
|---|---:|---:|---|
| 正転 | $r$ | $b$ | 値は生成後に変わらない。連続して低速側に置く間の再書込みは要らない |
| 転置 | $r$ | $r$ | 各使用で寄与を加え、更新後の値を次へ渡す |

各重みを $\alpha,\beta\ge0$ とすると価格は $(\alpha+2\beta)r+\alpha b$。まずこれを下界として最小化し、後で同じ費用で実際の配置が作れることを示す。間隔の選択と、有限の低速領域での配置は二段階の問題である。

### 個数を最大化する部分には線形時間の先行法がある

転置だけなら、同時に重なる間隔が高々 $F$ 本となる最大本数の集合を選ぶ。これは Carlisle・Lloyd [On the k-coloring of intervals, §2, Theorems 1–2, §4 の Register allocation](https://www.eecis.udel.edu/~elloyd/papers.d/kcoloring.pdf#page=6) で $k=F$ とした問題そのもの。端点が整列済みなら $O(G+F)$ 時間の手法がある。時刻列から開始順と終了順の両方が得られ、同じ時刻は終了を開始より先に扱えば半開区間に合う。使用時に必ずレジスタを占有し、定義時は常にメモリに書く同論文の実機モデルと、ここでの転送単位は異なる。直接使えるのは区間選択の定理である。

[検査器の貪欲法](../tools/mergecheck/transfers/trace.go) は開始順で容量超過時に最も遅く終わる間隔を外し、時間は $O((G+V)\log(2+F))$。同論文の終了順アルゴリズムとは手順が違う。従って、転置のための保持本数を最大化する部分には、実装より漸近的に速い直接の対照がある。

ページ要求を次の利用までの区間にする先例は López-Ortiz・Salinger [Minimizing Cache Usage in Paging, Definition 2, Lemma 1](https://cs.uwaterloo.ca/research/tr/2012/CS-2012-15.pdf#page=5) にもある。要求自身のために 1 枠を取るので、そこでの $k-1$ 台とこちらの $F$ 枠を区別する。Berger・Beckmann・Harchol-Balter [Practical Bounds on Optimal Caching with Variable Object Sizes, §§4.2–4.3, Definitions 1–2, Theorem 1](https://www.pdl.cmu.edu/PDL-FTP/associated/pomacs32-berger.pdf#page=10) は要求間の保持を変数にして最小費用流を作る。サイズが異なる場合の分数流による上下界も扱う。今回の値はすべて 1 枠である。

### 連続する保持の利得も、既知の経路問題に書き直せる

$c=\alpha+2\beta$ とする。高速に保持した間隔のうち、同じ値で連続する部分の本数を $a$、最初と最後の間隔を高速で保持した値数をそれぞれ $f,l$ と書く。値ごとに高速・低速の部分を交互に数えると $b=V+a-f-l$。全て低速の費用 $cG+\alpha V$ からの節約額は、次の二種類の利得の和になる。

1. 一つの保持間隔 $i$ に $c-\alpha+\alpha[i\text{ が最初}]+\alpha[i\text{ が最後}]$。
2. 同じ値の隣り合う二間隔をともに保持したら $\alpha$ を一度追加する。

確かに連続保持の本数は「保持間隔数から隣接して保持した対の数を引いたもの」である。一つ目だけなら Carlisle・Lloyd [§3, Lemma 4, Theorem 3](https://www.eecis.udel.edu/~elloyd/papers.d/kcoloring.pdf#page=8) の重み付き区間彩色と同じ。二つ目は各間隔の独立な重みにはできない。

二つを含む場合も、各間隔を一つの頂点とし、時間が重ならず後に続けられる間隔対に有向辺を張れば、**頂点を共有しない高々 $F$ 本の経路**で表せる。各頂点に一つ目の利得、同じ値の直後の間隔へ進む辺だけに二つ目の利得を置く。実際、連続して選んだ同じ値の区間を先に連結してから彩色すれば、欲しい隣接利得を全て同時に受け取れる。逆に経路の頂点は保持可能な集合であり、経路が取る利得はその集合の節約額を超えない。空の経路を許し、利得の符号を反転すれば、Pirsiavash・Ramanan・Fowlkes [Globally-Optimal Greedy Algorithms for Tracking a Variable Number of Objects, §4, 式 (7)–(8), §4.1, Fig. 3](https://vision.ics.uci.edu/papers/PirsiavashRF_CVPR_2011/PirsiavashRF_CVPR_2011.pdf#page=3) の遷移費用付き経路を選ぶ最小費用流と同型になる。同論文の応用は物体追跡である。

この直接構成では時間順に並べられる組が $O(G^2)$ 個ある。[検査器の流れ](../tools/mergecheck/transfers/flow.go)は、一般の遷移を時刻順の共通経路で表し、連続する保持だけが開始料金を再び払わずに進めるようにする。これで頂点と辺は $O(G+V)$ 個になる。全ての長さの保持列を独立した重み付き区間として並べるだけでは、重なる二つの列を別の色で同時に採用し、一つの保持を二重に数える危険がある。元の間隔を容量 1 で表す必要がある。

### 書戻し、近似率、低速位置の個数

- Farach-Colton・Liberatore [On Local Register Allocation, §§4.2–4.5, 式 (2.1) 以下](https://scispace.com/pdf/on-local-register-allocation-45l38pg2ry.pdf#page=18)（[掲載誌](https://doi.org/10.1006/jagm.2000.1095)）は読出しだけなら流れで扱い、退避の要否を変数に加えて一般の場合を扱う。Braun・Hack [Register Spilling and Live-Range Splitting for SSA-Form Programs, §2, Algorithm 1](https://pp.ipd.kit.edu/uploads/publikationen/braun09cc.pdf#page=3) では再読出し後も古いコピーが使えるため、一度しか定義しない値の退避は高々一度で済む。ここでの $b$ 回は、両側にコピーを残せない条件の費用である。
- Beckmann ほか [Writeback-Aware Caching, §3, §§5.1–5.3, Theorem 5.1](https://www.pdl.cmu.edu/PDL-FTP/Storage/2020.apocs.writeback.pdf#page=8) は、読出しを最小にする方策に対して、書戻し数が読出し数以下であることから $1+\omega$ の保証を与える。今回も $b\le r$ を使えば、$c>0$ で $1+\alpha/c$、等重みで $4/3$ が出る。**比を得る不等式自体には同じ先例がある。** 一般の読み書き列に対する同論文の困難性も、逆に今回の厳密解も、相手側の問題にそのままは移らない。
- Hong・Kung [I/O Complexity: The Red-Blue Pebble Game, §2](https://www.eecs.harvard.edu/~htk/publication/1981-stoc-hong-kung.pdf#page=2) は同じ頂点に両色の石を置ける。Dauvergne・Hascoët [The Data-Flow Equations of Checkpointing in Reverse Automatic Differentiation, §3, Fig. 2](https://www-sop.inria.fr/tropics/papers/DauvergneHascoet06.pdf#page=3) は再実行に必要な状態の保存を扱う。今回の一つの配置を両方向から読むという条件とは異なる。

これらの区間選択の定理だけでは、残った値の置き場所は決まらない。[転送の第 3 節](MERGE_TRANSFERS.md) は、追加可能な保持がないとき、低速側の位置が同時生存数の下界 $\max(0,P-F)$ 個だけで足りることを示す。低速へ行く値を開始の古い順に置き、待機中は空いた高速位置を貸す。最初の低速間隔には、確保済みの高速間隔だけで全高速位置が埋まる切れ目があるため、待機は次の使用に間に合う。費用が同点なら $r$ の少ない方を取れば、保持を追加できない条件も満たす。転置では同じ移動を逆順に行う。これは、二方向の費用を同時に達成するために必要な構成である。

## 8　主張をどこに置くか

| 主張 | この調査での判定 |
|---|---|
| 二項木、重み付き格子路、木の価格付き閉包、規則の出現回数、剰余最短路、近接性、区間選択、経路の費用流 | 直接の先例または既知問題への帰着がある |
| 全区間の最小被覆と転置の最悪比の一致、費用を保つ任意形状の対角への変換 | 既知の個々の道具に加えて、完全に含む子への射影と、離れた子に対する交差条件の証明が要る |
| 最大限界費用だけでの整数誤差、小費用幅の独立な一覧への分離、被覆数の加法 1 での窓の移設 | 一般の森への既存の丸めだけでは導けない。特に第 5 節の反例は、下向きに利益が小さくなるだけでは足りないことを示す |
| 正転と転置の転送数の同時達成 | 既知の区間・経路選択を利用できる。最小の低速位置数で、転送を増やさず一つの配置を逆に読めることは別の命題である |

ここで確認したのは文献中の定理とこのモデルとの包含関係である。最後の三行について、仮定も結論も一致する先行定理は今回確認した資料からは特定できなかった。別名の定式化や未確認の原稿が残るため、これだけで優先権は主張できない。
