# Choosing a shared addition tree from observed cancellations

[Cost model and proof](MERGE_TRAIN_BOUND.md) · [Transfer analysis](MERGE_TRAIN_TRANSFER.md) · [Implementation](../factorgrid/merge_train.go) · [Split prices](../factorgrid/merge_train_dp.go) · [Prefix index](../factorgrid/merge_train_index.go) · [Sweep](../factorgrid/merge_train_sweep.go)

## Assessment

The closest sources divide the work among several fields. ROVER evaluates equivalent arithmetic circuits on stimuli. SpMachO chooses a sparse matrix chain by interval dynamic programming. Positional string indexes expose changes in the number of distinct restricted rows. Existing support-counting methods bound or compute intersections. Each of these ideas has a clear precedent.

The specific question here is whether those ingredients can be combined **for a common ordered tree, with exact signed coefficient sharing, under a cost that charges nonzero operand transfers and binary arithmetic on a sample**. I found no single source below with the same split statistic, sparse pricing procedure and approximation guarantee. These sources alone cannot establish priority.

Two additional checks below matter for claims about the result. The tighter upper-bound planner also has a sharp $6/5$ example, with five columns and one right-hand side. Even all interval activity counts kept separately per physical row can lose the same factor when sample identities have been discarded. The latter statement needs a precise restriction on which data the algorithm sees.

## What is optimized

Fix the integer matrix $A$, its coordinate order and a collection of $p$ sample columns. A full binary tree over those coordinates is common to every output and every sample. At a split $(\ell,t,r)$, keep one representative of each distinct parent coefficient restriction, up to overall sign. Drop a restriction with coefficients on only one side, since the compiled circuit contracts it. A *numerical* zero on one side of a retained binary gate still leaves a possible transfer from the other child.

For each retained class and sample, write $a,b$ for the two child sums. Let $U_L,U_R,C$ count nonzero left inputs, right inputs and results. Let $U=U_L+U_R$, $D_2$ count pairs with both operands nonzero and $Z$ count nonzero pairs cancelling to zero. The split price is

$$
 W=U+D_2=2U-C-Z.
$$

A cancellation costs two transfers and one operation at its own gate. Its benefit can appear further up the tree. The optional static charge is a fixed multiple of the number of retained gates, levied once over the entire sample. All proofs and examples below concern exact reassociative arithmetic. The Go implementation uses signed 64-bit wraparound, including the self-negative value. Floating-point reassociation would require a separate contract.

One useful identity is that the local nonzero indicators depend only on the two intervals and the sample. The choice of either child's internal tree cannot change those indicators. Sharing within a fixed interval is determined by coefficients, independent of observed values. Consequently every legal tree has an additive split price, and ordinary interval dynamic programming is exact for the specified objective. This excludes general DAG extraction, data-dependent rewrites, memory-traffic timing, delayed sign repairs and predictions on future inputs.

## Closest primary sources

### Profiles, expression sharing and program synthesis

