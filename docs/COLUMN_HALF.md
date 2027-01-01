# 5列を2本にする投影で、係数の上乗せが最も大きくなる幅の例

[5列の投影](FIVE_BOUNDS.md)では、内積長 $K$ の全ての三値入力で右5列を2本にする際、$Q=2K+1$ に対して係数行の絶対値和の最大を $Q^{3/2}+O(Q^{3/4})$ にできた。[幅を平均すると](COLUMN_APPROX.md)この差はさらに減る。ここでは、**同じ仕組みで読める配置に限ると、幅によっては $3/4$ 乗の項をなくせない**ことを示す。ある幅の列では、差の先頭の定数も求まる。

[整数の係数と復元](../tools/columncheck/half.go) ・ [照合と反例](../tools/columncheck/half_test.go) ・ [幅ごとの係数](../results/simulcheck/column-half.csv)

## 1　仮定と結論

2本の観測値を一つの列ベクトル $Z$ とし、元の5個の答えは $[-K,K]$ の任意の整数とする。固定の整数係数で

$$
Z=T w+U x+V u+H\binom y v,\qquad V=\binom{-a}b,\qquad M=(b,a)
$$

と書く。$H$ は2行2列。$T,U,V$ は2行1列。元の5個を $Z$ だけで復元でき、次の条件を満たす配置を対象にする。

$$
\gcd(a,b)=1,\qquad MH=Q^2(p,q),\qquad |\det H|\ge Q^3,\qquad p,q\in\mathbb Z.
$$

$MV=0$ なので、$MZ$ から法 $Q^2$ で $w,x$ を先に読む方法がこの形をとる。例えば[二つの係数を使う構成](COLUMN_APPROX.md)では $p,q$ にあたる係数を $p,r$ と呼んでいる。そこでの $pW-rY=LV$ と $L\ge Q$ から $\det H=Q^2L$ となる。

上の条件の下での最小費用を $P_{\rm proj}(Q)$ とする。新たに整数 $j$ を導入し、

$$
Q=j^2+j+1,\qquad A=2j+1,\qquad r=\sqrt Q,\qquad N=Q^{1/4},\qquad \lambda=Q^{3/2}=N^6
$$

と置く。$Q$ は常に奇数で、$4Q=A^2+3$ かつ $r=A/2+O(N^{-2})$ である。このため $r$ は半整数に非常に近い。以下で $j\to\infty$ とすると

$$
\boxed{P_{\rm proj}(Q)=Q^{3/2}+\left(\sqrt{3/8}+o(1)\right)Q^{3/4}.}
$$

下限はここに挙げた投影と行列式の仮定を使う。任意の整数の重ね方でこの差が必要かは分からない。単精度で実行できる最大の内積長511も変わらない。

## 2　大きな2列の形

定数 $0<c<\sqrt{3/8}$ を固定し、無限に多くの幅で $P\le\lambda+cN^3$ となると仮定する。各行で $H$ の最大の絶対値は $\lambda^2/P$ 以上である。実際、一方の行の最大の絶対値と、もう一方の絶対値の和との積で行列式の絶対値を抑えられる。両行の最大の絶対値が同じ列に来ると、各行で大きい方の割合がそれぞれ $s,t\ge1/2$ なので

$$
|\det H|\le P^2(s(1-t)+t(1-s))\le P^2/2<\lambda^2
$$

となる。最後の不等号は十分大きな幅で成り立つ。

行、列の順番と符号を選んで $a,b\ge0$ とし、対角を正として

$$
H=\lambda I+N^3\begin{pmatrix}X&g\\ f&Y\end{pmatrix},
\qquad \alpha=a/N^3,\qquad \beta=b/N^3
$$

と書ける。ここでの $g,f$ は実数。全ての記号 $X,Y,g,f,\alpha,\beta$ は有界であり、$X,Y$ は $[-c,c]$ に入る。行の予算と行列式から

$$
\alpha+|g|\le c-X,\qquad\beta+|f|\le c-Y,\qquad X+Y\ge-o(1).
$$

同時に $MH=Q^2(p,q)$ より

$$
e_1=rp-b=\beta X+\alpha f,\qquad e_2=rq-a=\beta g+\alpha Y.
$$

特に $p,q=O(N)$ である。

## 3　半整数の誤差

以下の不等式は、有界な6個の実数が収束する部分列を選び、その極限について書く。この部分列で $p,q$ の偶奇も固定する。前節の $o(1)$ は消え、$X+Y\ge0$ となる。

$$
|e_1|\le\beta |X|+\alpha |f|
\le(c+X)\max(|X|,c-X)\le 2c^2<3/4 .
$$

