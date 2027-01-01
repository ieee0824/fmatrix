# 余る桁が何個でも使える投影の係数

[基数を一つだけ使う構成](COLUMN_DIGITS.md)と同じく、$K$ を三値の内積長、$Q=2K+1$ とする。右の $N=tm+s$ 列から固定の整数係数で $m$ 列を作る。ここでは $t\ge2,\ m\ge2,\ 1\le s<m$ を固定する。左を掛けて得た $m$ 個だけから、$[-K,K]$ の任意の整数 $N$ 個を全て分離したい。

## 1　改善する量

$P$ を係数行の絶対値和の最大とすると、[通り数による下限](COLUMN_PACKING.md)は

$$
P\ge\left\lceil\frac{Q^{t+s/m}-1}{Q-1}\right\rceil .
$$

$Q^{s/m}$ の切り上げを各行の先頭に使うと、この下限に対する上乗せは $O_{m,t}(Q^{t-1})$ になる。ここでは、全ての十分大きい奇数 $Q$ で次の上限を与える。

$$
\boxed{P=Q^{t-1+s/m}+O_{m,t}\left(Q^{t-1-(m-s)/m^2}\right).}
$$

例えば5列から2本なら上乗せの指数は $3/4$。この場合には[短い証明](FIVE_BOUNDS.md)もあり、[幅で平均した場合の改善](COLUMN_APPROX.md)もある。7列から3本では $7/9$、8列から3本では $8/9$ になる。これは係数の評価であり、行列の積和回数をさらに減らす主張や、実用の小さい $K$ で有利になる保証は含まない。

以下で $r=Q^{s/m},\ R=Q^{t-1},\ n=(Q/r)^{1/m}$ とする。$n$ は実数の補助変数である。$n^mr=Q\le R$、$1/r=o(1/n)$ を使う。最終目標の係数の大きさは $rR+O_{m,t}(R/n)$ である。

## 2　射影先と消える方向を作る

$a$ を $r-1$ 以下の最大奇数、$\theta=r-a\in[1,3)$、$\eta=\theta-3/n$ とする。$z$ を $n\le z<2n$ となる2の冪とする。以下、添字は1から始める。$1\le i<m$ で正整数を

$$
p_1=\lceil z/\theta\rceil,\quad p_{i+1}=\lceil zp_i/\eta\rceil,\qquad
b_1=ap_1+z,\quad b_i=\lfloor rp_i\rfloor\quad(i>1)
$$

とする。$p_i=\Theta_m(n^i)$ かつ $0\le rp_i-b_i<3$。$1\le h<i<m$ に

$$
k_{hi}=\lfloor\eta p_i/p_h\rfloor
$$

を使う。$0\le\eta p_i/p_{i-1}-z<\eta/p_{i-1}<1$ が十分大きい $Q$ で成立し、$k_{i-1,i}=z$。

$e_i$ を $m$ 次元の第 $i$ 単位ベクトルとする。整数列ベクトル $V_i$ と、行ベクトル $M$ を

$$
V_i=ae_i-\sum_{h<i}k_{hi}e_h-b_i e_m,\quad
M_m=a^{m-1},\quad
M_i=\left(b_i M_m+\sum_{h<i}k_{hi}M_h\right)/a
$$

で定める。$MV_i=0$。また $M_i=a^{m-1-i}B_i$ と書けて、$B_i$ は整数、$B_i\equiv z^i\pmod a$。実際 $B_1=b_1$、$i>1$ では $B_i=b_i a^{i-1}+\sum_{h<i}k_{hi}a^{i-h-1} B_h$ なので、法 $a$ では直前の項 $z B_{i-1}$ だけが残る。$a$ は奇数なので $B_i$ と $a$ は互いに素である。

従って任意の整数 $B$ について $MU=B$ の整数解を求められる。$m-1$ から1まで逆順に、残っている式を法 $a$ で見て $U_i$ を決め、その項を引いてから全体を $a$ で割る。最後の $U_m$ は残りの値になる。途中の $U_i$ は指定された剰余類から自由に選べる。

以下 $\lambda_i=M_i/M_m$。再帰式から

$$
\lambda_i/p_i=1+O_m(1/r).
$$

実際、$b_i=rp_i+O(1)$、$k_{hi}=O(p_i/p_h)$ であり、$\lambda_h=O_m(p_h)$ を順に代入すればよい。

## 3　最後の高位列

$MW=RQ^s$ を満たす整数列 $W$ を選ぶ。第2節で決める各 $W_h,\ h<m$ を $(\theta-1/n)R/p_h$ 以下の最大の許される値にする。すなわち

$$
W_h=(\theta-1/n)R/p_h-\epsilon_h,\qquad 0\le\epsilon_h<a .
$$

$W_m$ はこの選択で決まる。$Q^s=r^m$ に注意すると

$$
\begin{aligned}
W_m/R
&=r^m/a^{m-1}-(\theta-1/n)\sum_{h<m}\lambda_h/p_h
+\sum_{h<m}\lambda_h\epsilon_h/R\\
&=r+(m-1)/n+O_m(1/r)+\sum_{h<m}\lambda_h\epsilon_h/R .
\end{aligned}
$$

ここでは $r^m/a^{m-1}=r+(m-1)\theta+O_m(1/r)$ と展開した。$1\le\theta<3$ の全域で同じ評価ができる。最後の和は非負で大きさが $O_m(n^{m-1}r/R)=O_m(1/n)$。$1/r=o(1/n)$ より

$$
rR\le W_m\le rR+O_m(R/n).
$$

## 4　他の高位列の係数を一つずつ大きくする

$i<m$ ごとに