- **Coward, Drane, Morini and Constantinides, [Combining Power and Arithmetic Optimization via Datapath Rewriting, §§3.3–3.4, equations (6)–(7)](https://arxiv.org/pdf/2404.12336#page=5).** ROVER simulates one representative per equivalence class of its e-graph using supplied or generated input stimuli. It estimates power from input and output switching activity and area, then extracts a design with an ILP that accounts for shared subexpressions. This is the strongest overlap with profiling many equivalent plans cheaply. Toggle activity depends on transitions between successive stimuli. Here sample order is irrelevant and the conjunction of two nonzero inputs has a discrete cost. Here a dynamic program suffices because all outputs use one common split per interval, and each parent has a fixed activity profile under every implementation of its two children.
- **Tridgell et al., [Unrolling Ternary Neural Networks, §§4.1–4.3, pp.10–12](https://phwl.org/assets/papers/ternary_trets19.pdf#page=11).** The authors compare graph-based constant matrix optimization, eliminating frequent signed pairs, and eliminating larger expressions common to pairs of outputs. Signed sharing across linear forms and reduction of static adder count are established techniques. Their synthesis can use pairs outside any one interval hierarchy. A ternary signed pair heuristic is therefore a useful unrestricted comparison, provided the resulting graph is evaluated under the same dynamic accounting.
- **Püschel et al., [SPIRAL: A Generator for Platform-Adapted Libraries of Signal Processing Algorithms, §5.2, p.21](https://www.cs.cmu.edu/~coral/old/publinks/mmv/04Spiral.pdf#page=21).** Rule trees are optimized by storing the best implementation of a subtransform. They discuss explicitly why local timings can change in a larger program, and the variant retaining several alternatives. This is a reason to time a shortlist of trees separately from proving optimality of their operation counts.
- **Albarghouthi, Gulwani and Kincaid, [Recursive Program Synthesis, p.10, Proposition 1](https://www.microsoft.com/en-us/research/wp-content/uploads/2016/12/cav13.pdf#page=10).** Escher can merge expressions with matching observations under an example-matching specification. That technique would be unsafe as a general equivalence test here. Sample columns determine prices. Only algebraic identities of coefficient restrictions may justify reuse for every future right-hand side.

### Sparse numerical planning

- **Kernert, Köhler and Lehner, [SpMachO, Algorithm 1 and §4.1, Lemma 4.1 / equation (5)](https://openproceedings.org/2015/conf/edbt/paper-117.pdf#page=4).** Their cubic matrix-chain optimizer considers sparse and dense formats, conversion costs and memory. The [density model on p.294](https://openproceedings.org/2015/conf/edbt/paper-117.pdf#page=6) explicitly rules out numerical cancellation. The dynamic programming skeleton is close. The optimized objects are products of a sequence of matrices and physical plans. Here one product is fixed and the alternatives reassociate its inner sums.
- **Sommer et al., [MNC, §2 assumption A1](https://mboehm7.github.io/resources/sigmod2019.pdf#page=2) and [Algorithm 1, §§3–4](https://mboehm7.github.io/resources/sigmod2019.pdf#page=6).** MNC propagates structured sparsity statistics through matrix expressions and reuses intermediate sketches for subchains. The authors explicitly identify cancellation as excluded by the estimator model. A strong control should go beyond independent density estimates and use every observed product's actual zero pattern before addition.
- **Naumann, [On Sparse Matrix Chain Products, CSC 2020, pp.118–127, publisher abstract](https://doi.org/10.1137/1.9781611976229.12).** The numerical problem allows equality of arbitrary entries of matrix factors as well as sparsity. Its NP-completeness prevents a blanket claim that numerical equalities have been ignored in prior matrix planning. The abstract establishes no reduction to this ordered additive pricing problem. I could verify the abstract only, so I do not rely on the details of the hardness proof.
- **Deeds et al., [Galley, §5.6](https://willowahrens.net/assets/documents/deeds_galley_2024.pdf#page=7) and [§§7.1–7.3.2](https://willowahrens.net/assets/documents/deeds_galley_2024.pdf#page=9).** Galley uses greedy and bounded dynamic searches over aggregate orders. Its support model expresses elementwise addition and reduction through union and projection and uses degree statistics for upper bounds. These operations describe possible support. Over signed integers, a projected nonempty fiber may sum to zero. A close implementation control would reuse the same tree search and replace numerical activity by this structural upper bound.
- **Yan et al., [Fast Autoscheduling for Sparse ML Frameworks, §III-A and Algorithm 1, 2026](https://ajroot.pl/publications/cgo2026-scorch.pdf#page=3).** Their filter-ordering heuristic also accounts for workspaces and transpositions. Any claim about practical execution should include memory layout and planning overhead. Their scheduling variables differ from the choice of a signed reduction tree.

### Aligned strings, databases and support counting

- **Norri, Cazaux, Kosolobov and Mäkinen, [Linear time minimum segmentation enables scalable founder reconstruction, Theorem 1 and the section on the minimum segmentation problem](https://link.springer.com/article/10.1186/s13015-019-0147-6).** The underlying string problem takes aligned rows and uses positional Burrows–Wheeler divergence values to find starts where the number of distinct restricted strings changes. The optimization is a flat segmentation minimizing a maximum subject to a minimum length. This directly precedes counting distinct restrictions by boundary thresholds. Signed equivalence, suppression of unary restrictions, three split coordinates and numerical prefix runs require additional reasoning.
- **Leis et al., [How Good Are Query Optimizers, Really?, §§5.2–5.4](https://www.vldb.org/pvldb/vol9/p204-leis.pdf#page=8).** They separate cardinality errors from cost-model errors by injecting true cardinalities and comparing to execution time. Their in-memory cost includes tuples flowing through a tree. A fair analog here is to compare observed split prices with exact replay first, then ask separately whether exact prices rank execution times well.
- **Cai, Balazinska and Suciu, [Pessimistic Cardinality Estimation, §3, especially the partitioned bound and §3.4](https://waltercai.github.io/assets/pessimistic-query-optimization.pdf#page=6).** Splitting statistics into partitions and summing conservative estimates has precedent. With sample buckets, the same principle can strictly improve the local upper and lower bounds below. The paper's join-degree formulas do not imply the $6/5$ constant.
- **Calders and Goethals, [Non-Derivable Itemset Mining, Theorems 2.3 and 2.8](https://adrem.uantwerpen.be/bibrem/pubs/CALDERSDAMI06.pdf#page=5).** They give tight support bounds when the supports of all strict subsets of an itemset are known. Here the observed marginals are three *pairwise equalities* of prefix values. Their transitivity constrains the possible patterns, and the intersections of the equality events are themselves unknown. The general principle of counting feasible cells is established. The specific five-cell calculation below is direct.
- **Burdick et al., [MAFIA: A Performance Study of Mining Maximal Frequent Itemsets, §§4.2–4.3](https://ai.stanford.edu/~flannick/papers/mafia.pdf#page=2).** Vertical bitmaps, intersections and population counts give a direct implementation baseline for exact sample support. The transaction dimension becomes the sample dimension.
- **Gupta and Roughgarden, [A PAC Approach to Application-Specific Algorithm Selection, Theorem 3.2, Definition 3.3 and Corollary 3.4](https://theory.stanford.edu/~tim/papers/features.pdf#page=6).** Choosing a low empirical cost algorithm from a family is standard empirical risk minimization. The distinction here is the efficient evaluation of this family. A statement about independent future samples requires a sampling model and concentration analysis. A guarantee on the supplied columns alone does not imply it.

## Which connections still need checking?

**Support geometry.** There are five possible event types at a retained gate. Given $N$ observations, write $l=U_L$, $r=U_R$, $c=C$ and let $z$ be the cancellation count. The cell sizes are forced.

|Both zero|Left only|Right only|Both active, cancel|Both active, survive|
|---:|---:|---:|---:|---:|
|$N-c-z$|$c-r+z$|$c-l+z$|$z$|$l+r-c-2z$|

Nonnegativity gives exactly

$$
 \max(0,l-c,r-c)\le z\le
 \min(l,r,\lfloor(l+r-c)/2\rfloor,N-c).
$$

Every integer in this interval is attainable **at one abstract gate** by repeating the corresponding number of pairs $(0,0),(1,0),(0,1),(1,-1),(1,1)$. This can even be one coefficient row $(1,1)$ with varying samples. It does not follow that the extrema at all splits can be attained simultaneously by one matrix and one sample set. The examples below address the global ambiguity separately.

The four possible local prices $0,1,3,3$ give the pointwise bound $W\le(9U-3C)/5\le6W/5$ by direct substitution. Summing pointwise bounds and minimizing a surrogate is standard. The tighter bound replaces $z$ in $2U-C-z$ by its smallest feasible value. It is no larger than the linear surrogate and never below the true cost. Both give an empirical approximation ratio of at most $6/5$. This is a statement about costs before any sign-repair term.

**The pricing algorithm.** For a fixed representative and sample the prefixes $P_\ell,P_t,P_r$ encode the child's zero events as pairwise equalities. Cancellation means $P_\ell=P_r\ne P_t$. The distinctive implementation step is joining these prefix runs with forward and reverse representative thresholds and removing unary aliases. It is important to verify this join independently. Three-way equality of prefix values has to be checked within the same row and sample.

In the [index](../factorgrid/merge_train_index.go), if a prefix value occurs at $f$ structural sites in $b$ separated runs of lengths $f_1,\ldots,f_b$, its pair counter is $f(b-1)$ and the extra exact counter is $\sum_{u=1}^b f_u\binom{u-1}{2}$. These counters measure run enumeration in the [sweep](../factorgrid/merge_train_sweep.go). They are distinct from the raw numbers of equal pairs and triples. One long constant run contributes neither charge. Many separated returns to a common prefix are the stress case. The budget also has to cover constructing the index and checking every split. The planner's check budget measures units of work. It does not measure CPU instructions or cache misses.

A useful oracle must compare every $(\ell,t,r)$ cell with direct signed restriction grouping, including runs at both ends, a zero strip spanning several structural sites, equal and opposite rows, the self-negative signed minimum, and a row whose only nonzero is on one side of a cut. A final tree can be correct even when errors in two split prices cancel.

## Two stress tests for the approximation guarantee

These constructions are independent deductions for the cost model above. They make two different claims. The first tests the implemented rule for choosing a tree. The second limits what can be inferred from *all* aggregate interval activity counts, even counts kept separately for each physical row. Both use zero static surcharge and exact integer arithmetic. Every finite example below fits ordinary signed 64-bit arithmetic at the tested sizes. Asymptotic tightness allows word size to grow.

### Five columns, one dense sample, and a strict loss for the upper-bound DP

The linear proxy already has a tight example in the [bound note](MERGE_TRAIN_BOUND.md). Its example can be resolved by the tighter per-split bounds. The following one shows that **TrainBounds itself also has worst-case factor $6/5$** under the stated objective. There is no tie in the choice of the root.

Let $k\ge8$, $I=k+1$, $J=k$, $M=IJ$. Use the all-ones sample. For each $i=k+4,\ldots,2k+4$ and $j=3,\ldots,k+2$, include three rows

$$
 (i,x-i,\ y,\ j,z-j),\qquad
 (x,y,z)\in\{(2,-1,0),(2,-2,1),(0,1,-1)\}.
$$

Write $X,Y,Z$ for the blocks of length $2,1,2$, whose sums are $x,y,z$. Every coefficient is nonzero. Any interval of length at least two contains a column of fixed nonzero sign, so signed sharing adds no extra identifications. The entire row determines $i,j$ and the triple.

At the root, the child sums for $X\mid YZ$ are $(2,-1),(2,-1),(0,0)$. For $XY\mid Z$ they are $(1,0),(0,1),(1,-1)$. In both cases $(N,U_L,U_R,C)=(3M,2M,2M,2M)$. The upper price and linear proxy are $6M$ in both cases. Actual prices are $6M$ and $5M$, respectively.

For the costs below the root, $X$ has two classes per $i$ and $Z$ has three per $j$. Each two-column class costs 3. To build $XY$, splitting after $X$ costs $6+7=13$ per $i$. The three classes at that join consume $3,3,1$ work units. The other split costs $9+9=18$ because the adjacent pair $(x-i,y)$ distinguishes all three labels and never sums to zero. Likewise $YZ$ costs $9+7=16$ per $j$ compared with 18 using $(y,j)$ first. In these subtrees the upper price equals the actual price. Hence

|Root split|Actual optimum at this root|Upper price at this root|
|---|---:|---:|
|$X\mid YZ$|$6M+22k+6$|$6M+22k+6$|
|$XY\mid Z$|$5M+22k+13$|$6M+22k+13$|

The two remaining cuts already cost $9M$ at the root, since both inputs are nonzero on every row. Thus the bound optimizer chooses the first row and the true optimizer chooses the second. Their ratio tends to $6/5$. The linear proxy also chooses the first row. In fifths of a unit, the best costs for $X,Z,XY,YZ$ are respectively $33,48,72,87$ per corresponding index. The alternative three-column splits cost 93 each. The proxy totals at these two root cuts are $6M+(120k+33)/5$ and $6M+(120k+72)/5$.

For $k=8$ there are 216 rows. Enumerating all 14 ordered trees gives 549 at the true optimum and 614 at the upper-price optimum. Re-evaluating an optimal lower-price witness alone does not rescue this family. Both local root lower prices are $5M$, and the cheaper children again favor $X\mid YZ$. The post-selection test that reports the actual price remains useful and correctly exposes the unresolved gap.

### Seven columns, three dense samples, and an information limit

Consider an algorithm which sees $A$, the sample count, and, for **every** physical row $i$ and interval $[l,r)$, the number of samples on which its partial sum is nonzero. Equivalently it receives all pairwise Hamming distances between the vectors of prefix sums, one vector per boundary in a row. This includes enough information to reconstruct all aggregated left, right and parent activity counts for every split. It does not include identities of the active samples, the numerical samples, or exact evaluations of extra candidate trees.

For $k\ge15$, use the same $I,J,M$ as above, now $i=k+1,\ldots,2k+1$, $j=1,\ldots,k$. Use one row per $(i,j)$,

$$
 (i,i+1,i+2,\ 1,\ j,j+1,j+2).
$$

Define $q(D,v)=(D,-2D-v,D+v)$. The first training set contains the three columns $(q(100,x),y,q(10,z))^\top$ for the same three triples as above. The second interchanges $x,z$ in each column. The three block sums have the required values since $(u,u+1,u+2)\cdot q(D,v)=v$.

For $|v|\le2$, any nonempty proper contiguous part of that three-term dot product has magnitude between $u(D-2)$ and $(u+2)(2D+2)$. This follows by inspecting its three singletons and its two adjacent pairs. A partial $X$ dominates even a partial $Z$ and the middle term because $98(k+1)>22(k+2)+2$. A partial $Z$ alone dominates any complete $X$ and the middle term because $8>4$. Every interval that cuts a block is therefore active on all three samples. Of the remaining intervals, $Y$ is active three times, and $X,Z,XY,YZ,XYZ$ are each active twice on **both** training sets. All original inputs are dense. Even knowing every per-row interval count and every input zero pattern fails to distinguish the two instances.

The split after $X$ costs $6M$ on the first set and $5M$ on the second at the root. The split after $XY$ has the opposite prices. Every other split costs $9M$ at the root. Below these two candidate roots the exact prices are $18I+25J$ and $25I+18J$. Each three-column block uses two joins with both inputs active in three samples. Appending $Y$ costs 7 more per class, whereas cutting a three-column block inside a four-column subtree costs $3\cdot9=27$ in total. Thus the first optimum is $5M+43k+25$, the second $5M+43k+18$.

Any deterministic rule observing just the specified data returns the same tree for both sets. Its worse ratio is at least $6M/(5M+43k+25)$, approaching $6/5$. For a randomized rule operating under the same restriction, the average root price over equally likely training sets is at least $11M/2$, giving a worst-instance expected ratio of at least $11/10-o(1)$. This last argument gives a lower bound only. It does not establish an optimal randomized strategy.

An exact check of the root split after $X$, masks retaining the sample identity, or a split score that joins the three boundary values can distinguish these instances. The result imposes **no** general lower bound on algorithms spending the time budget of a pair-based sweep. The available information matters.

For $k=15$, direct enumeration of the 132 trees gives optimal prices 1,870 and 1,863 and the same aggregate upper-price optimum of 2,103 on both. On the first set the selected tree actually costs 2,103. On the second it costs 1,863. An independent JavaScript enumeration checked interval activities and these formulas on both sets up to $k=64$ at selected sizes. For the five-column family it also checked the two optimal prices up to $k=125$ at selected sizes. To reproduce the tests, recursively split at every internal boundary, take the Cartesian product of the left and right tree lists and score every result. At each split form a set of restricted coefficient tuples, choosing one sign by the first nonzero entry. For each distinct tuple, accumulate $U_L,U_R,C,D_2$ over the samples before taking the split bounds. Do not take the bounds separately per class. These checks used explicit restricted rows and signed classes, with no Go planner or timing measurements.

## What more can an interval summary retain?

The following refinements concern the observations available to a planner. They give no computational lower bound for a program that can read the samples again. In particular, retaining the identities of all live lanes for each child allows a direct intersection count.

### Even a full distribution of each interval output can lose $6/5$

Keep the seven-column dimensions and index ranges above. Use the following row and sample vectors, with $x=(2,1,0)$ and $z=(0,2,1)$ indexed by $h=0,1,2$.

$$
 A_{ij,:}=(i,1,i+1,\ 1,\ j,1,j+1),\qquad
 b_h=(100,100+x_h,-100,\ -1,\ 10,10+z_h,-10)^\top .
$$

The other sample set swaps $x,z$. The three block sums are $(2,-1,0),(1,-1,2),(0,-1,1)$. The two root choices still switch between prices 6 and 5 per row, the middle block is always nonzero, and the other intervals have exactly the activities used in the preceding seven-column proof. Indeed the proper nonempty pieces of the first and last blocks cannot vanish. An interval crossing from a proper suffix of the first block to the last block has a negative contribution of magnitude at least $100i-2$, exceeding the rest. A proper prefix of the last block has magnitude at least $10j$. Consequently all optimal and upper prices in that proof are unchanged.

For any set of coordinates $S$, even a noncontiguous one, consider **the multiset of complete output vectors**

$$
 \left\{A_{:,S}(b_h)_S\ :\ h=0,1,2\right\}
$$

with multiplicities but no lane identifiers across different $S$. Every such multiset is identical in the two instances. All coordinates other than the two variable coordinates are constant. Both variable coordinates multiply the all-ones column of $A$. A projection selecting one sees a permutation of the same three offsets, and a projection selecting both sees the same sum $x_h+z_h$ in each lane. This also proves equality for any features computed separately from these multisets. Moreover the two training matrices $B$ have the same $BB^\top$. The two offset vectors have equal first and second moments, their mutual product sum is unchanged, and all other entries are constants. Thus even every cross second moment of the linear partial sums is available without separating the instances.

This is a limit on *unlinked distributions*. A joint distribution of left and right activity for a particular split already provides $D_2$. Equal first and second moments of the numerical values do not determine that joint activity.

### Keeping both marginal views still loses the lane-to-class relation

Here is a different enlargement to eleven columns. It simultaneously retains the full numerical histogram for each individual row and interval, and separately retains, for each named sample and split, all three activity counts over physical rows and over distinct signed parent classes. In both counts drop structural aliases. This claim does not require retaining the whole-vector distributions of the preceding example.

Keep $i,j,I,J,M$ as in the seven-column construction. Add a row label $h\in\{0,1,2\}$. Let $e_h$ be its length-three coordinate vector. The rows and three samples, with subscripts taken modulo 3, are

$$
 \begin{aligned}
 A_{ijh,:}&=(i,e_h,i+1,\ 1,\ j,e_h,j+1),\\
 b_t&=(100,100+x_t,100+x_{t+1},100+x_{t+2},-100,\\
 &\qquad -1,\ 10,10+z_t,10+z_{t+1},10+z_{t+2},-10)^\top .
 \end{aligned}
$$

Again swap $x,z$ for the second instance. Each row uses only the offsets $x_{t+h},z_{t+h}$. This proves equality of all its interval sum histograms by the previous argument. After removing the row's zero coefficients, the effective blocks have sizes $3,1,3$. A partial block can contribute an empty sequence, whose activity is fixed by the coefficients. A proper nonempty piece of the effective block is nonzero, and any interval consisting of that piece and neighboring blocks stays nonzero by the magnitude estimates above. Only unions of whole blocks can have varying activity.

For the second view, if a retained child's or parent's activity varies, that interval contains a complete first or last block. Its parent restriction therefore identifies $h$ and the corresponding index $i$ or $j$. If it reaches into the opposite block it includes that block's endpoint, identifying the other index as well. There are equally many retained parent classes for every $h$. The structural binary test cannot filter one of those labels out, since each full block has a nonzero endpoint on either side of every internal cut, and its neighboring middle coordinate is nonzero. Thus at any fixed sample the three labels cycle through all three offsets with equal multiplicities. The same holds with physical multiplicities. All marginal counts agree even though the number of simultaneous child activations changes.

For completeness, the exact prices for $k\ge15$ are as follows.

|Root cut|First sample set|Swapped sample set|
|---|---:|---:|
|$X\mid YZ$ after 5 coordinates|$18M+117k+54$|$15M+117k+54$|
|$XY\mid Z$ after 6 coordinates|$15M+117k+63$|$18M+117k+63$|

The entries are minimized over the two subtrees. Each candidate root has three times the corresponding seven-column root price since every $(i,j)$ now has three distinct labels, each seeing all three sample types. Every other cut costs $27M$ at the root alone. To check the child terms, fix an $i$. Within $X$ each $h$ requires two binary gates after unary contraction. Each gate includes its selector and an endpoint, so it identifies $i,h$. Each costs 9 over the three samples. This gives 54 per $i$, and the same argument gives 54 per $j$ on $Z$.

For $XY$ a cut between the blocks costs $54+3\cdot7=75$ per $i$. A cut inside $X$ leaves three binary gates for each $h$, with both children active on all three samples. Only the gate joining the right endpoint of $X$ to $Y$ can omit the selector, and it can be shared among the three labels. Every other binary gate identifies $h$ and $i$. At least seven gates remain. Attain seven by grouping the three selector positions, joining the group to the left endpoint, and joining the right endpoint separately to $Y$ before the final merge. This costs $7\cdot9=63$ per $i$. Reversing the argument gives 63 per $j$ for $YZ$. Hence the children cost $54I+63J$ or $63I+54J$. The outer cuts are excluded by $27M>18M+117k+63$ for the stated $k$. The same deterministic $6/5$ and randomized $11/10$ asymptotic lower bounds now apply to these two views together.

With $k=15$, all 16,796 ordered trees on eleven leaves give optima 5,418 and 5,409. Both upper-price searches choose the cut after five coordinates, at upper price 6,129. The true prices of those choices are 6,129 and 5,409.

### Exact recovery from pairs of samples

There is a sharp threshold for a *fixed common partition* of the sample indices. For each interval class and each bucket retain its number of nonzero observations. A parent restriction determines its two child restrictions up to sign. Transfer the bucket counts from those child classes without merging different parent classes. For a bucket with at most two observations, let $l,r,c$ denote the three counts. Then exactly

$$
 D_2=\min(l,r)-[l=r=1\ \land\ c=2].
$$

If either side is empty, or one side fills the two slots, the overlap is known. If both have one observation, they occupy different slots precisely when the result is nonzero twice. Even cancellation of a shared observation cannot imitate the two distinct slots. A final singleton bucket needs no special treatment. Summing these exact overlap counts gives the true price for every split. This observation is compatible with wraparound arithmetic and with sign sharing.

Thus one ternary count per sample pair per interval class suffices. Five counts pack in one byte since $3^5=243$. That uses eight bits for ten samples in full groups, before alignment, indexing and any other metadata. The three counts for a gate can be decoded with a 27-entry table. If classes have already been indexed, this gives another exact baseline for the direct bitmap approach. The decoding work may outweigh the space saving.

Conversely, if any one bucket of the fixed partition has room for three observations, put the three hard seven-column samples in that bucket and use zero columns everywhere else. This preserves all bucket summaries, even the separate output histograms within every bucket. The added columns contribute zero dynamic cost. Hence this restricted observation model cannot guarantee a factor strictly below $6/5$ in the worst case. The partition must be common to all classes, fixed independently of the data, and the planner must have no extra access to the samples. Overlapping buckets or data-dependent partitions can encode further information. A one-sample bucket summed over many classes also falls outside the exact rule, as the five-column example demonstrates.

### One additional joint bit can improve the ratio

There is also a quantitative way to state what a more informative split statistic must provide. Let $[L,H]$ be the feasible interval of cancellation counts and let $[a,b]=[2U-C-H,2U-C-L]$ be the corresponding price interval without static cost. The two extremal tables are feasible at an abstract gate. The same linear surrogate applies to both, so $b\le 6a/5$. If $a=0$ the price is known. Otherwise put $s=\lfloor\sqrt{ab}\rfloor$ and ask for the single bit

$$
 [Z\ge 2U-C-s].
$$

If true, the price is at most $s$ and one can charge $s$. If false, the price is at least $s+1$ and one can charge $b$. In either case the conservative price is within $\sqrt{b/a}\le\sqrt{6/5}$ of the true price. This follows from $s/a\le\sqrt{b/a}$ and $b/(s+1)<\sqrt{b/a}$. Summation and interval DP preserve the guarantee, including a nonnegative static surcharge applied to both prices. Recursing for $q$ bits gives a factor at most $(6/5)^{1/2^q}$. An implementation needs an overflow-safe integer geometric mean.

The bit requires joint information. Computing it may require as much work as counting the cancellations exactly. The result identifies a sufficient statistic and a stopping rule for a partially refined split. It supplies no worst-case time improvement for the current sweep.

### Reproduce the checks

The [independent tests](../tools/mergecheck/trainbound/sharp_test.go) call the exhaustive enumerator in the same package. They check the selected root cuts, true and upper prices, per-row and per-sample views, paired counts, and the one-bit certificate. They use no planner implementation. Run from the repository root.

~~~sh
go test -count=1 -run '^TestSharp' ./tools/mergecheck/trainbound
~~~

## Baselines to implement or retain

1. **Hold the plan family fixed.** Include a balanced tree, both orders of a left or right fold, the optimal static shared tree, and the best tree for operand transfers $U$ alone. The last control is especially cheap to justify. Since $U\le W\le3U/2$, minimizing $U$ already gives a $3/2$ guarantee for $W$. Compare all with and without signed sharing.
2. **Separate structural sparsity from cancellation.** For each sample replace the nonzero indicator of a partial sum by the OR of the nonzero indicators of its individual coefficient products. Apply the same ordered DP with the same sharing. This gives the exact price if nonzero terms cannot cancel. For signed inputs it bounds activity above. Use products after the chosen arithmetic semantics, since nonzero factors can have a zero product in wrapping arithmetic.
3. **Use an exact bitset control.** For every distinct restricted coefficient class $g$, store a bitmap $M_g$ of samples whose sum is nonzero. Obtain the bitmap from row prefixes for one representative. Negating the whole class preserves it. For each binary parent, find its two child classes and charge

$$
 \operatorname{popcount}(M_L)+\operatorname{popcount}(M_R)
 +\operatorname{popcount}(M_L\cap M_R).
$$

   Precompute the first two counts once per class. With $H$ interval classes, word size $w$ and $B_{\ell,t,r}$ binary classes per split, direct bitmap construction after prefix and representative indexing uses $O(pH)$ tests and $O(H\lceil p/w\rceil)$ words. Intersection pricing uses $O(\lceil p/w\rceil\sum_{\ell,t,r} B_{\ell,t,r})$ word operations, plus the cost of enumerating the classes and identifying their children. This method avoids explicit enumeration of equal prefix triples. It is an important exact reference when $p$ fits in one or a few words and prefixes return often. The method may lose on memory when the class table is large.
4. **Tighten the summaries in stages.** Partition the samples into a small number of fixed buckets. Compute each bucket's $L,H$ for the cancellation count, then sum the lower and upper prices *before* choosing a common split. A sum of maxima is at least the maximum of the sums, and a sum of minima is at most the minimum of the sums. Floors in $H$ preserve the inequality. The new interval of prices is nested inside the old one. For $b$ buckets evaluated separately this can cost $O(bd^3)$ work in the DP scan. A single sample per bucket still aggregates over classes, so it cannot resolve the five-column example. The seven-column family is resolved by separating its three samples, since the activities within each root split agree across rows for a fixed sample. Charge the static cost only once.
5. **Refine decisions before refining everything.** Keep both bound-optimal witnesses, the static optimum and a small set of alternate root cuts, then replay each complete plan exactly. The two stress tests show why merely evaluating the lower- and upper-price minimizers may return the same suboptimal root. For stronger certification, compute lower costs inside and outside each interval. With the best feasible price $P$, an outside lower bound plus the two child lower costs and the local lower price exceeding $P$ rules out that split. Use exact intersection counts on the remaining ambiguous splits, then rerun the DP. A strict inequality preserves ties. This is a proposed comparison and does not guarantee a subcubic worst case.
6. **Measure generalization and time separately.** Compare planning time and memory, training objective, exact replay on independent columns, elapsed execution time and total time including training. Vary the number of times the fixed plan is reused. Include dense samples with planted cancellations, equal support with perturbed signs, long constant runs and alternating returns, as well as unstructured controls. On the same core, interleave the plans in paired randomized order. Measure timer overhead and separately report time to initialize or clear scratch storage. The objective excludes fixed output writes, which may dominate total time.

The most relevant claim to test experimentally is whether the run-based sweep beats direct bitsets and selective exact refinement **at equal plan quality**, and how often its objective predicts performance on unseen columns. The structural and numerical comparisons above distinguish this from an improvement in sparse layout alone.
