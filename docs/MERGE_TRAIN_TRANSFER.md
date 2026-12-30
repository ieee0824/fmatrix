# What transfers from training columns to a new right-hand side?

A tree trained on a fixed integer matrix $A$ computes the correct product for **every** new column. Its cost can change substantially. Even for a square binary matrix of determinant $\pm1$, changing the support of the right-hand side while keeping its number of nonzeros fixed can make every training minimizer cost a factor proportional to the dimension more than the best tree for the new input.

This note gives sufficient sample sizes, an independent holdout check, and a family that needs a linear number of samples for relative accuracy. The objective is the [split price](MERGE_TRAIN_BOUND.md) of a common ordered binary tree. We count nonzero operand transfers and binary additions or subtractions. The results do not bound elapsed time, sign repairs, memory, or savings from dynamic reuse of expression names.

## 1. Sampling model and prices

Fix an $m\times d$ matrix, the order of its columns, the rule for identifying equal or opposite expressions, and a nonempty family of allowed trees. Each tree is used for all output rows and right-hand sides. For a split $e=(\ell,t,r)$, restrict each row to $[\ell,r)$. Count each distinct restriction once and keep only restrictions having a nonzero coefficient on both sides of $t$. Call their number $B_e$.

For one input $X$, each kept restriction with left and right values $a,b$ pays

$$
[a\ne0]+[b\ne0]+[a\ne0][b\ne0].
$$

The price depends on the split and $X$ alone because the two child sums are exact, including when using arithmetic modulo $2^{64}$. It is unchanged by reversing both signs. Let $f_e(X)$ sum these prices, and put $R_e=3B_e$. Thus $0\le f_e\le R_e$. Write

$$
f_T(X)=\sum_{e\in T} f_e(X),\qquad
F_T=\mathbb E_P f_T(X),\qquad
\widehat F_T=\frac1p\sum_{i=1}^p f_T(X_i).
$$

Assume $p\ge1$ independent draws from the same distribution $P$ as the future column. Coordinates of a column may be arbitrarily dependent. If several columns in a batch are dependent, use independent batches as observations and take a prescribed average within each batch. That estimates the corresponding batch-average risk. Repeating a timing loop on the same four inputs does not increase $p$.

Let $H$ be a learned tree satisfying $\widehat F_H\le\alpha\min_T\widehat F_T$. Exact minimization gives $\alpha=1$. The two upper-price methods in the [training planner](../factorgrid/merge_train.go) allow $\alpha=6/5$. These statements use `Static=0`. A fixed nonnegative surcharge per split can be added to both population and empirical prices. The API charges `Static` once for the entire sample, so its per-column weight is `Static` divided by $p$. Hold this weight fixed when comparing learning curves. The confidence statements concern the simultaneous event for all trees. If a planner can reject a sample because of a budget, report rejections too. The same confidence level need not hold conditional on successful planning.

## 2. A uniform bound using only split prices

Let $N$ count distinct splits that can occur and have $B_e>0$. Then $N\le\binom{d+1}{3}$. When $N=0$ all prices vanish. Otherwise define $u=\log(2N/\delta)$ for $0<\delta<1$, using natural logs. For each tree write $R_T=\sum_{e\in T}R_e$ and

$$
R_{\max}=\max_T R_T
\le 3\sum_i\max(\operatorname{nnz}(A_{i,:})-1,0).
$$

Before sharing, each row has at most one fewer binary gates than its number of nonzeros. Maximizing the sum of $R_e$ with interval dynamic programming gives the exact $R_{\max}$ for unrestricted ordered trees. In a restricted family, splits common to every tree can be dropped if the empirical approximation guarantee applies to the remaining prices.

**Additive bound.** With probability at least $1-\delta$, all trees satisfy

$$
|\widehat F_T-F_T|\le R_T\sqrt{u/(2p)}.
$$

For each split apply Hoeffding's inequality to the independent observations of $f_e/R_e$ and take a union bound over splits. To see the constant directly, the log moment generating function of a centered variable in an interval of length one has second derivative at most $1/4$, the variance bound under exponential tilting. Its value and first derivative vanish at zero, giving the upper bound $t^2/8$. The two tails of a sample mean at distance $v$ then sum to at most $2\exp(-2pv^2)$. No independence across splits is needed.

Let $T_*$ minimize $F_T$ and $F_*=F_{T_*}$. On the same event,

$$
 F_H \le \alpha F_*+(R_H+\alpha R_{T_*})\sqrt{u/(2p)}.
$$

Consequently $p\ge (1+\alpha)^2u/(2\epsilon^2)$ suffices for an excess of at most $\epsilon R_{\max}$ above $\alpha F_*$. This price scale matters. The logarithmic dependence on $d$ comes from counting splits instead of exponentially many trees.

