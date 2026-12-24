# 密区間を2本まで選ぶときの先例と適用条件

[2本の実験計画](../../experiments/2026-12-24-two-ranges.md) · [右表と係数の配置](../PANEL.md) · [1本と例外の探索](../ROWSPAN.md) · [疎行列積の走査順](SPARSE.md)

密ブロックと位置付きの残りを併用する先例は、CPU向けの疎行列・ベクトル積にある。区間を選ぶ探索には、整数列を複数の形式に分けて格納する研究が参考になる。今回の要点は、**密区間の手前・間・後ろにある例外をまとめ、4組ごとの反復と端数処理を一度だけ数える**こと。そのため、区間ごとに独立に算出した復号費を足すだけでは候補の順位が変わり得る。

## CPUで規則的な部分と残りをどう掛けるか

Vuduc・Moon の引用 [15] から[非重複ブロックの報告](https://escholarship.org/uc/item/2s3680h5)と同じ著者の詳しい論文へ進んだ。後続研究では Vuduc・Moon を引用する [Bramas・Kus の関連研究](https://arxiv.org/pdf/1801.01134#page=4)と Ahrens・Boman の §3.1 を確認した。さらに[1本の計画](../../experiments/2026-12-24-rowspan.md)で挙げた M-HDC の選択単位を調べた。積の対象は主に右がベクトルの SpMV である。

| 原著と該当箇所 | 何を記録し、どの単位で使うか | 選択の費用と今回への適用範囲 |
|---|---|---|
| Vuduc・Moon（2005）[Fast Sparse Matrix-Vector Multiplication by Exploiting Variable Block Structure、§§3.1–3.3、§4](https://bebop.cs.berkeley.edu/pubs/vuduc2005-ubcsr-split.pdf#page=5) | 行・列の非ゼロ位置の類似度で矩形を作り、0も補う。非重複に取り出した固定寸法の矩形は、ブロック行の開始行番号を加えた UBCSR で掛け、最後の残りは CSR で掛ける。 | 寸法を試す順で貪欲抽出の結果が変わる。しきい値・寸法・分割数を変えた測定の最良値には探索費が伴う。規則的な部分と残りを重複なく足す構造を採用できる。 |
| Pinar・Vassilevska（2005）[Finding Nonoverlapping Substructures of a Sparse Matrix、§§2.1–2.2、p.4](https://digital.library.unt.edu/ark%3A/67531/metadc876767/m1/4/) | 所定の寸法の全要素が非ゼロの矩形を左上の位置で表す。重なる候補を同時には選べない。格納語や積の復号器はこの問題の条件に含まれない。 | $1\times w$ の固定長なら各行で重ならない最大個数を貪欲に選べる。途中の0を許し、長さと費用が変わる場合にはこの保証を使えない。 |
| Bramas・Kus（2018）[Computing the sparse matrix vector product using block-based kernels without zero padding、図2・式(2)–(4)](https://arxiv.org/pdf/1801.01134#page=6)、[アルゴリズム1](https://arxiv.org/pdf/1801.01134#page=9) | ブロック行の境界、先頭列、内部の行別ビットマスク、非ゼロ値を持つ。列位置は自由で、マスクに従って値を SIMD レジスタへ展開する。 | [図5](https://arxiv.org/pdf/1801.01134#page=16)では別途測った性能とブロック当たりの平均非ゼロ数から逐次実行のカーネルを予測する。穴の多い範囲の格納量の対照にできる。ARMv6 では AVX-512 の展開命令に相当する処理を別に数える必要がある。 |
| Ahrens・Boman（2021年稿）[On Optimal Partitioning For Sparse Matrices In Variable Block Row Format、§3・§3.1 の引用 [9]](https://arxiv.org/pdf/2005.12414#page=3)、[§7・アルゴリズム7.1](https://arxiv.org/pdf/2005.12414#page=7) | 行・列の分割点、ブロック列番号、ブロック行ごとの索引と値の開始位置を持ち、非空の矩形を密に処理する。 | 列分割を固定して行分割を動的計画法で最適化する。行数 $m$、列数 $n$、非ゼロ数 $z$、費用モデルのランク $r$、最大行高 $u$ で $O(r(um+z)+n)$。一方向を固定する発想が使える。行ごとに異なる横の2区間と例外を選ぶには別の状態が要る。 |
| Fukaya ら（2021年稿）[Accelerating the SpMV kernel on standard CPUs by exploiting the partially diagonal structures、§4.3・図14–16](https://arxiv.org/pdf/2105.04937#page=9) | M-HDC は行を束ねた各ブロックで対角線の一部を選ぶ。境界ポインタ、対角のずれと0を含む値を持ち、残りを CSR に置く。 | ブロック内の対角ごとに非ゼロ数を数え、ブロックの行数で割ってしきい値判定する。行ごとに横に離れた2か所に値が集中しても、隣の行との対角方向の一致は保証されない。 |

## 整数列のどこに境界を置くか

[Partitioned Elias-Fano の引用 [21]](https://pages.di.unipi.it/rossano/assets/pdf/papers/SIGIR14.pdf#page=4) から VSEncoding へ遡った。後続の Pibiri・Venturini は[引用 [21] と [29]](https://arxiv.org/pdf/1804.10949#page=12) でこの2件を参照する。以下の $n$ は符号化する整数の個数。費用の単位はビットで、行列の積和命令を含まない。

| 原著と該当箇所 | 記述子と復元単位 | どこまで最小化できるか |
|---|---|---|
| Silvestri・Venturini（2010）[VSEncoding、§4.1・式(2)・図1](https://pages.di.unipi.it/rossano/assets/pdf/papers/CIKM10.pdf#page=5)、[§4.3](https://pages.di.unipi.it/rossano/assets/pdf/papers/CIKM10.pdf#page=6) | 各ブロックで最大値に合わせたビット幅と要素数を記す。高速な実装では同じビット幅の値を束ね、まとめて展開後、記述子順に戻す。 | 最後のブロックをどこから始めるかを比較する基本の動的計画法は最長 $h$ なら $O(nh)$。長さ上限を大きくすると比較が増える。論文の区間費用と、実装で語境界に揃えるための詰め物は区別する。 |
| Ottaviano・Venturini（2014）[Partitioned Elias-Fano Indexes、§§4.1–4.2](https://pages.di.unipi.it/rossano/assets/pdf/papers/SIGIR14.pdf#page=5) | 上位に最大値、個数、下位表の位置を記録。下位は局所的な Elias-Fano、在否ビット列、全位置が埋まる場合の記録省略を使い分ける。範囲を特定して部分列を参照できる。 | 区間ごとの固定費と本体の和を辺の重みにする。全境界対なら二次時間。候補の辺を絞り、固定した $0<\epsilon<1$ で線形時間・線形空間、最適費の $1+\epsilon$ 倍以内。位置が全て埋まっても、今回は符号付きの係数を保存する必要がある。 |
| Pibiri・Venturini（2020）[On Optimally Partitioning Variable-Byte Codes、§§2–2.1](https://arxiv.org/pdf/1804.10949#page=3)、[§3・式(1)・図4–6・定理1](https://arxiv.org/pdf/1804.10949#page=5) | 個数と最大値などに区間ごとの固定費を課す。各整数の費用が加算できる符号（VByte など）と在否ビット列の累積費用差を追い、切替位置を確定する。 | この2方式の条件で厳密解を $\Theta(n)$ 時間、出力以外 $O(1)$ 領域で得る。今回も累積差を使えるが、密区間の長さの制約、2本の上限、全例外を合わせた端数があるので、定理1だけから最適性は導けない。 |

したがって、密な部分の抽出、例外の別格納、固定費を含む区間分割、同形式をまとめた処理にはそれぞれ先例がある。この調査で比較するのは、それらを組み合わせたときに、同じ右表の4列を使う整数積で何を省けるかである。学術上の優先権や、他のCPUで得られた速度比の再現は主張しない。
