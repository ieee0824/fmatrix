# 列の逆消去と独立因子の併合に関する先行研究

[ORDER.md](ORDER.md) で扱う三つの最適化を分けて照合した。**各段の余分な加算数の最大値**は単調な費用の下での既知の順序決定問題に帰着する。**余分な加算数の合計**に対しては、直積の各因子内の順序を固定すると既知の平行鎖の併合問題になる。**直積因子の発見**にも関係データベースでの先行研究がある。

以下では読んだ版のページを示す。式への代入、境界の扱い、短い証明は今回の費用を使って書き下した。優先権や新規性は判定しない。

## 1. 最大段余分を最小にする逆消去

### 最大値の問題を定める

列集合を $V$、列数を $n$、重複を除いた非空の二値行集合を $F$ とする。表を作る順序の末尾から列を選ぶ。残る列の集合が $U$ のとき、列 $j$ について

$$
A_b(j,U)=\{\pi_{U\setminus\{j\}}x:x\in F,\ x_j=b\},\qquad
u_b=|A_b\setminus A_{1-b}|,\qquad
p(j,U)=\min(u_1,u_0+\lambda).
$$

ここで $\lambda=0$ は反転の初期加算を別に扱い、$\lambda=1$ はその一回を含める。$j\notin U$ にも同じ式を使える。$U$ を小さくすると、射影 $Q$ に対し $Q(A)\setminus Q(B)\subseteq Q(A\setminus B)$ なので $u_0,u_1$ は増えない。従って $p$ は集合の包含に関して単調非減少である。反転禁止の $u_1$ にも、分裂分を含む $\min(|A_1|,|A_0|+\lambda)$ にも同じ議論が使える。分裂数 $|A_0\cap A_1|$ 単独の単調性は必要ない。

### 一般化コアのしきい値消去

