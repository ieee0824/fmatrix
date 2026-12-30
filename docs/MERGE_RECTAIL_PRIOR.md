# Finding the order and the column gains of a matrix with sparse jumps

This note compares recovery methods. It also gives two sharper finite-sample bounds for the recovery step. They are mathematical proposals. They do not describe measured running times or imply that a compiled path implements every variant.

## Scope

The dense input has $m$ rows and $n$ columns. In a hidden order $\pi$, the unmodified matrix has entries

$$
 A_{i,\pi(j)}=c_j\left(\sum_{\ell=0}^{h-1}H_{i\ell}W_{\ell j}
                     +\sum_{k=1}^j E_{ik}\right).
$$

The gains $c_j$ are nonzero signed integers, $W$ is known in the proposed order, $W_{0j}=1$, and each transition $k$ has at most $d$ nonzero jumps $E_{ik}$. The input $A'$ may differ from $A$ in at most $e$ arbitrary cells per column. All columns are observed. The basic case has $h=2$ and $W_{\cdot j}=(1,j)^T$. The desired product uses **every observed entry of $A'$**, including any modifications. There is no promise that the original cells can be reconstructed.

For the gain argument assume $h\ge2$, $n\ge h+1$. In every consecutive $h+1$ columns, every $h$ columns of the corresponding $W$ are independent. A clean row on this window has no modified cell and no jump at the $h$ internal transitions. Assume every $h$ clean rows on the window are independent. Set

$$q=hd+(h+1)e.$$

At most $q$ rows can be unclean. The ordering argument below requires a separate strict order condition on the absolute values. Neither assumption implies the other.

## Results that transfer directly

### Known subspace and unknown diagonal gains

Transpose a clean window, so each output row becomes a snapshot. With $S=W_{\rm win}^T$, the snapshot matrix is $Y=\operatorname{diag}(c)SX$. Jumps before the window change only the coordinate of $X$ for the constant basis function.

