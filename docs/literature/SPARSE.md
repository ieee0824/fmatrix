# 疎行列積の走査順と、混合差分に使える作業領域の節約

[一般の残差積](../GENERAL.md) · [読み書きの費用](../TREE_COST.md) · [混合差分](../CORNER.md) · [区間を使う走査](../SPANS.md) · [QEMU の比較条件](../../experiments/2026-12-23-qemu.md)

## 何を一緒に処理できるか

同じ座標を使う項を一度に処理するとき、**何を共有できるかは圧縮の仕方で変わる**。ここでは左辺の差分を $E$、右辺の差分を $F$ とし、形はそれぞれ $m\times k$、$k\times n$ とする。添字は 0 始まり。$\operatorname{nnz}$ は非ゼロの個数を表す。

- 行や列を別の行や列から予測する [木の差分](../GENERAL.md) では、復元前の積は $EF$ になる。内積位置 $t$ の寄与は $E_{:,t}F_{t,:}$ という外積で、通常の疎行列同士の積（SpGEMM）と同じく、非ゼロ同士を掛ける回数は $\sum_t\operatorname{nnz}(E_{:,t})\operatorname{nnz}(F_{t,:})$。両方に現れる位置だけを訪問できる。
- 行列の縦横両方に差分を取る [混合差分](../CORNER.md) では、復元前の積は $Z=EHF$、$H_{uv}=k-\max(u,v)$ になる。例えば $k=5,u=1,v=3$ なら、位置が違っていても係数は 2 ある。左右の位置の共通部分に絞ると寄与を落とす。一方、$F$ の同じ行 $v$ にある項はすべて、出力行 $i$ ごとに同じ $y_i(v)=(EH)_{iv}$ を使う。

両者とも密な $m\times n$ の結果を必要とする場合、最終的に $mn$ 要素を渡す。出力に非ゼロだけを保存する論文の計算量や速度比を転用するには、この差が大きい。

## 調査経路と根拠

節・図の番号はリンク先の本文に合わせた。各項目の後半は fmatrix での使い方を示す。以下の論文は、このリポジトリの $EHF$ の速度を測ったものではない。

### SpGEMM の総説から、格納方法と計算の分離へ