$$
\widetilde H_i=p_iW+\sum_{h\le i}\widetilde d_{hi}V_h
$$

の第1から第 $i-1$ 成分と第 $m$ 成分が0となるよう実数係数を選ぶ。この連立方程式には一意の解がある。$M\widetilde H_i=p_iMW$ で第 $i$ 成分が決まり、それより後の第 $m-1$ 成分までは $p_iW_h$ に固定される。第1から第 $i$ 成分で上三角の方程式を解くと、第 $m$ 成分は $M_m\ne0$ から自動的に0となる。

第 $i$ 成分は $p_iW_i+a\widetilde d_{ii}$。両辺に $M$ を掛け、$a\lambda_i=b_i+\sum_{h<i}k_{hi}\lambda_h$ を使うと

$$
a\lambda_i(\widetilde d_{ii}-R)
=p_i(W_m-rR)+R(rp_i-b_i)+
\sum_{h<i}\lambda_h(p_iW_h-R k_{hi}).
$$

$h<i\le m-1$ なら $p_h a/R=O_m(1/n^2)$。従って

$$
p_iW_h-R k_{hi}=\frac{p_iR}{p_h}\left(2/n-p_h\epsilon_h/R\right)
+R(\eta p_i/p_h-k_{hi})
$$

は十分大きい $Q$ に対して非負になる。$p_i/p_h=\Omega_m(n)$ だから右辺は $O_m(p_iR/(np_h))$。前の式の右辺も全体で非負かつ $O_m(p_iR/n)$ なので

$$
\widetilde d_{ii}\ge R,\qquad a(\widetilde d_{ii}-R)=O_m(R/n).
$$

第 $i$ 成分は $p_iW_i+a\widetilde d_{ii}=rR+O_m(R/n)$ となる。$h>i,\ h<m$ に残る値は $p_i W_h=O_m(R/n)$。

各 $\widetilde d_{hi}$ を最近整数 $d_{hi}$ に丸め、$H_i=p_iW+\sum_{h\le i}d_{hi}V_h$ とする。$R$ は整数なので $d_{ii}\ge R$ が保たれる。丸めによる変化量は各行で $O_m(p_{m-1}r)=O_m(Q/n)$。$H_m=W$ とすれば各行で自分の高位列だけが $rR+O_m(R/n)$ となり、他の高位列の成分は $O_m(R/n)$ で済む。

## 5　低位と復元

共有する低位の列 $U_j$ は $MU_j=Q^j,\ 0\le j\le t+s-2$ で定め、先頭 $m-1$ 成分に法 $a$ の中心剰余を使う。最後の成分も

$$
|(U_j)_m|\le Q^{t+s-2}/a^{m-1}+O_m(ap_{m-1})
=O_m(R/n^m+Q/n)=O_m(R/n).
$$

残る低位列は各 $i<m$ について $Q^jV_i,\ 0\le j\le t-2$ とする。各成分は $O_m(Q^{t-2}rp_{m-1})=O_m(R/n)$。従って係数の上限が得られ、列数も $m+(t+s-1)+(m-1)(t-1)=tm+s$ になる。

高位を $y_i$、共有する下位を $x_j$、各 $V_i$ の係数になる $t-1$ 個の答えをまとめたものを $X_i$ とし、$Z$ を観測ベクトルとする。

$$
Z=\sum_i H_i y_i+\sum_{j=0}^{t+s-2} U_j x_j+\sum_{i<m} V_i X_i,\qquad
|X_i|\le(R-1)/2 .
$$

$MZ$ を法 $RQ^s=Q^{t+s-1}$ で見た中心剰余から全ての $x_j$ を $Q$ 進で読む。商は $y_m+\sum_{i<m}p_i y_i$。この商を $W$ 倍したものと、$x_j$ の寄与を $Z$ から取り除けば

$$
\sum_{h<m} V_h\left(X_h+\sum_{h\le i<m} d_{hi}y_i\right)
$$

だけが残る。上の $m-1$ 行は三角形になっている。括弧の値を取り出し、大きな添字から順に既知の $y_i$ の寄与を外す。$X_h+d_{hh}y_h$ に対して $d_{hh}\ge R$ だから両方が決まり、$X_h$ を $Q$ 進で読めば割り当てた全ての桁が戻る。最後に先ほどの商で $y_m$ が分かる。

## 6　大きい幅の整数例

この証明は小さい $Q$ を含む一様な閾値を与えていない。[有限の検算](../tools/columncheck/lift.go)では $Q=3\cdot 2^{em^2-1}+1$ を対象に、$m=2,\ldots,5$、$t=2,3$、$s=1,\ldots,m-1$、$e=5,8,10,13$ の80組を扱う。

設計時の実数 $r,n$ は小数部96ビットの2進数に上から丸める。変換そのものには多倍長の整数と有理数を使い、$W_m^m\ge R^m Q^s$、$d_{ii}\ge R$、射影の恒等式と各完全除算を丸めた係数について直接確認する。従って、この検査に通った有限の係数の復元は、近似した根による設計が厳密な根を使ったときと一致するかに依存しない。

[表](../results/simulcheck/column-lift.csv)の lower と price は整数で求めた通り数の下限と得られた $P$。normalized_excess は設計時の近似根を使った $n(P/R-r)$ の表示値。[照合試験](../tools/columncheck/lift_test.go)は各行の係数の符号に合わせた端点、全てが同符号の端点と広い整数を使った乱数を含め、各60組の答えから観測を作って元の全座標に戻す。

```sh
go test -count=1 -v -run '^TestLift' ./tools/columncheck
go run ./tools/columncheck -lift | cmp - results/simulcheck/column-lift.csv
```