**Relative bound.** Suppose a finite $\kappa$ satisfies $R_T\le\kappa F_T$ for every admissible tree. For $0<\eta<1$,

$$
 p\ge 4\kappa u/\eta^2
 \quad\Longrightarrow\quad
 F_H\le \alpha\frac{1+\eta}{1-\eta}F_*
 \quad\text{with probability at least }1-\delta.
$$

Take $\eta=\epsilon/(2+\epsilon)$ for a factor $\alpha(1+\epsilon)$. For a proof, let $0\le Z\le1$ have mean $\mu$. Convexity and $1+x\le e^x$ give, for $0<s\le1$,

$$
 \mathbb E e^{\pm s(Z-\mu)}
 \le \exp(\mu(e^{\pm s}-1\mp s))
 \le \exp(\mu s^2).
$$

Apply Markov's inequality to the product of the exponentials with $Z=f_e/R_e$. Simultaneously over splits, the absolute deviation of each price mean is at most $s\,\mathbb E f_e+R_e u/(sp)$. Sum over the tree and set $s=\eta/2$ to bound its deviation by $\eta F_T$. The empirical guarantee now implies the claim.

### When a relative scale is available

* If every nonzero child expression has a coefficient $a_j$ for which every atom of $a_jX_j$ conditional on all other coordinates has probability at most $1-\rho$, each child survives with probability at least $\rho$. Conditioning on all coordinates except such a left coordinate leaves the right value fixed, so both survive with probability at least $\rho^2$. One may use $\kappa=3/(2\rho+\rho^2)$. For modular arithmetic with $v$ factors of two in $a_j$, the relevant atoms are those of $X_j\bmod 2^{64-v}$. Independent uniform signed bytes and nonzero signed-byte coefficients permit $\rho=255/256$.
* For a uniformly chosen support of exactly $s_0>0$ positions and independent uniform nonzero signed bytes on it, that conditional assumption can fail. With nonzero signed-byte coefficients, a child with $h$ nonzeros is hit with probability $q_h=1-\binom{d-h}{s_0}/\binom{d}{s_0}$. Given a hit, at most one of the 255 possible values at a chosen active position cancels the sum. Thus the two child survival probabilities alone give $\kappa=3d/(2(254/255)s_0)$. This coarse bound ignores the additional cost of both children surviving.
* Any deterministic lower bound $L>0$ on $F_*$ permits $\kappa=R_{\max}/L$. For example, on each column count distinct nonzero output values **by structural expression** requiring at least two terms. Each such expression receives at least one transfer. Equality of numerical output values alone does not identify structural classes. If estimating an expected lower bound from data, give that estimate its own confidence allowance.

## 3. Checking only selected splits on independent data

Choose $H$ and a set $S$ of splits using training data. Freeze both before drawing $q$ independent holdout columns from the deployment distribution. The holdout must be independent of all choices made during training. For each $e\in S$, form an interval $[l_e,u_e]$ for $\mathbb E f_e$ using its holdout mean and half-width

$$
 R_e\sqrt{\frac{\log(2|S|/\delta)}{2q}},
$$

clipped to $[0,R_e]$. Give every unmeasured split its deterministic interval $[0,R_e]$ or a proved tighter one. If $S$ is empty, only deterministic intervals are used. The intervals cover all means simultaneously with probability at least $1-\delta$, conditional on the training data.

For a target factor $\beta\ge1$, give each split weight

$$
 w_e=\begin{cases}
 u_e+(\beta-1)l_e & e\in H,\\
 \beta l_e & e\notin H.
 \end{cases}
$$

One ordinary minimization over all admissible trees gives a certificate

$$
 F_H-\beta F_* \le \sum_{e\in H}u_e-\min_T\sum_{e\in T}w_e .
$$

For a fixed competitor $T$, a common split has coefficient $1-\beta$ and contributes at most $(1-\beta)l_e$. The two differences of sets contribute at most $u_e$ or $-\beta l_e$. Maximizing over competitors proves the formula. It is exact for the relaxation that lets each mean vary independently in its interval. Actual split means can be correlated. At $\beta=1$ common split uncertainty cancels exactly.

A nonpositive right-hand side certifies the requested factor. An inconclusive result can reflect unmeasured alternatives, even with unlimited data on $S$. Looking at the holdout to enlarge $S$ requires a simultaneous bound covering all potential choices, or fresh independent validation batches with failure probabilities summing to at most $\delta$. A comparison confined to a frozen shortlist of $K$ competitors can instead use one paired difference for each competitor. Its range has length at most $\sum_{e\in H\triangle T}R_e$, and the log term becomes $\log(2K/\delta)$. That comparison covers the shortlist alone.

