# 二軸加法予測の補正費を下から測る方法と先行研究

調査日は 2026-12-27 JST。参照先は [二軸の費用と最小カット](DUAL.md) と [長方形・入力窓による退避判定](../codec/REJECT.md)。以下では左行列の **1入力列** を $t=iq+j<m$ の実在する位置だけに並べ、$h=\lfloor m/q\rfloor,\ \ell=m-hq$ とする。$h$ 本の完全な行と、$\ell>0$ の場合は長さ $\ell$ の最後の行がある。

予測 $y_{ij}=p+H_i+L_j$ は $p\in\{0,1\}$、各指定 $H_i,L_j\in\{-1,0,1\}$。指定費は $W=p+\sum|H_i|+\sum|L_j|$、単位補正数は $E=\sum|x_{ij}-y_{ij}|$。同じセルへの 2 回の修正は 2 と数える。列ごとの $W+cE$ の和と固定費 $4+9(\lceil m/q\rceil+q)$ を足し、$c=3,11$ ごとに既存方式の価格と比較する。退避と同額なら退避する。右側の 4 成分が更新されても左の判定は不変で、採用時には全補正を反映して各行の積を厳密に出す。

## 1. 四隅の交代和と検査の向き

**直接重なる原典。** Bogdanov・Wang, [Learning and Testing Variable Partitions](https://drops.dagstuhl.de/storage/00lipics/lipics-vol151-itcs2020/LIPIcs.ITCS.2020.37/LIPIcs.ITCS.2020.37.pdf#page=5), ITCS 2020, pp.37:5–6, §§2–3, 式 (4)、Proposition 4、Claims 5–6。独立な $i,i',j,j'$ による

$$
D_x=x_{ij}-x_{ij'}-x_{i'j}+x_{i'j'}
$$

を使い、加法分解までの距離 $\delta$ と $\|D_x\|$ を $\delta\le\|D_x\|\le4\delta$ で挟む。特に [Claim 5](https://drops.dagstuhl.de/storage/00lipics/lipics-vol151-itcs2020/LIPIcs.ITCS.2020.37/LIPIcs.ITCS.2020.37.pdf#page=6) は加法項の相殺と三角不等式を使う。実数の $L^1$ に適用すると、完全な積での独立標本の平均絶対交代和は平均絶対残差の 4 倍以下である。

**奇偶だけを調べる原典。** David ほか, [Direct Sum Testing](https://eccc.weizmann.ac.il/report/2014/002/revision/1/download/#page=24), ECCC TR14-002 改訂 1, §7.2, p.24, Theorem 1.3 再掲、式 (14)。正方符号行列の 2 行 2 列を独立一様に選んで積の一致を試し、成功確率が $1-\varepsilon$ 以上なら少なくともその割合で一致する階数 1 の符号行列を得る。$M_{ij}=(-1)^{x_{ij}}$ なら成功条件は $D_x$ が偶数であることに等しい。多変数への展開には Bogdanov・Prakriya, [Direct Sum and Partitionability Testing over General Groups](https://drops.dagstuhl.de/storage/00lipics/lipics-vol198-icalp2021/LIPIcs.ICALP.2021.33/LIPIcs.ICALP.2021.33.pdf#page=2), ICALP 2021, pp.33:2–3, Theorem 1 があり、ランダムな変数分割も使って一般の可換群上の不一致率を扱う。

**ここで使う方向。** 既知の相殺を実在する長方形 $R$ ごとに使うと、任意の予測について $|D_x(R)|\le\sum_{(i,j)\in R}|x_{ij}-y_{ij}|$。各セルを通る非負重み $\lambda_R$ の和が高々 1 なら $\sum_R\lambda_R|D_x(R)|\le E$。したがって重ならない実長方形の任意の途中和を、その入力の確定した価格下界にできる。別の配置も試すときは、セルごとの重み制約を守るか、大きい下界を採る。標本の平均から全体へ外挿する必要はない。

* 市松模様 $01/10$ は奇偶検査を通るが $|D_x|=2$。横差の正・負を別々のビット集合に分ける [REJECT §1](../codec/REJECT.md) は 2 を数えられる。誤セル 1 個の一律課金にそのまま移せない。
* 実在する全ての隣接長方形で交代和がゼロなら、任意の実セルまでの左上部分長方形も実在するので、望遠和で $x_{ij}=x_{i0}+x_{0j}-x_{00}$。$p=x_{00}$、各指定を端の値と $p$ の差とすると許容範囲で $E=0$ にできる。間引いた一配置で全てゼロという情報だけでは、この逆向きの結論は出ない。$W$ の最小化も別に残る。

## 2. 行・列合計から作る別の下界

完全な積での二乗距離については [Bogdanov・Wang, §3.1, pp.37:6–7, 式 (6)、Proposition 8、Fact 9](https://drops.dagstuhl.de/storage/00lipics/lipics-vol151-itcs2020/LIPIcs.ITCS.2020.37/LIPIcs.ITCS.2020.37.pdf#page=6) が、条件付き平均による加法射影と $\|D_x\|_2=2\delta_2$ を示す。Cheng・Church, [Biclustering of Expression Data](https://cdn.aaai.org/ISMB/2000/ISMB00-010.pdf#page=1), ISMB 2000, PDF p.1 にも、行平均・列平均を引き全体平均を足す部分行列の残差が現れる。

以下は **この入力形式に対する導出** である。短い行をゼロ埋めせず、整数のまま単位補正数の下界を得る。実在する位置で各行和と各列和がゼロの表 $Z$ なら $\langle Z,y\rangle=0$。従って正の $M\ge\max|Z_{ij}|$ に対し

$$
 E\ge\left\lceil|\langle Z,x\rangle|/M\right\rceil .
\tag{1}
$$

分母も分子もゼロなら下界を 0 とする。式 (1) は実数の任意の加法予測に通る。整数指定の可否を別途判定する必要もない。

### 2.1. 完全な行だけ

$P=hq$ とし、末尾を除いた行の 1 数を $u_i$、列の 1 数を $v_j$、その全 1 数を $w$ とする。

$$
\begin{aligned}
 Z^0_{ij}&=P x_{ij}-h u_i-qv_j+w,\\
 N_0&=\langle Z^0,x\rangle=w(P+w)-h\sum_i u_i^2-q\sum_j v_j^2,\\
 M_0&=\max(P+w-h\min u-q\min v,\ h\max u+q\max v-w).
\end{aligned}
$$

$Z^0$ の各行和・各列和はゼロであり、末尾を使わなければ末尾で $Z^0=0$ とすればよい。$Z^0/P$ は完全な行に対する二乗距離の射影残差。市松模様 $01/10$ では $N_0=4,\ M_0=2$ で、式 (1) は 2 を返す。

### 2.2. 短い行を含むとき

$0<\ell<q$ とし、最後の行を $t_j=x_{hj}$ と書く。$j<\ell$ で $d_j=h t_j-v_j,\ U_j=\ell d_j-\sum_{s<\ell}d_s$、他で $U_j=0$ とおく。$K=h(h+1)q\ell$ とし、

$$
\begin{aligned}
 Z_{ij}&=(h+1)\ell Z^0_{ij}-q U_j &&(i<h),\\
 Z_{hj}&=h q U_j &&(j<\ell),\\
 N&=\langle Z,x\rangle=(h+1)\ell N_0+q\sum_{j<\ell}d_j U_j .
\end{aligned}
$$

$\sum U_j=0$ で各行和がゼロ、各列では完全な行での調整分を末尾がちょうど相殺する。完全な行で

$$
 A_i=(h+1)\ell(h u_i-w),\qquad
 C_j=(h+1)\ell qv_j+qU_j
$$

とおくと $Kx-Z=A_i+C_j$。末尾でも $K t_j-hq U_j-C_j=(h+1)q\sum_{s<\ell}d_s$ が一定となる。従って $Z/K$ は実在する位置だけでの直交射影残差で、$N=\langle Z,Z\rangle/K\ge0$。分子の計算に $Z$ の二乗は要らない。分母には

$$
 M=\max(K-\min A-\min C,\ \max A+\max C,\ hq\max|U|)
$$

を使える。$\ell=1$ では $U=0$ で、単独の末尾に余分な制約を課さない。

**分母の符号に注意。** 個々のセルも読むなら $|Kx_{ij}-A_i-C_j|$ と末尾の $|hqU_j|$ の最大値を直接取れる。1 の場所では正の残差だけ、0 の場所では負の残差だけを数えると危険である。例えば $3\times3$ の最初の行と最初の列だけ 1 の十字形では $Z^0$ は交点で $-4$、腕で $2$、他で $-1$ となる。正負を片側に限れば $N_0=4$ を誤って 2 で割る。最初の行と列へ各 $+1$ を指定し、交点の予測 2 を 1 回だけ直せるので、正しい下界は高々 1 である。

各列で二つの下界と長方形の下界を比較して最大を取り、それから列を合算する。同じ残差への下界を足すと過大になり得る。$u,v,w,t$ が既にあれば 1 列・1 幅で $O(h+q)$、元から集計すれば通常 $O(m)$ で、長方形の早期打切りに対する速度の優位は未検証。$m\le65535$ なら $m^2-K=h^2q(q-\ell)+hq\ell+\ell^2\ge0$、$|U_j|\le2h\ell$、$|Z|\le4K$、$N\le4m^3$。この分子の展開式でも各積を最初から符号付き 64 ビットで扱えば足りる。

## 3. 窓の個数と近傍利得

### 3.1. 頻度と上位和

* Ukkonen, [Approximate string-matching with q-grams and maximal matches](https://profs.sci.univr.it/~liptak/ALBioinfo/2011_2012/files/UkkonenTCS92.pdf#page=17), Theoretical Computer Science 92, 1992, §5, pp.207–208, Theorem 5.1 とその直後。長さ $b$ の連続する部分文字列の出現頻度の差を使い、1 編集が影響する窓数から編集距離を下から測る。
* Kociumaka・Navarro・Prezza, [Towards a Definitive Measure of Repetitiveness](https://iris.unive.it/retrieve/e4239dde-0016-7180-e053-3705fe0a3322/delta.pdf#page=4), §2, PDF p.4。長さ $b$ の異なる部分文字列数 $d_b$ を数える尺度 $\max_b d_b/b$ を扱う。文字列の完全一致による多様性を記述する。
* Ogryczak・Tamir, [Minimizing the sum of the k largest functions in linear time](https://www.ia.pw.edu.pl/~wogrycza/publikacje/artykuly/myipl03.pdf#page=2), Information Processing Letters 85, 2003, p.118, Lemma 1 と直後の線形計画。上位 $K$ 個の和には、閾値 $\lambda$ で $\lambda K+\sum_u(g(u)-\lambda)_+$ と上から押さえ、閾値について最小化すると等号になる表現がある。

[REJECT §4](../codec/REJECT.md) で比較する相手の予測列は未確定である。法 2 で長さ $b$ の窓を全反転まで同一視する。開始位置の低位桁と、窓内で高位行をまたぐ各境界で反転するかを指定すると予測窓の類が決まる。$b-1=uq+s,\ 0\le s<q$ なら、全開始位相から出る類は高々 $(q+s)2^u$ 個である。短い末尾で可能な開始位置が減っても上限は保たれる。

観測窓数 $n=m-b+1$、類の出現数 $f$ とする。$b\ge3$ のとき中心 $v$ の利得 $g(v)=2 f(v)+\sum_i f(v\mathbin{\rm XOR}e_i)$ は、距離の下限を 2 から 0 または 1 に下げる総量。$K$ 個の中心の近傍が重なればその総量は重複を含むので、上位 $K$ 個の利得和 $G_K$ は割引の上界になる。利得の数が足りなければゼロを足す。各単位補正の影響は高々 $b$ 窓ゆえ $bE\ge2n-G_K$。$b=18,\lambda=3$ の固定閾値を使う判定は、未知の中心集合を決めずに済む。上記の文献で確認した窓の感度、完全一致の種類数、上位和の表示はそれぞれ別の段階に対応する。

### 3.2. 施設配置の利得と、窓ごとに最初の超過で止める方法

Nemhauser・Wolsey・Fisher, [An analysis of approximations for maximizing submodular set functions—I](https://thibaut.horel.org/submodularity/papers/nemhauser1978.pdf#page=1), Mathematical Programming 14, 1978, p.265, 式 (1.1) は、施設集合 $S$ の利得を顧客ごとの最高利得の和で表す。顧客を実際に現れた窓 $z$（同じ語も出現順に別々に数える）、施設を予測類 $v$ とする。全反転までのハミング距離を $\rho$、$c_{zv}=(2-\rho(z,v))_+$ とすると、$K$ 類以内から各窓の予測を独立に選んでよい緩和の利得はまさに

$$
 F(S)=\sum_z\max_{v\in S}c_{zv},\qquad |S|\le K .
$$

以下はこの表示を使った飽和表の更新案。各窓に非負の額 $\alpha_z$ を 1 回払い、各中心 $v$ への充当額 $\beta_{zv}\ge0$ を

$$
 \alpha_z+\beta_{zv}\ge c_{zv},\qquad \sum_z\beta_{zv}\le\lambda
$$

となるよう決める。すると $\max_{v\in S}c_{zv}\le\alpha_z+\sum_{v\in S}\beta_{zv}$ より

$$
 F(S)\le Z^*+\lambda K,\qquad Z^*=\sum_z\alpha_z,\qquad
 bE\ge2n-Z^*-\lambda K .
\tag{2}
$$

式 (2) は $K$-median の線形緩和の双対実行可能解としても読める。Jain・Vazirani, [Approximation Algorithms for Metric Facility Location and k-Median Problems Using the Primal-Dual Schema and Lagrangian Relaxation](https://ics.uci.edu/~vazirani/k-median.pdf#page=10), 著者 PDF p.10, LP (5)–(6) で、接続費を $\min(2,\rho)=2-c_{zv}$、顧客側変数を $2-\alpha_z$、施設への寄与を $\beta_{zv}$、共通の施設価格を $\lambda$ とする。双対目的値は $2n-Z^*-\lambda K$。以下で使うのはこの不等式であり、同論文の施設の探索や丸め処理を行わない。

**更新則。** $\lambda$ を非負整数とする。初めに各中心の累積充当額 $B_v$ をゼロにする。各窓について必ず自分の中心に 2 を先に、次に距離 1 の各中心に 1 を順に足す。$\lambda$ まで飽和加算し、最初に **超過** したらその超過額だけを $Z^*$ に加えて直ちに次の窓に移る。ちょうど $\lambda$ に達しただけなら続ける。既に加えた分は戻さない。

* 実際に加えられた量が $\beta_{zv}$ であり、未訪問は 0。超過なしなら $\alpha_z=0$ ですべての利得を充当した。
* 超過 1 なら $\alpha_z=1$。どの近傍にもこれだけで足りる。自分には 1 以上が既に充当済みなので合計 2 に届く。
* 超過 2 は自分への加算でのみ起きる。$\alpha_z=2$ ですべての利得を支払える。

元の全近傍更新と同じ順で比べると、各時点の $B_v$ は元の飽和度数以下。従って各更新の超過も元以下であり、省略した更新の支払は 0 である。つまり $Z^*\le\sum_v(g(v)-\lambda)_+$。**同じ固定閾値で式 (9) を用いる全ての退避判定で、下界が弱まらない。** $Z^*$ は処理順に依存し得る。上位和をちょうど表す量ではない。

$b=18,\lambda=3$ なら同じ 2 ビット表 32 KiB を使える。一度出た類は少なくとも 2 まで充当済みなので、2 度目以降は自分だけを更新する。観測した類の数を $D$ とすると、表の更新試行は $n+\min(bD,3\cdot2^{b-1})$ 回以下である。一方は自分以外を初回だけ調べること、他方は超過が 1 窓 1 回以下で残りは必ず表の合計を増やすことによる。途中の $Z^*$ で全窓を処理済みとして退避を決めてはいけない。閾値を超えてこの判定を諦める方向なら途中で終えられる。分岐の費用を含む速度は測っていない。

**固定閾値で下界に差が出る例。** $b=18,\lambda=3,q=17$ とし、全 1024 通りの 10 ビット語の各々に 36 個の 0 を付けて連結する。$m=47104,\ n=47087,\ K=34$。全零窓の出現は $19\cdot1024$ 以上なので、元の超過合計はその中心と 18 近傍だけで $20\cdot19\cdot1024-19\cdot3>2n$。式 (9) からは正の下界が出ない。

新しい更新で $\alpha_z<2$ の窓数を $s$ とする。そうした窓を一つも持たない観測類は、初出時に隣接類から既に 3 を充当されている。隣接類へ配れるのは $s$ 個の窓に限られ、各々高々 $b$ なので $3(D-s)\le bs$。各ブロックの先頭窓は全反転まで区別できて $D\ge1024$。従って $2n-Z^*\ge s\ge147$、式 (2) は $E\ge\lceil(147-3\cdot34)/18\rceil=3$ を与える。これは同じ固定閾値での比較であり、種類数など他の下界にはさらに強いものがある。

## 4. 積・量子化・最適化との比較

### 4.1. 二軸と残差をそのまま含む一般形

Navarro, [Computation-Friendly Compression of Matrices: Speeding up Linear and Boolean Algebra](https://arxiv.org/pdf/2610.35362#page=31), arXiv:2610.35362, §7.1, p.31, Definition 6、式 (4) と直後の右積の手順。総説中で著者が定式化した一般形は $A=P(I-Q)^{-1}T+T'$ で、$Q$ は狭義下三角、$T'$ は出力への直接の残差である。二値行列も整数環で扱い、各因子に負数を許す。

この対応は具体的に書ける。左行列の全列を戻し、高位行数を $a=\lceil m/q\rceil$ とする。$T$ の行を順に基準ベクトル $p$、高位指定 $H_i$、低位指定 $L_j$ とする。$Q$ に各高位行が基準を参照する $a$ 本だけを置けば $Q^2=0$。$P$ の第 $t$ 行では $i=\lfloor t/q\rfloor$ と $j=t\bmod q$ の高位・低位を 1 本ずつ読む。$T'$ の第 $t$ 行は $A_t-p-H_i-L_j$ でよい。右の 4 列にもこの分解を同時に適用できる。

このままの因子の非零数の和は $2m+a+W+\operatorname{nnz}(T')$ である。ここでは $W,E$ を全列の合計とする。実装では $P,Q$ を規則で生成でき、$\operatorname{nnz}(T')$ と単位補正数 $E$ は倍率が 2 以上のときに異なる。したがって圧縮積の代数的な扱いはこの一般形に含まれるが、非零数の尺度をそのまま実装のバイト数や退避価格に置き換えることはできない。

### 4.2. 関連する各方式

| 原典と確認位置 | 共通点と適用範囲 |
|---|---|
| Francisco ほか, [Graph Compression for Adjacency-Matrix Multiplication](https://koeppl.github.io/bin/paper/sncs22graph.pdf#page=3), SN Computer Science 3:193, 2022, p.3, Proposition 1 | 二値隣接行列で既存の参照行の積を再利用し、差の積を加える。今回の参照値は二軸から合成され、元の行が存在しなくてもよい。差の絶対値も 1 を超え得る。 |
| Baunsgaard・Boehm, [AWARE](https://mboehm7.github.io/resources/sigmod2023a.pdf#page=10), 2023, §§4.2–4.3, pp.2:10–12, Fig.4、Table 3 と §5.1 | 圧縮した列群の辞書を右からの乗算で処理し、重なる寄与を合成できる。演算負荷を考慮した形式選択も扱う。出力の実体化をいつ行うかで計時範囲が変わる。 |
| Babenko・Lempitsky, [Additive Quantization for Extreme Vector Compression](https://openaccess.thecvf.com/content_cvpr_2014/papers/Babenko_Additive_Quantization_for_2014_CVPR_paper.pdf#page=2), CVPR 2014, §§2.1–2.2, 式 (1) | 複数の辞書ベクトルの和で近似し、内積も表の和で得る。今回の 2 添字は元行番号の商と余りで固定し、近似後の残差を全て反映する。 |
| Wei ほか, [T-MAC](https://arxiv.org/pdf/2407.00088#page=5), §§3.1–3.3, PDF pp.5–7 | 活性値の部分群と低ビットのパターンを使う表の事前計算。表を引く演算自体と、行番号から決まる二軸予測の補正費を証明する段階を区別できる。 |
| Kim ほか, [SqueezeLLM](https://www.stat.berkeley.edu/~mmahoney/pubs/icml2024_kim24f.pdf#page=5), ICML 2024, §§4.2–4.3, PDF pp.5–6 | 密な成分と高精度の疎な成分を分けて保持し、密な成分を量子化する。扱う精度はモデルの近似性能であり、ここで要求する任意の右入力での全行の整数一致とは異なる。 |
| Ishikawa, [Exact Optimization for Markov Random Fields with Convex Priors](https://hfs.w.waseda.jp/MRF.pdf#page=15), TPAMI 2003, 著者 PDF p.15, §3 の定理 | 順序ラベルと凸な差分費をカットに移す。二軸の [DUAL §2](DUAL.md) は各セルの観測値に応じた閾値のずらし方と共有基準ビットの制約を具体化する。退避の下界には最小カットの実行も最適ラベルの復元も要らない。 |

## 5. 調査範囲

英語で「direct sum testing rank-1」「learning and testing variable partitions L1」「partitionability testing over general groups」「two-way table additive least absolute residual」「mean squared residue row column mean」「compressed binary matrix multiplication signed sparse residual」「graph compression adjacency matrix multiplication」「computation-friendly compression of matrices」「overlapping column groups RMM」「additive quantization scalar products」「q-gram distance lower bound」「distinct substrings repetitiveness」「sum k largest functions」「Nemhauser Wolsey Fisher location submodular」「convex priors Ishikawa」および上表の方式名を検索した。リンクは確認した原論文または著者公開版であり、版が異なるとページ番号も変わる。以上は各要素との重なりを確認する調査である。組合せの新規性や同等方式の不存在、実行時間での優位は結論に含めない。