$e_2$ についても同じことが言える。さらに $z_-=\max(-z,0)$ として

$$
\begin{aligned}
|e_1|+|e_2|&\le\beta(c-\alpha+2X_-)+\alpha(c-\beta+2Y_-)\\
&\le(\alpha+\beta)(3c-\alpha-\beta)\le 9c^2/4<1 .
\end{aligned}
$$

2行目では $\alpha,\beta\le2c$ と $X_-,Y_-$ の少なくとも一つがゼロであることを使った。例えば $X<0$ のとき $\beta\le c-Y\le c+X$ より $2X_-\le 2c-\beta$ で、$2Y_-=0\le2c-\alpha$ である。

$rp=pA/2+o(1)$ だから $p$ が偶数なら $e_1$ の極限は0、奇数なら絶対値の極限は $1/2$。同様に $q$ の偶奇が $e_2$ を決める。両方が奇数だと上の和の評価に矛盾する。両方が偶数だと十分大きい添字で $a,b$ がともに $A$ の倍数になり、互いに素であることに矛盾する。

必要なら両座標を交換し、$p$ が奇数、$q$ が偶数とする。$|e_1|=1/2$ なので $X>c/2$ が必要である。実際 $X\le c/2$ なら上の最大値の式は $c^2-X^2\le c^2<1/2$ である。さらに

$$
1/2\le\beta X+(c-X)(c+X-\beta)=c^2-X^2+\beta(2X-c).
$$

$\beta\le c$ なら右辺は $2cX-X^2\le c^2$ となるから $\beta>c$。このとき右辺は $X\le c$ で増加し、最大値は $\beta c$ なので $\beta\ge1/(2c)$。

## 4　4分の1刻みの制約

ここから一度、部分列の有限の各項に戻る。十分大きければ

$$
q=2h,\qquad a=hA,\qquad 2b=pA+\sigma,\qquad \sigma\in\{-1,1\}.
$$

$h=0$ なら $b=1$ となるため除ける。$H$ の右列を $(C,D)^{\mathsf T}$ とすると $bC+aD=2hQ^2$。$b$ は $h$ と互いに素だから $C=hG$ と書け、$bG+AD=2Q^2$。これを法 $A$ で見て

$$
4G\equiv\sigma\,16Q^2\equiv\sigma\,9\pmod A.
$$

従って $\gamma=G/A$ は、奇数を4で割った数と $O(1/A)$ の差しかない。一方、

$$
g=\alpha\gamma,\qquad D=2Q^2/A-b\gamma,\qquad
Y=-\beta\gamma+O(1/N)
$$

である。$Y$ は有界、$\beta$ の極限は正なので $\gamma$ も有界。さらに部分列を選んで極限を取り、同じ文字で表す。$\beta\le c-Y$ と $-Y\le X\le c$ より

$$
1-2c^2\le 1-c/\beta\le\gamma\le c/\beta\le2c^2 .
$$

この区間は $c<\sqrt{3/8}$ のとき $(1/4,3/4)$ に含まれ、奇数の4分の1は入らない。これで下限が出た。

## 5　同じ先頭定数を与える配置

正の奇数 $p$ に対して $a=A,\ b=(pA-1)/2$ とする。左から見る順に

$$
T=\binom{2}{-p},\quad U=\binom{-3}{(A+3p)/2},\quad V=\binom{-A}{b},\qquad H=\begin{pmatrix}E&C\\ F&D\end{pmatrix}
$$

とし、中心剰余を $[z]_d$ と書いて

$$
\begin{aligned}
C&=((A\bmod4)A-9)/4,& D&=(2Q^2-bC)/A,\\
F&=[p^2Q^2]_b,& E&=(pQ^2-AF)/b,\\
L&=(pD-2F)/b
\end{aligned}
$$

とする。$C$ は整数で $4C\equiv-9\pmod A$。$2b\equiv-1\pmod A$ から $D$ も整数となる。$pA\equiv1\pmod b$ から $E$ が整数となる。$M$ を掛ければ

$$
MZ=-w+2Qx+Q^2(py+2v)
$$

であり、$p(C,D)^{\mathsf T}-2(E,F)^{\mathsf T}$ は $V$ の整数倍である。その倍率が $L$。直接展開すると $\det H=Q^2L$ となる。