## 4. A square binary family separating training and deployment

Fix $k\ge2$ and $m=d=3k+1$. Use column order

$$
 a_1,b_1,a_2,b_2,\ldots,a_k,b_k,u_1,\ldots,u_k,z .
$$

Give the matrix the following row supports, with every listed coefficient equal to one.

|Row|Support|Number of rows|
|---|---|---:|
|$C_i$|$\{a_i,b_i,z\}$|$k$|
|$T_j$|$\{b_1,\ldots,b_k,u_j,z\}$|$k$|
|Singletons|$\{b_i\}$, then $\{z\}$|$k+1$|

Permuting columns to the order $a,u,b,z$ yields a unit upper triangular matrix. Its determinant in the original order is $\pm1$, so it is invertible over the integers and modulo $2^{64}$. The permutation proves invertibility only. The optimizer must use the displayed interleaved order. The singleton rows incur no split price.

Consider binary columns $X_A,X_Z,X_B$ with supports

$$
 \{a_1,\ldots,a_k\},\qquad
 \{z\},\qquad
 \{z,u_1,\ldots,u_{k-1}\},
$$

respectively. Both $X_A$ and $X_B$ have exactly $k$ nonzeros, all in coordinates used by binary expressions. The proof works over the integers or modulo $2^{64}$ because only sums of at most two active entries occur in any row.

### Exact joint lower boundary

Follow the path from the root to the rightmost leaf $z$. Its successive left subtrees partition the other leaves into contiguous blocks. Let $g$ count indices $i$ for which $a_i$ and $b_i$ lie in different blocks. For every tree, its price on $X_A$ is $A_g$. Its prices on $X_Z$ and $X_B$ are bounded below by $Z_g$ and $B_g$, respectively, where

$$
\begin{aligned}
 A_g &= 2k-g,\\
 Z_g &= k+g+k\max(1,g),\\
 B_g &= Z_g+3(k-1).
\end{aligned}
$$

For every $g=0,\ldots,k$ one tree attains all three values together.

**Proof.** When $a_i,b_i$ are in the same block, $C_i$ first combines them, then combines the result with $z$. This costs 2 on $X_A$ and 1 on either input containing $z$. When they are separated, $b_i,z$ combine first and the costs reverse. No charged gate of these rows is shared with another row. In particular a restriction containing both $b_i$ and $z$ in a target row $T_j$ also contains $u_j$.

The $T_j$ rows cost zero on $X_A$. Let $L$ count blocks that contain at least one $b_i$. At each of these blocks every $T_j$ receives a nonzero contribution from the side containing $z$. The restriction still includes the private coordinate $u_j$, giving $k$ distinct recipients. Each of the $g$ cuts immediately before a $b_i$ starts a distinct such block, so $L\ge\max(1,g)$.

On $X_B$, each $j<k$ adds at least three more units. If the split joining $u_j$ and $z$ is outside the $L$ counted splits, it costs three. Otherwise its cost increases from one to three, and within the block at least one more transfer joins the active $u_j$ to a structural expression containing a $b_i$. All of these additional gates contain the private coordinate.

For $g>0$, place boundaries immediately after $a_1,\ldots,a_g$ and nowhere else before the final block ends just before $z$. For $g=0$, put all leaves except $z$ in one block. Split the final block between the $a,b$ part and the $u$ part. This realizes $L=\max(1,g)$ and exactly three additional units for each active $u_j$. The rest of each subtree can be completed in any order respecting the leaf sequence. This proves simultaneous attainment.

Every training minimizer on $X_A$ alone has $g=k$. Its new-input price divided by the best ordered-tree price is at least $(k+2)/2$ on $X_Z$, and at least

$$
 \frac{k^2+5k-3}{5k-3}
$$

on $X_B$ with exactly the same number of active inputs as $X_A$. Both lower bounds grow linearly in $d$. On a mixture of these three columns, the linear surrogate has the same ranking as the true price. There are no cancellations. The count of two-active-operand gates is zero on $X_A,X_Z$ and exactly $k-1$ on $X_B$, since each active $u_j$ meets $z$ once at a private gate. The surrogate equals $6/5$ of the true price minus $3/5$ per such gate. The subtraction is independent of the tree.

## 5. How many independent samples can be necessary?

Suppose each training and future input independently equals $X_B$ with probability $\theta$ and $X_A$ otherwise. The learner knows the matrix and can know the two possible columns. It must select **one tree** before seeing the next input. The only information about $\theta$ is from the samples.