Batagelj と Zaveršnik の [Generalized Cores, §2, pp.2–3, 定理2.1・系2.2](https://arxiv.org/pdf/cs/0202039#page=2) は、頂点と集合から実数を返す単調な関数を使う。水準 $a$ 未満の頂点を任意の順に消して得る集合が一意な $p$-core になる。水準を上げるとコアは入れ子になる。

各列を頂点とし、上の $p$ をそのまま使う。余分を整数 $t$ 以下に抑えたいときの水準は **$t+1$** である。$p\le t$ をすべて消した後の集合を $C_{t+1}$ とする。非空の $U$ が障害になる条件は $\min_{j\in U}p(j,U)>t$ で、すべての障害が $C_{t+1}$ に含まれる。定理2.1に隣接点だけで計算できるという条件はない。同論文 §3 の高速化に必要な局所的な更新費用は、この帰着からは得られない。

### 順序決定の定理への直接の帰着

Boyd と Faigle の [An Algorithmic Characterization of Antimatroids, pp.199–200, §3](https://ris.utwente.nl/ws/files/6708688/Boyd90algorithmic.pdf#page=3) は、選んだ順序の各接頭辞で「最後の要素と、その要素を含む集合」に対する費用を評価し、その最大を最小にする minmax nesting problem を定義する。[定理5.1とその証明、p.202](https://ris.utwente.nl/ws/files/6708688/Boyd90algorithmic.pdf#page=6) は、集合が増えると費用が増えない場合について、貪欲法で各長さの最適解が得られる条件を与える。

本件では、各列を高々一度だけ消去する任意の順序を許す。実行可能集合はべき集合で、アンチマトロイドの特別な場合である。$D$ を消去済みの列集合とし、消した直後の集合を引数とする同論文の費用を

$$
f(j,D)=p(j,(V\setminus D)\cup\{j\})
$$

とすれば、$D$ が増えるほど $f$ は増えない。直前までの最大値が共通なので、次の段の $p$ が最小の列は接頭辞全体の最大値を最小にする選択でもある。

Kempner と Levit の [Correspondence between two antimatroid algorithmic characterizations, §3 式(3)–(5)・定理3.1、pp.4–5](https://www.combinatorics.org/ojs/index.php/eljc/article/download/v10i1r44/pdf/#page=4) は、次の要素を選ぶ**前**の集合 $X$ に対する単調な linkage を使う。$\pi(j,X)=p(j,V\setminus X)$ とすれば、その Chain Algorithm はこの逆消去である。[§4 式(6)・定理4.4、pp.6–8](https://www.combinatorics.org/ojs/index.php/eljc/article/download/v10i1r44/pdf/#page=6) は最大値を最小にする列と、最小 linkage を最大にする集合との対応を示す。二つの記法の変換は $f(j,X\cup\{j\})=\pi(j,X)$ である。

### 途中で止める場合の式

本件のように列を自由に選べる場合、任意の $1\le k\le n$ について次の式で照合できる。$U_i$ は第 $i$ 列を消す直前の残集合で、左辺は長さ $k$ の異なる列からなる順序全体で最小を取る。

$$
B_k=\min_{j_1,\ldots,j_k}\ \max_{1\le i\le k}p(j_i,U_i)
=\max_{\substack{U\subseteq V\\ |U|>n-k}}\ \min_{j\in U}p(j,U).
$$

任意の長さ $k$ の順序は右辺の各 $U$ に少なくとも一度当たる。最初に当たる段では $U_i\supseteq U$ なので右辺が下界になる。一方、最小の $p$ を選ぶ逆消去では毎回 $U_i$ 自体が右辺の候補であり、各段の費用は右辺以下である。一つの貪欲順がすべての $k$ に同時に使える。$k=n$ が [ORDER.md](ORDER.md) の全長の式になる。

従って $B_k\le t$ と $|C_{t+1}|\le n-k$ は同値である。上限を一度も超えずに先頭から消せる最大列数は $n-|C_{t+1}|$。一方、**途中で超過を許した全順序**で超過段数を最小にすると、求める量は全障害に交わる最小集合の大きさになる。各障害で最初に消す列が必ず超過し、逆に全障害に交わる集合を先に消せば残りはしきい値以下で消せるためである。コアの大きさとは一般に異なる。例えば $F=\{100,010,001\}$ では $t=0$ のコアの大きさは3、超過は最初の1段で済む。最大値に対する定理は合計に対する貪欲法の保証を与えない。

## 2. 直積の各因子内の順序を固定したときの合計

### 逐次検査の費用式と一致する部分

$F=\prod_i F_i$ が互いに素な列集合上の正確な直積で、各因子の逆消去順を固定したとする。現在の一因子での状態数を $c$、一段で減る状態数を $\Delta$、他因子の現在の状態数の積を $q$ とする。以下の $u_b$ はその因子だけで数える。整数 $q\ge1$ と $\lambda\in\{0,1\}$ について

$$
\min(q u_1,q u_0+\lambda)
=q e+\varepsilon,\qquad
e=\min(u_1,u_0),\qquad
\varepsilon=\lambda\,{\bf1}_{u_0<u_1}.
$$

$u_0<u_1$ なら $q(u_1-u_0)\ge1$ なので、反転の初期加算を含めてもこの等式が成り立つ。因子内の順序を固定すると $\sum\varepsilon$ は併合順によらない。ここで $\lambda$ を2以上にすると、例えば $u_0=0,u_1=1,q=1$ で同じ分離が破れる。

一段のパラメータを $\alpha=e/c$、$\rho=(c-\Delta)/c$ とする。全体の状態数 $N=qc$ は一段で $\rho N$ に変わり、費用の可変部分は $N\alpha$ である。初期の状態数を $M=|F|$ とすると、併合順 $L$ に対する総余分は

$$
\sum_j\varepsilon_j+
M\sum_{i=1}^n\alpha_{L_i}\prod_{h<i}\rho_{L_h}.
$$

Rostami・Creemers・Wei・Leus の [Sequential testing of n-out-of-n systems: Precedence theorems and exact methods, KBI 1806, §2, p.3](https://lirias.kuleuven.be/server/api/core/bitstreams/92421a4b-beeb-42db-a9ec-cceed1224d4a/content#page=4) の検査費用に $\alpha$、成功確率に $\rho$ を代入すると、和の部分は最初の失敗で止める検査の期待費用と一致する。先行制約は各因子ごとの鎖である。実際の表構築は確率的な停止を使わず、積は残り状態数の比を表す。同論文の一般の先行制約に対する解法を必要とするわけではない。

### 逆転したブロックを併合してよい理由

Yasuki Sekiguchi の [Optimal Schedules under Series-Parallel Precedence Constraints, pp.101–104, 仮定1–4、定理1・3](https://eprints.lib.hokudai.ac.jp/repo/huscap/all/30710/13_P100-115.pdf#page=3) は、各鎖で順序の制約と優先順位が衝突する隣接仕事を複合仕事に置き換え、残った鎖を優先順位で併合する平行鎖アルゴリズムを与える。定理1はある最適解で衝突した二仕事を連続させられること、定理3はこの二段階の手順の最適性を保証する。

ここで仕事を $(\alpha,\rho)$ とし、連続ブロックを

$$
\alpha_{AB}=\alpha_A+\rho_A\alpha_B,\qquad
\rho_{AB}=\rho_A\rho_B
$$

で表す。次の四点で同論文の仮定を満たす。

1. 順位は $R=\alpha/(1-\rho)$ の昇順とする。$\rho=1,\alpha>0$ は最後、$(0,1)$ は恒等変換なので一旦除いてよい。同率は鎖の順序を保つように決められる。
2. $AB$ の方が $BA$ より高くない条件は $\alpha_A(1-\rho_B)\le\alpha_B(1-\rho_A)$ である。したがって制約がなければ隣接交換により順位順が最適になる。
3. 同じ部分列を並べ替えても $\rho$ の積は不変で、部分列の費用差は先行部分の正の $\rho$ の積を掛けた分だけ全体に反映される。
4. 任意の部分列を上の複合仕事で置き換えても、前後の仕事によらず費用差はゼロになる。

同じ因子の連続区間 $B$ の開始状態数を $c_0$ とすると、途中までの $\rho$ の積はその時点の $c/c_0$ である。従って $\alpha_B=\sum_{j\in B}e_j/c_0$、$1-\rho_B=\sum_{j\in B}\Delta_j/c_0$ となり、順位は **$\sum e_j/\sum\Delta_j$** で比較できる。この単純化は同じ因子の区間で使う。異なる因子を含む区間には一般の合成式が必要である。

データベース分野でも Krishnamurthy・Boral・Zaniolo の [Optimization of Nonrecursive Queries, §4.2 補題1、p.132](https://web.cs.ucla.edu/~zaniolo/papers/vldb86b.pdf#page=5) は同じ隣接部分列交換の式を導く。同論文の $T=\rho,\ C=\alpha$ とすると、$C>0$ のとき順位 $(T-1)/C$ は $R$ の負の逆数で、順序は同じである。[§§4.3–4.4、pp.133–134、Algorithm OPT](https://web.cs.ucla.edu/~zaniolo/papers/vldb86b.pdf#page=7) でも順位の逆転を複合化で解消する。同論文が先行研究に帰している補題と一般証明について、ここでは掲載された交換式と手順、上の Sekiguchi の定理を照合した。

### 重み付き単調回帰の併合手順としても書ける

各因子内の列で $(e,\Delta)=(0,0)$ を一旦外し、重みと観測値を

$$
v_j=e_j+\Delta_j,\qquad y_j=e_j/v_j
$$

と置く。任意の連続区間の加重平均は $\sum e_j/\sum(e_j+\Delta_j)=R/(1+R)$ である。$\Delta=0,e>0$ でも重みは正で平均は1になる。従って同一因子内の率の逆転を併合する操作は、非減少の重み付き単調回帰で使う pool-adjacent-violators algorithm（PAVA）の操作と一致する。

Henzi・Mösching・Dümbgen の [Accelerating the Pool-Adjacent-Violators Algorithm for Isotonic Distributional Regression, §3.1、pp.2637–2639、Fact 1・2 と Standard PAVA](https://link.springer.com/content/pdf/10.1007/s11009-022-09937-2.pdf#page=6) は非増加の向きなので $-y_j$ を入力する。同論文の手順では同率もまとめる。同率を別ブロックで残す場合も順位は変わらない。外した列は同一因子の前後関係を保って戻せる。この対応は**因子内のブロックを求める手順**についてであり、表構築の加算数が二乗誤差になるという意味はない。最適性の根拠は上の平行鎖に対する交換論法である。

## 3. 独立因子の発見

Olteanu・Koch・Antova の [World-set Decompositions: Expressiveness and Efficient Algorithms, arXiv:0705.4442v2, §6.1 命題10、§6.2 命題11・図11、pp.26–27](https://www.cs.cornell.edu/~lantova/papers/icdt2007_long.pdf#page=26) は、有限関係の素因子分解の一意性と、ある属性の値で分けた両側に共通する素因子の検出を扱う。[定理11、pp.29–30](https://www.cs.cornell.edu/~lantova/papers/icdt2007_long.pdf#page=29) は、小さい側だけを再帰分解して他方との共通因子を取り出すアルゴリズムの正当性を示す。

二値支持では属性が列、タプルが重複を除いた行に対応する。定数列を分離し、非定数列 $j$ で二分して小さい側を再帰分解する。$j$ を含まない候補列集合 $B$ について

$$
|\pi_B F|\,|\pi_{V\setminus B} F|=|F|
$$

を検査すればよい。左辺の直積は必ず $F$ を含むので、等号は全体がその直積と一致することを意味する。全体で独立なら両側に射影した $B$ の値集合は同じであり、逆に両側に同一の因子があれば全体でも独立である。これは同論文の関係除算による検査を、全体の射影件数で表したものである。

## 4. 今回の計算に固有の確認点

既知の順序決定法を適用する前に、観測行の射影が与える単調性、反転費用を $qe+\varepsilon$ と分けられる範囲、同一因子での状態数比の相殺を確かめる必要がある。重み $e+\Delta$ による PAVA への変換もこのメモで式から導いた。ここに挙げた定理から、一般の加算数合計に対する逆消去の最適性、因子内の順序まで同時に最適化できること、直積に欠けがある場合の近似保証、実行時間の優劣は導けない。