**$L\ge Q$ のときに使う。** $MZ$ から法 $Q$ で $w$ を求め、その寄与を外して $Q$ で割り、法 $Q$ で2の逆数を掛けて $x$ を読む。残りから $h=py+2v$ が分かる。$y_0=h\bmod2,\ v_0=(h-py_0)/2$ とすれば $y=y_0+2d,\ v=v_0-pd$。$Z$ から $T w,U x$ と仮の高位 $H(y_0,v_0)^{\mathsf T}$ を取り除いた値は

$$
V(u-Ld).
$$

$|u|\le (Q-1)/2<L/2$ なので中心剰余から $u$ が戻り、$d,y,v$ が決まる。

## 6　上乗せの評価

$\rho=\sqrt{2/3},\ p_*=\rho N$ とする。十分大きい $N$ で

$$
p_*-4\sqrt N\le p\le p_*-\sqrt N,\qquad p\equiv1\pmod 8
$$

の範囲に $|F|=O(N^{5/2})$ を満たすものがある。実際、$pA=2b+1$ を使うと

$$
\frac{p^2Q^2}{b}
=\frac{(A^2+6)(b+1)}{4}+\frac{A^2+6+9p^2}{16b}.
$$

右辺の第1項の小数部分はこの等差数列で一定である。第2項は $N^2/(4p)+O(1/N)$ であり、$3p/8$ の小数部分も一定なので、整数からの距離を考える上では $p$ によらない定数と

$$
f(p)=N^2/(4p)+3p/8,\qquad
f(p)-f(p_*)=\frac{3(p-p_*)^2}{8p}
$$

の和に $O(1/N)$ の誤差を許せばよい。この区間で差は端から端で $45/(8\rho)+o(1)>1$ だけ動き、8刻みの各差は $O(N^{-1/2})$。従って整数までの距離が $O(N^{-1/2})$ になる候補がある。これに $b=O(N^3)$ を掛ければ主張を得る。

$\beta=b/N^3,\ \gamma=C/A$ とする。選んだ範囲では $\beta=p/N+O(N^{-3})$、$\gamma$ は $1/4$ または $3/4$ から $O(N^{-2})$ 以内にある。$p r-b=1/2+O(1/N)$ と $A=O(N^2)$ から

$$
\frac{E-\lambda}{N^3}=\frac1{2\beta}+O(1/N),\qquad
\frac{D-\lambda}{N^3}=-\gamma\beta+O(1/N).
$$

$\beta\le \rho-1/\sqrt N+O(N^{-3})$ で、$1/(2\rho)=3\rho/4$ だから $1/(2\beta)-\gamma\beta$ は正で $\Omega(1/\sqrt N)$。よって $\det H-\lambda^2$ の主な正の項は $\Omega(N^{17/2})$ あり、残りの二次項は $O(N^6)$ である。従って十分大きな幅で $L\ge Q$ が満たされる。

第1行で $E$ 以外の絶対値の和は $O(N^2)$、第2行で $D,b$ 以外は $O(N^{5/2})$。したがって

$$
\frac{P-\lambda}{N^3}
=\max\left(\frac1{2\beta},(1-\gamma)\beta\right)+O(N^{-1/2})
\le\sqrt{3/8}+O(N^{-1/2}).
$$

下限と一致する。

## 7　長さ325の反例と有限の検査

$j=25,\ Q=651,\ K=325$ で $p_*$ に最も近い奇数 $p=5$ を選ぶと、$L=650$。このとき次の二つが全く同じ観測になる。

$$
(w,x,u,y,v)=(0,0,325,1,-2),\qquad (0,0,-325,-1,3).
$$

差を取ると $650V+H(2,-5)^{\mathsf T}=0$。$p=3$ なら $L=654$ となり採用できる。このため計算例では近さだけで決めず、必ず整数で $L$ を検査する。

[表](../results/simulcheck/column-half.csv)の最初の7件は小さい幅で手動で選んだ係数。残る18件は $j=2^e,2^e+1,\ e=16,20,\ldots,48$ で、第6節の候補のうち条件に合い $|F|$ が最小のもの。候補範囲を決める平方根には近似値を使うが、選んだ整数については全ての投影式と行列式、復元時の割り切れ方を多倍長整数で調べた。scaled_gap は $(P-\lambda)/N^3$ の表示用の近似値。

照合は $Q=7$ の全16,807点、他の各幅で各成分を $-K,-1,0,1,K$ とした全3,125点に加え、全25件でそれぞれ128組の乱数。全95,007点で元の5成分のそれぞれに戻ることを調べる。これは漸近的な下限の証明とは別の検査である。

~~~sh
go test -count=1 -v -run '^TestHalf' ./tools/columncheck
go run ./tools/columncheck -half | cmp - results/simulcheck/column-half.csv
~~~