For $g\ge1$ the best expected cost at $g$ changes by $-1+(k+2)\theta$ when $g$ increases by one. The change from 0 to 1 is $-1+2\theta$. Thus $g=k$ is optimal for $\theta<1/(k+2)$, $g=1$ for $1/(k+2)<\theta<1/2$, and $g=0$ for $\theta>1/2$. Both adjacent choices tie at $1/2$. All $g\ge1$ tie at $1/(k+2)$.

**Necessary sample size.** Let $0<\epsilon\le1/32$ and $0<\delta<1/2$. Put $b=16\epsilon$ and $\theta_\pm=(1\pm b)/(k+2)$. Any learner returning a tree within a factor $1+\epsilon$ of the optimal expected cost with probability at least $1-\delta$ under both laws must have

$$
 p\ \ge\
 \frac{(k+2)(1-2\delta)\log((1-\delta)/\delta)}
      {8\cdot16^2\epsilon^2}.
$$

Indeed, the $g=0$ witness costs $2k+3(k-1)\theta_\pm\le3k$ in expectation. The best $g$ is $k$ under the lower probability and 1 under the higher. Picking $g$ on the wrong side of $(k+1)/2$ incurs excess at least $b(k-1)/2>\epsilon F_*$, including when $g=0$. Either decision at the midpoint suffices. The returned tree thus distinguishes the two laws with each error probability at most $\delta$.

For one Bernoulli observation, $\log x\le x-1$ gives

$$
 D(\theta_-\Vert\theta_+)
 \le\frac{(\theta_--\theta_+)^2}{\theta_+(1-\theta_+)}
 \le\frac{8b^2}{k+2}.
$$

The expected log likelihood ratio adds over $p$ independent observations. Independent internal randomness contributes zero. Grouping outcomes by the final binary decision can only decrease this quantity by the log-sum inequality. The probabilities of declaring the lower law are at least $1-\delta$ and at most $\delta$ under the two laws. Their binary relative entropy is minimized at these endpoints, giving at least $(1-2\delta)\log((1-\delta)/\delta)$. Combining the bounds proves the formula.

For $\delta\le1/4$ this is $\Omega(d\log(1/\delta)/\epsilon^2)$. The target here is a relative error against the exact expectation optimum. It does not imply the same dependence on $\epsilon$ for a relaxed target factor $(6/5)(1+\epsilon)$.

**A matching order for this family.** Suppose it is known that $\theta$ lies between $1/(2(k+2))$ and $3/(2(k+2))$. Compare the empirical frequency to $1/(k+2)$, choosing the witness with $g=k$ at or below the threshold and $g=1$ otherwise. A frequency error at most $\epsilon/(k+2)$ gives excess at most $(k-1)\epsilon$, even on a wrong decision. Here $F_*\ge k$. The exponential estimate in Section 2 with a single Bernoulli variable and $s=\epsilon/3$ shows that

$$
 p\ge6(k+2)\log(2/\delta)/\epsilon^2
$$

suffices. This matching order uses the two known possible inputs. The general split bound retains its logarithmic factor.

## 6. Checks and interpretation

The [independent Go tests](../tools/mergecheck/trainbound/transfer_test.go) use no planner. They check a unit triangular form and the support sizes, derive local prices from restricted binary row sets, and count every joint tuple of the three prices and $g$ by interval dynamic programming. They count multiplicities of ordered trees, including those giving the same prices. They also test mixture choices, the surrogate identity, and all corners of one ten-split confidence box for four leaves.

~~~sh
go test ./tools/mergecheck/trainbound -run '^TestTransfer' -count=1 -v
~~~

For $k=4$ there are 13 leaves and 208,012 trees. The joint boundary is

|Training price on $X_A$|Minimum on $X_Z$|Minimum on $X_B$|
|---:|---:|---:|
|4|24|33|
|5|19|28|
|6|14|23|
|7|9|18|
|8|8|17|

At $k=12$, the expected count is 11,959,798,385,860,453,492 trees represented by 28,274 joint tuples. The two-point mixture has an exact expectation obtained by weighting two evaluations, so repeated timing measurements need not estimate this expectation.

The separation concerns fixed-order trees. A method that recognizes the sum of all $b_i$ and uses it across the $T_j$ rows can exploit this family directly. Benchmarks should include that control, a sparse column method, preparation time, and full output writes. The distributional guarantees also require an explicit deployment law. With a shift of at most $\tau$ in total variation from training law $P$ to deployment law $Q$, boundedness gives $|F_T(Q)-F_T(P)|\le\tau R_T$ for each tree. Section 4 illustrates why a bound on the shift or another assumption is needed.