* Balzano and Nowak, [Blind Calibration of Sensor Networks](https://doi.org/10.1145/1236360.1236372), [§4, Eq. (3)](https://nowak.ece.wisc.edu/BalzanoNowakIPSN07.pdf), project diagonally recalibrated observations onto the orthogonal complement of a known signal space. Set their offset to zero. With a single normal $v$ to $S$, the equation for a snapshot $y$ reduces to $y^T\operatorname{diag}(v)c^{-1}=0$, where the inverse is entrywise. Taking a null vector to recover inverse gains has this direct precedent.
* Nguyen and Do, [Inverse Rendering of Lambertian Surfaces Using Subspace Methods](https://doi.org/10.1109/TIP.2014.2366297), [§IV.B, Eq. (13) and §V.A, Definition 3, Theorem 1](https://minhdo.ece.illinois.edu/publications/InverseRendering.pdf#page=5), give identifiability up to a scalar for nonsingular diagonal texture, full-row-rank lighting, and a nonseparable full-rank basis. The same statement appears in Li, Lee and Bresler, [Identifiability in Bilinear Inverse Problems](https://doi.org/10.1109/TIT.2016.2637933), [preprint Theorem 3.3, Algorithm 1 and Proposition 3.6](https://arxiv.org/pdf/1501.06120#page=13). Here the $h+1$ rows of $S$ have the required property. For a split into two nonempty groups both group sizes are at most $h$, so their ranks sum to $h+1$, exceeding $\operatorname{rank}S=h$. The full-spark hypothesis on clean snapshots supplies the other rank condition.

Consequently, for any $h$ clean independent snapshots with observed normal $w$, one has $w\parallel\operatorname{diag}(c)^{-1}v$. Every $v_j$ is nonzero by the minor assumption. Thus $c_j\propto v_j/w_j$. For the affine case $v=(1,-2,1)^T$. The cross product is the codimension-one computation of this known calibration rule. The windows can have different sets of clean snapshots. An overlapping nonzero coordinate fixes their relative scale. Checking **all** overlaps, clearing rational denominators, dividing by the common gcd and fixing the first sign yields a primitive representative.

### Adversarial snapshots

Maunu and Lerman, [Robust Subspace Recovery with Adversarial Outliers](https://arxiv.org/abs/1904.03275), [Definition 1, Lemma 1 and Eq. (7), p. 7](https://arxiv.org/pdf/1904.03275#page=7), already give the applicable information bound. Their dimension is $h$, their sample size is $m$, and the outliers may be arbitrary. A different hyperplane contains at most $h-1$ clean vectors. Its support is at most $q+h-1$, whereas the correct support is at least $m-q$. The strict separation is exactly

$$m\ge 2q+h.$$

Rows touched by an error can accidentally lie in the correct plane. Count them as potentially bad throughout the argument. The counting proof handles duplications and zero corrupted vectors. This threshold for an abstract subspace **is known**. A lower bound within the narrower integer jump model needs a separate construction, given below.

For $h=2$, strict majority suffices at the threshold $m=4d+6e+2$. For $h>2$ a **wrong** hyperplane can also have a strict majority. At $m=2q+h$ its upper support is $q+h-1>m/2$. Select the highest support or require support greater than $(m+h-1)/2$. The latter test needs no $q$. A true solution passes and no rival does. The construction below with one extra clean row exclusive to the first plane attains the rival support whenever $q>0$. A stopping rule designed for a different margin should not be copied without checking it.

Hardt and Moitra, [Algorithms and Hardness for Robust Subspace Recovery](https://proceedings.mlr.press/v30/Hardt13.html), [Theorem 5, p. 4 and Condition 7, p. 7 of the PDF](https://proceedings.mlr.press/v30/Hardt13.pdf#page=4), give deterministic polynomial recovery under a different general-position condition and an inlier fraction above $h/(h+1)$ in this ambient dimension. Dependences among outliers are restricted there. Their high-dimensional complexity result does not exclude linear time with constants depending exponentially on fixed $h$.

### Deterministic linear time already follows from geometric sampling

Matoušek's [Approximations and Optimal Geometric Divide-and-Conquer](https://doi.org/10.1006/jcss.1995.1018), [published abstract, first bound](https://www.sciencedirect.com/science/article/pii/S0022000085710185), gives deterministic linear time at fixed VC dimension and fixed additive tolerance with a subsystem oracle. Here is a reduction, independent of the grouped algorithm.

1. Use labeled row indices and the ranges cut out by linear subspaces of dimension at most $h$ in dimension $h+1$. Their VC dimension is at most $h$. A dependent set cannot be shattered, and $h+1$ independent vectors cannot all be contained. On $u$ indices enumerate spans of at most $h$ rows, including the empty span, and record all their incident indices. Every trace arises from a basis of its incident rows. Deduplicating the incidence vectors in a binary trie gives $O_h(u^{h+1})$ oracle time. One can use the fixed upper bound $h$ in the oracle bound.
2. Take a $1/8$-approximation. If $m\ge4h$, the true plane $L$ has at least $m-q$ clean rows. Any proper subspace $U$ of $L$ misses at least $m-q-(h-1)>m/4$ of them. Subtracting the two approximated frequencies leaves a strictly positive gap. Hence sampled rows in $L$ span $L$. Otherwise their span would be a counterexample $U$.
3. Enumerate all $h$-tuples of the constant-size sample and score the resulting planes on the full data. For $m<4h$ just enumerate directly.

This gives $O_h(m)$ deterministic operations under the same promise. No advance knowledge of $L$ is required. The reduction is supplied here. The cited abstract does not discuss gain recovery. Alon et al., [The ε-t-Net Problem, Theorem 2](https://doi.org/10.4230/LIPIcs.SoCG.2020.5), also study hitting dense ranges with entire tuples. A tuple merely contained in $L$ may be dependent, which is why the span argument matters.

## An elementary deterministic implementation of the sharp support test

Use disjoint groups of $2h-1$ rows and one short remainder. Stream the nondegenerate normals of all $h$-subsets within each group, identifying proportional vectors including opposite signs. Skip normals containing a zero component. Compare cross products exactly, or reduce to a common primitive signed representative. Keep $\binom{2h}h-1$ Misra–Gries counters, then rescore the surviving candidates on the entire window. The counter guarantee is [Misra and Gries, Finding Repeated Elements](https://doi.org/10.1016/0167-6423(82)90012-0), [Theorem 1, p. 147](https://www.cs.utexas.edu/~misra/scannedPdf.dir/FindRepeatedElements.pdf#page=5).

For the exact remainder calculation write $m=(2h-1)a+r$, $0\le r<2h-1$, and let $g$ count clean rows. There are at most

$$N=a\binom{2h-1}h+\binom rh < (a+1)\binom{2h-1}h$$

candidate occurrences. A group of $c$ clean rows supplies at least $\max(0,c-h+1)$ correct tuples. Since $g\ge (m+h)/2$, the correct multiplicity is at least

$$g-(h-1)a-\min(r,h-1)\ \ge\
  \frac a2+\frac{r+h}{2}-\min(r,h-1)\ \ge\ \frac{a+1}{2}.$$

This exceeds $N/\binom{2h}h$. The correct projective normal survives even when the last group is tiny. Validation with $2\,\mathrm{support}>m+h-1$ completes the test. With fixed $h$ the procedure takes $O_h(m)$ arithmetic operations and constant auxiliary space per window. Its constants grow quickly. For $h=2$ it gives triples, at most $m$ cross products, and five counters. For $h=3$ it gives groups of five and nineteen counters.

This proof reduces the earlier sufficient condition $m\ge2hd+2h-1$ at $e=0$ to $m\ge2hd+h$. The separate geometric argument above is a reason to judge the grouping by its explicit constants, few passes, and integer implementation. Neither a new abstract identifiability threshold nor the first deterministic linear-time recovery theorem should be claimed.

## Robust order from three-column comparisons

Assume the underlying absolute matrix is positive and every two distinct rows give a strictly monotone ratio along the hidden columns. The direction may depend on the row pair. Equivalently, for every two ordered column pairs $P=(a,b)$ and $Q=(c,f)$, the row scores

$$u_i(P)=|A_{ib}|/|A_{ia}|,\qquad u_i(Q)=|A_{if}|/|A_{ic}|$$

induce the same strict ordering of rows if their column directions agree and opposite orderings otherwise. This follows by comparing any two rows with a cross product. A single designated monotone row pair suffices in the clean case, but does not imply this stronger corruption-tolerant hypothesis.

**Claim.** For $m\ge6e+2$, recover the order up to global reversal.

* When $P,Q$ share a column, inspect any fixed $6e+2$ rows. At most $3e$ are damaged on their union. Discard rows where a ratio would be undefined, sort the rest by the observed score for $P$ with deterministic tie breaking, and take the length of the longest strictly increasing and strictly decreasing subsequences of the observed scores for $Q$. Use exact cross products.
* At least $3e+2$ clean scores form a subsequence of the correct orientation. Two strictly oppositely monotone subsequences can share at most one position. Two lengths of $3e+2$ would need at least $6e+3$ positions. The true orientation is therefore the unique one reaching the threshold. Zeros or ties on corrupted cells cannot manufacture a second winning orientation.
* For disjoint $P,Q$ use the bridge $R=(a,c)$. Multiply the relative signs for $(P,R)$ and $(R,Q)$. Each comparison still touches at most three columns. Fix one physical pair as forward and compare every pair to this anchor. The promised comparisons describe a total order. A bounded comparison sort followed by validation also terminates on inputs outside the promise.

The strict subsequence primitive is classical. See [Fredman, On computing the length of longest increasing subsequences](https://doi.org/10.1016/0012-365X(75)90103-X), pp. 29–35, and [Aldous and Diaconis, Lemma 1, pp. 415–416](https://www.stat.berkeley.edu/~aldous/Papers/me86.pdf#page=3). For ties, replace the first tail greater than **or equal to** the current score. Sorting and both lengths take $O((e+1)\log(e+2))$ comparisons per call. Order recovery uses $O((e+1)\log(e+2)\, n\log n)$ comparisons and $O(n+e+1)$ extra space. If $e$ is unknown, take $\lfloor(m-2)/6\rfloor$ as the budget. This costs more than the known-small-$e$ case. When $m\ge12e+2$, an alternative uses $6e+1$ disjoint row pairs on each three-column comparison. At most $3e$ pairs vote wrongly or abstain. This gives $O(e+1)$ work per call and improves on testing four columns together with $8e+1$ pairs.

The resulting simultaneous sufficient bound for order and affine gains is **$m\ge4d+6e+2$**. The general gain bound $m\ge 2hd+2(h+1)e+h$ also implies the order bound. For a general $W$ the gain calculation is conditional on the orientation. If the model is closed under reversal, as for the affine basis, orienting the columns either way is harmless. For an arbitrary known basis, try both possible orientations and validate. Do not infer unique physical gains across these two trials.

For example, take basis rows $(1,1,1)$ and $(0,1,3)$, and observed rows $(4,4,4)$ and $(4,8,16)$. Forward gains $(1,1,1)$ work. In reversed order gains $(4,2,1)$ leave quotient rows $(1,2,4)$ and $(4,4,4)$, which are again in the given span. The two gain vectors are inequivalent even after reversing one and allowing global scaling.

Fogel, Vojnović and d'Aspremont, [Spectral Ranking using Seriation](https://jmlr.org/papers/v17/16-035.html), [Theorem 10 and Proposition 12](https://jmlr.org/papers/volume17/16-035/16-035.pdf#page=9), study given pairwise comparisons, including a result for a switched comparison under a separation condition. Here a changed matrix cell can affect many pairwise comparisons. The preprocessing above constructs reliable comparisons from a rectangular table. Treating a cell budget as a budget on changed tournament edges would be unjustified.

### The order bound is sharp for three columns

Let $e\ge1$, $m=6e+1$, and take rows $i=0,\ldots,6e$. Use $t_0=0$, $t_i=2(6e+i)$ for $i>0$. One possible clean table has rows $P_i=(1,1+t_i,1+2t_i)$. Another table in the same physical column labels has $Q_0=P_0$ and

| Rows | $Q_i$ with $t=t_i$ | Single changed column |
| --- | --- | --- |
| $1,\ldots,2e$ | $(1+3t,1+t,1+2t)$ | first |
| $2e+1,\ldots,4e$ | $(1,1+4t,1+2t)$ | second |
| $4e+1,\ldots,6e$ | $(1,1+t,1+t/2)$ | third |

In column order $(0,1,2)$ every row of $P$ is affine. In order $(0,2,1)$ every row of $Q$ is affine. Both have unit gains and no jumps. After dividing each reordered $Q$ row by its positive first entry, its slope is respectively $-t/(1+3t)$, $2t$, or $t/2$. These slopes are distinct within and across the three groups and distinct from zero. All entries are positive, so any two rows have strictly monotone ratio. The same holds for $P$. Select $P_i$ for half the rows of each group and $Q_i$ for the other half. The resulting observed table differs in exactly $e$ cells per column from each explanation, with orders unrelated by reversal. The bound concerns order identification with unknown row orientation. A known separating row pair protected against all changes is a different promise.

## Why one fewer row can make even known-order gains ambiguous

The abstract support argument allows arbitrary bad vectors. To match it inside the jump-and-cell model, one must also allocate them to individual transitions and cells. The following construction uses one window, $n=h+1$, $m=2q+h-1$, and $q=hd+(h+1)e>0$. It works even with strict row-ratio order on both possible unmodified matrices. No additional bound on jumps **per row** is imposed.

Use basis $W_{\ell j}=\binom{j}{\ell}$, $t=j+1$, so the underlying space $P$ consists of evaluations of polynomials of degree at most $h-1$ on $t=1,\ldots,h+1$. The two gain vectors are the all-ones vector and $(N+t)_t$ for a large positive integer $N$. Their observed subspaces are $P$ and $Q=(N+t)P$. They are different, both have dimension $h$, and they share the $h-1$ independent rows $(N+t)t^r$, $0\le r\le h-2$. In particular, the gains are primitive and inequivalent.

After these shared rows, choose $2q$ distinct increasing integers $\alpha\ge4$ and write $p_\alpha(t)=\sum_{r=0}^{h-1}(\alpha t)^r$. Append $N p_\alpha$ for the first $q$ and $(N+t)p_\alpha$ for the last $q$. This is the observed table before a final common integer rescaling. The former rows are in $P$ only, since $p_\alpha(-N)\ne0$. The latter are in $Q$ only, since they have degree $h$ and evaluation on $h+1$ points is injective through degree $h$.

**Strictness and independence.** Divide the table by $N$ and let $N$ tend to infinity. The limiting rows in order are $1,t,\ldots,t^{h-2}$ followed by the $p_\alpha$. Each consecutive row divided by its predecessor is strictly increasing over the evaluation points.

* At the transition to the first $p_\alpha$, the derivative of $p_\alpha(t)/t^{h-2}$ for $t\ge1$ is at least $\alpha^{h-1}(1-1/(\alpha-1)^2)>0$ by summing the negative-power terms.
* For $\beta>\alpha$, expand $p_\beta(t')p_\alpha(t)-p_\beta(t)p_\alpha(t')$ for $t'>t>0$. Pairing degrees $r>s$ gives products $(\beta^r\alpha^s-\beta^s\alpha^r)(t'^rt^s-t^rt'^s)>0$.

All row pairs have strictly increasing ratios by multiplication of positive ratios. Every $h$ limiting rows are independent. In the monomial coefficient matrix expand at selected monomial rows, leaving a generalized Vandermonde minor in distinct positive $\alpha$. A nonzero polynomial with at most $k$ monomials cannot have $k$ distinct positive roots, by factoring out the lowest power and applying Rolle's theorem inductively. Thus the minor with $k$ remaining rows is nonsingular. Evaluation at any $h$ different points preserves independence.

**Realizing the per-column budgets.** In either explanation, the $q$ rows exclusive to the other plane need a correction. Let $c$ be the proposed gain vector. Divide such an observed row coordinatewise by $c$ to obtain $y$. A normal to $P$ is $v_j=(-1)^{h-j}\binom hj$.

1. Allocate $d$ rows to each of the $h$ transitions $k=1,\ldots,h$. For the suffix indicator $s_k(j)=[j\ge k]$, one has $v^Ts_k=(-1)^{h-k}\binom{h-1}{k-1}\ne0$. Subtract $(v^Ty)/(v^Ts_k)$ times $s_k$ to obtain a polynomial row. Restoring that single jump explains the observed row with no modified cell.
2. Allocate $e$ of the other rows to each of the $h+1$ individual positions $j$. Change $y_j$ by $-(v^Ty)/v_j$ to get a polynomial row. The proposed unmodified row is this corrected vector multiplied back by $c$. Restoring its one modified cell gives the observed row. These rows need no jumps.

For both choices of $c$, after normalization by $N$ the unmodified table has the same limit as the observations. Indeed $c/N$ for the second choice converges entrywise to one and the preceding linear projections fix the limiting polynomial rows. For the first choice apply the projection directly to the row divided by $N$. The strict inequalities and nonzero minors are finite in number and persist for all sufficiently large $N$. All coefficients, gains, jumps and cell values are rational with integer gains. Multiply both clean tables and the observations by a common positive denominator to make the entries, basis coefficients and jumps integral simultaneously. The gain vectors need no change.

Thus the same input has two incompatible gain explanations at $m=2q+h-1$, even with the column order fixed. At $m=2q+h$, add one more row exclusive to the first plane using the same ordered construction. Under that first explanation its budgets still suffice. The second plane then has $q+h-1$ votes and can pass a plain majority for $h>2$, although it fails the correct support test.

This is a sharp worst-case bound over the stated class, with an explicit polynomial basis. It does not prove a necessity result for each possible $W$, long overlapping sequences, an additional slope-majority requirement on every row, or the special square family used for other comparisons. For $q=0$, $h$ independent clean rows suffice. With only $h-1$ rows the common rows in the construction already exhibit ambiguities if no rank requirement is imposed.

## Meaningful controls for a recovery experiment

Separate order, gain, and exact product verification. An oracle supplying the true order and gains is an application-cost reference. A fair discovery comparison supplies all contenders with the same unmodified metadata and the same observed cells. Test both randomly scattered and concentrated errors. Include corrupted zeros, sign flips, modifications divisible by the true gain, clean normal changes from one window to the next, and near-threshold bad rows all lying in a competing plane.

1. **Order controls.** Use a designated clean ratio when available. With per-column modifications compare the four-column disjoint-pair vote, its three-column bridge version, and the strict subsequence test. For small $m$, enumerate the candidate clean row subsets on each triple as an independent orientation oracle. Count failed discoveries separately from incorrect output. The simultaneous threshold does not promise a small constant when $e$ grows.
2. **Gains without robust fitting.** Compare column gcd normalization, clean nullspace calibration, and the proposed robust calibration on the same order. A column gcd is $|c_j|$ times the gcd of the unscaled column and discards the gain sign. If quotient columns are primitive and positive gains are known, this control can already be exact. Lipor and Balzano, [Robust Blind Calibration via Total Least Squares, Eqs. (4)–(6)](https://web.cecs.pdx.edu/~lipor/Papers/lipor2014robust.pdf#page=2), consider subspace misspecification and noise. A small fitted residual is insufficient to certify integer identities.
3. **Exact exhaustive oracle.** Enumerate all independent $h$-tuples and score their projective normals by exact dot products. Use this on small inputs to check the grouped routine. The problem is a homogeneous maximum-consensus fit. Classical Euclidean exact fitting is also related, see [Guibas, Overmars and Robert, abstract](https://doi.org/10.1016/0925-7721(95)00020-8). In the affine case, dividing by a common nonzero coordinate maps a homogeneous plane to an ordinary line, but an arbitrary damaged vector may have a zero denominator or duplicate another projected point. Preserve multiplicities.
4. **Repeated votes.** [Siegel, Robust regression using repeated medians](https://doi.org/10.1093/biomet/69.1.242), pp. 242–244, motivates an exact nested-majority comparator. For $h=2$ fix each pivot, take the majority projective normal over its partners, and then the majority over pivots. Every clean pivot has $g-1>q$ clean partners at the threshold. For general $h$, recurse on ordered prefixes of distinct rows and take a majority at each level. A clean prefix of length $r<h$ has at least $m-q-r>q$ clean extensions. Induction gives the correct root answer in $O_h(m^h)$ time. Return a sentinel for degeneracy, verify at the end. These costs concern the categorical adaptation only.
5. **Random sampling with exact certification.** [Fischler and Bolles, Random Sample Consensus](https://doi.org/10.1145/358669.358692), and [Maunu and Lerman, §4, Algorithm 1](https://arxiv.org/pdf/1904.03275#page=9), motivate drawing uniform distinct indices within each tuple. With independent trials, a clean tuple occurs with probability $p=\binom gh/\binom mh$ per trial. Under the promise the failure probability after $T$ trials is at most $(1-p)^T$, before accounting for any other route to success. Score with $2\,\mathrm{support}>m+h-1$. This gives a strong expected-time baseline for small fixed $h$. Report seeds, number of passes, and capped failures. [McIlroy et al., Deterministic Sample Consensus with Multiple Match Hypotheses](https://doi.org/10.5244/C.24.111), [pp. 1–2](https://bmvc10.dcs.aber.ac.uk/proc/conference/paper111/paper111.pdf#page=2), select hypotheses using match probabilities. The worst-case group argument needs no quality ranking.
6. **Robust decomposition.** Dorffer et al., [Outlier-Robust Calibration Method for Sensor Networks](https://doi.org/10.1109/ECMSM.2017.7945907), [§IV, Algorithm 2](https://www-lisic.univ-littoral.fr/~puigt/Publications/cdmpgdgr_ecmsm2017.pdf#page=4), already combine sparse-error separation and subspace calibration. Their IALM-RPCA preprocessing feeds LS, SVD or TLS. A closer local comparator for corrupted snapshots is Xu, Caramanis and Sanghavi, [Robust PCA via Outlier Pursuit, Algorithm 1, §3.2 Theorem 1](https://proceedings.neurips.cc/paper_files/paper/2010/file/fe8c15fed5f808006ce95eddb7366e35-Paper.pdf#page=4). It targets the column space of a low-rank matrix with column outliers, under an incoherence and outlier-fraction condition. Transpose the narrow window for that model. A single permanent jump can affect the full remaining row, so treating all jumps as sparse entrywise changes of one global rank-$h$ matrix is unjustified.
7. **Error correction with known design.** In [Candès and Tao, Decoding by Linear Programming, §1, Eqs. (1.1)–(1.3)](https://arxiv.org/pdf/math/0502327#page=2), a known measurement operator and sparse additive errors are separated with an annihilator and additional recovery conditions. Here the diagonal gains multiply a known subspace, and the unmodified snapshots themselves are unknown. The support-count argument uses exact incidence and no restricted-isometry assumption. The output contract is also different.

For the affine product, with the recovered primitive gain representative $\widehat c$, retain an exact decomposition $A'_{i,\pi(j)}=\widehat c_jY'_{ij}+R_{i,\pi(j)}$. Use a deterministic quotient convention. The number of nonzero remainders is at most $ne$ under the model. Each changed quotient touches at most two consecutive differences. Taking each row's modal difference leaves at most $\operatorname{nnz}(E)+2ne$ exceptions in total. A changed cell divisible by $\widehat c_j$ has zero remainder and can still affect the differences. Verify the rebuilt matrix against **all** observed cells, count the actual storage and work, and fall back on any failed check. Passing this check certifies the multiplication even outside the discovery promise. It does not certify that the hidden order, gains, or error locations were unique.

Report bit widths separately from arithmetic counts. Use widened exact products for comparisons, minors and support tests. Integer inputs needed by the lower-bound construction can exceed a machine word. Use it to separate information limits from algorithmic cost.

## Small independent checks

The following finite checks used JavaScript with BigInt for the determinant examples. No device timing was used.

* For $2\le h\le19$ and $h\le m<800$, use $q=\lfloor(m-h)/2\rfloor$. Across 14,211 pairs of parameters the remainder formula gave a strict heavy-hitter inequality. Reproduce by checking $\big(m-q-(h-1)a-\min(r,h-1)\big)\binom{2h}h>a\binom{2h-1}h+\binom rh$.
* For the gain examples take $N=10^{30}$ and $\alpha=4+i$ at zero-based row $i$ after the shared rows. For $h=2,3,4,5$ and $(d,e)=(1,0),(0,1),(1,1)$, take the first $hd$ opposite rows in cyclic transition order and the rest in cyclic cell order. Check both supports, all adjacent $2\times2$ minors on the unmodified tables and every $h$-row minor of the first $h$ columns on rows without jumps after correction. For the cell repair use a normal $w_j=v_j/c_j$ cleared of denominators. The row $a$ with coordinate $j$ repaired is positively proportional to $\operatorname{sign}(w_j)(w_j a-(w^Ta)\mathbf e_j)$. The case $h=5,d=e=1$ has 26 observed rows, supports 15 and 15, and 20,349 clean-of-jumps minors per explanation. The argument by continuity above covers arbitrary fixed sizes.
* For the order ambiguity use $e=1,2,3,8,21$. Verify both clean permutations give arithmetic progressions and each explanation differs in exactly $e$ cells per physical column. For $e=1$ the observed rows can be $(1,1,1),(1,15,29),(49,17,33),(1,19,37),(1,81,41),(1,23,45),(1,25,13)$.

The strongest direct precedents here are the clean calibration criterion and the exact adversarial-subspace threshold. Deterministic linear time for fixed dimension follows by a separate reduction to existing geometric sampling. The specific points left to compare are the small-counter implementation, the three-column orientation test, the integer constructions realizing both error budgets, and the connection to a verified product of the observed matrix. No priority claim follows from the scope of this search.