出発点は Gao らの [A Systematic Survey of General Sparse Matrix-Matrix Multiplication](https://doi.org/10.1145/3571157)（2023）。[§2.1.3](https://arxiv.org/pdf/2002.11273#page=3) の格納形式、[§4.2](https://arxiv.org/pdf/2002.11273#page=9) の出力サイズ予測、[§4.4 と §5.1](https://arxiv.org/pdf/2002.11273#page=15) の部分和の管理と CPU 実装から、引用 [61]、[18]、[46]、[86] に進んだ。

1. **行ごとの部分和を置く場所。** Gustavson（1978）の [Two Fast Algorithms for Sparse Matrices](https://doi.org/10.1145/355791.355796) の [著者所属機関の要旨](https://research.ibm.com/publications/two-fast-algorithms-for-sparse-matrices-multiplication-and-permuted-transposition) では、順序を強制せずに項を併合し、出力行の添字が未整列になる点を述べる。上の総説 §4.4.1 は、列で直接参照する値、使用済みの印、使った位置のリストを説明する。密な行を毎回左から読むなら、非ゼロ列を列挙するための印やリストは省ける。後述の累積和では、この値の配列を次の行にも残せる。
2. **空の行や列の索引を持たない。** Buluç・Gilbert（2008）の [On the Representation and Multiplication of Hypersparse Matrices](https://doi.org/10.1109/IPDPS.2008.4536313) の [§3、図 3–4](https://people.eecs.berkeley.edu/~aydin/hypersparse-ipdps08.pdf#page=3) は非空の列番号とその開始位置を分離する DCSC を示し、[§5.1](https://people.eecs.berkeley.edu/~aydin/hypersparse-ipdps08.pdf#page=4) は行版の DCSR と外積を説明する。$F$ には行版が使える。非空の行を昇順に読み切るだけなら、任意位置の検索用に原論文が設けた補助配列 AUX は要らない。§5.1 の位置の共通部分を求める手順は $EF$ に限る。
3. **位置を調べる処理と数値を掛ける処理。** Deveci・Trott・Rajamanickam（2018）の [Multi-threaded Sparse Matrix-Matrix Multiplication for Many-Core and GPU Architectures](https://arxiv.org/abs/1801.03065) は [§3.2・図 4](https://arxiv.org/pdf/1801.03065#page=11) で、右辺の列の有無を 32 列ずつビットに詰める。列が散っていれば付加情報が割に合わないため、圧縮後の仕事量を先に数える。[§4 の実験条件](https://arxiv.org/pdf/1801.03065#page=15) は位置の解析も含む場合と、その結果を再利用する場合を区別する。密な出力で同様に再利用できるのは位置、行境界、列番号の対応など。ビットの論理和で符号付きの積和や相殺後の非ゼロは求められない。
4. **非ゼロの重なりと一つの CPU コアでの対照。** Nagasaka ら（2019）の [Performance optimization, modeling and analysis of sparse matrix-matrix products](https://doi.org/10.1016/j.parco.2019.102545) は [§4.2.4](https://people.eecs.berkeley.edu/~aydin/spgemm_parco2019.pdf#page=6) でヒープ操作、ハッシュの衝突、出力整列の費用を分ける。[図 14・§6.1.5](https://people.eecs.berkeley.edu/~aydin/spgemm_parco2019.pdf#page=10) は単一スレッドの未整列出力で CSparse を対照にし、別の実験では積の仕事量を出力非ゼロ数で割った比と局所性を検討している。この比はファイルの圧縮率とは別の量。ここでも「同じ $y_i(v)$ を何回使うか」と「同じ列の部分和を何回更新するか」は分けて数えたい。

### その後の CPU 研究から、同じ項数で違う書き込み方へ

- Nagasaka らを引用 [36] とする Wolfson-Pou ら（2025）の [MAGNUS](https://doi.org/10.1145/3721145.3725773) に進んだ。[§3.2・アルゴリズム 3・図 2](https://arxiv.org/pdf/2501.07056#page=5) は、中間の積を出力列の範囲ごとに数え、累積和で置き場所を決め、並べ直してから小さい領域で加算する。[§4.1・図 4–5](https://arxiv.org/pdf/2501.07056#page=9) は 1 コアで部分和の作り方と各段階の時間・転送を比較する。$EHF$ の行走査では更新先が $F$ の列番号で決まるので、数値の積を作る前に $F$ だけを分ける余地がある。論文の AVX-512 での切り替え境界を ARM のしきい値には使わない。
- 非ゼロの偏りについて、Huang ら（2026）の技術報告 [Taming Multi-Dimensional Skew in Sparse Matrix Multiplication](https://arxiv.org/abs/2610.36822) の [§2.2](https://arxiv.org/pdf/2610.36822#page=4) まで広げた。計算量、出力の密度、データの局所性の偏りを別々に扱っている。単一コアではスレッド間の負荷配分を除外し、同じ項数でも列への集中や書き込み順だけが変わる入力を作る。[過去の測定](../CORNER_RESULTS.md) の spread・256 角では、個別に扱う項を 1,106,176 件から 982,201 件に減らす選択が、列方向の出力を伴い速度比 0.379 倍になった。項数だけで選ぶ規則の反例である。

### 疎行列と密行列の積、積分画像への横展開

- [以前の画素の実験](../PIXELS.md) で参照した Natesh ら（2023）の [Rosko](https://arxiv.org/abs/2307.03930) を、疎行列と密行列の積（SpMM）の観点から読み直した。[§4.1・アルゴリズム 1](https://arxiv.org/pdf/2307.03930#page=5) は、外積に使う非空の列をまとめ、各列の項数と出力先を分けて持つ。図 6 は 1 コアで詰め替え自体も比較する。$Z^\top=F^\top(EH)^\top$ と書くと、$F^\top$ の非空列は上記の $v$ に対応する。巨大な $EH$ を全て展開せず、必要な値だけ生成して同じ位置で使い回す発想につながる。
- 同じ CPU 向け SpMM から Wilkinson ら（2023）の [Register Tiling for Unstructured Sparsity in Neural Network Inference](https://doi.org/10.1145/3591302) に広げた。[本文 7、9–11 ページ](https://www.cs.toronto.edu/~mmehride/papers/Reg-Tiling.pdf#page=7) は出現頻度を使い、専用コードの大きさと余分な算術の費用を比較する。ここでは変化点が 0 個、1 個、それ以上の 3 通りをまず分ける。長さごとにコードを増やすなら、コード量と実行された命令の両方を記録する。ニューラルネットの重み分布は前提としない。
- 復元は 2 次元の累積和なので、Viola・Jones（2001）の [Rapid Object Detection using a Boosted Cascade of Simple Features](https://doi.org/10.1109/CVPR.2001.990517) の [§2.1、式 (1)–(2)](https://www.cs.utexas.edu/~grauman/courses/spring2007/395T/papers/viola_cvpr2001.pdf#page=2) にも対応する。積分画像の 2 方向の加算の順序を入れ替え、疎な更新を最初の方向に直接足せば、途中の密な行を書き出さずに済む。これを以下で具体化する。
