# 圧縮した行列積で、どの値を何回動かすか

[実験の設計](../../experiments/2026-12-23-qemu.md) · [混合差分の定義](../CORNER.md) · [既存のARMv6照合](../ARM_CHECK.md)

ここでいう通信量は、CPUが使う二つの記憶階層の間を行き来するデータ量を指す。圧縮した入力のバイト数、積の間に保持する状態の大きさ、プログラムが配列を読む回数、それがキャッシュミスになった回数はそれぞれ違う。単一コアの行列積について、どこまでが文献の結果で、どこからが今回の予測かを分ける。

## 今の実験から立てられる問い

- [混合差分の比較](../CORNER_RESULTS.md)にある `odd` の4,096角では、INT32入力2個が128 MiB、計画が1,081,936 B、全てのINT64出力が128 MiB。計画を小さくしても、出力を保存する費用は残る。
- 同じ記録の `spread` の256角では、個別に処理する項を1,106,176件から982,201件に減らした方式の速度比は0.379倍だった。列方向の処理で出力先が飛ぶことは分かる。キャッシュミスが何回増えたかはこの比較からは分からない。
- [FP32の行送り](../ROWS.md)では、16,384角の段差で入力、作業行、印、集計結果の配列が計987,128 B、プロセスの最大常駐メモリが7.67 MiBだった。[1スレッドの測定方法](../SINGLE.md)も含め、これらはApple M2での観察である。以下では整数の混合差分を対象に、作業行に戻ってくる頻度そのものを変えられるかを考える。

## 文献をたどった経路

### 通常の積の下限から、疎な積と出力の条件へ

1. Hong・Kung, [I/O Complexity: The Red-Blue Pebble Game](https://doi.org/10.1145/800076.802486)（STOC 1981、系6.2）は、計算の依存関係を固定し、容量 $M$ 語の高速記憶を使う通常の正方行列積に $\Omega(n^3/\sqrt M)$ の入出力を必要とする領域があることを示した。ここでの「語」はモデルの要素単位である。
2. この議論を引用する Ballard・Demmel・Holtz・Schwartz, [Minimizing Communication in Linear Algebra](https://arxiv.org/pdf/0905.2485#page=6)（§3.1、系4）は、明示的に格納した行列の積を扱う。疎行列では、通常の内積を求める際に実際に使うスカラー積の個数が式に入る。Pagh・Stöckel, [The Input/Output Complexity of Sparse Matrix Multiplication](https://arxiv.org/pdf/1403.3551#page=1)（2014、要旨と§1）は、さらに両入力と積の非ゼロ数を区別し、半環の演算に制限した場合の下界を議論している。混合差分の非ゼロ数から元の密な積の非ゼロ数は決まらない。
3. Smith・Lowery・Langou・van de Geijn, [A Tight I/O Lower Bound for Matrix Multiplication](https://arxiv.org/pdf/1702.02017#page=6)（arXiv v2、定義2.1、定理3.7、系3.8）は、$A_{it}B_{tj}$ を明示して再計算を行わないモデルで、$C\gets C+AB$ の**読み込み**を $2mnk/\sqrt M-2M$ 語以上、$C\gets AB$ なら $2mnk/\sqrt M-mn-2M$ 語以上とした。値が負になるサイズではこの式から有用な下限は出ない。

混合差分では、同じ値が繰り返し効く範囲を長さにまとめる。各 $A_{it}B_{tj}$ を作るという仮定が外れる。従って、上の式に問い合わせ件数を代入して圧縮法の下限を得ることはできない。別途言えるのは、全 $mn$ 個の値を固定幅で外部に書き出す契約なら $mn$ 語を出力することだ。最終的に行ごとの集計だけ返す契約では、この出力量も変わる。

### 理想キャッシュから、ブロックを小さくしても効かない例へ

- Frigo・Leiserson・Prokop・Ramachandran, [Cache-Oblivious Algorithms](https://cs.uwaterloo.ca/~imunro/cs840/frigo.pdf#page=5)（[論文誌版](https://doi.org/10.1145/2071379.2071383)、§1、定理2.1）は Hong・Kung と比較しながら長方形の再帰積を解析する。容量 $M$ 語、ライン幅 $B$ 語で $M=\Omega(B^2)$、全連想かつ最適置換というモデルでは、ミス数は $\Theta(m+k+n+(mk+kn+mn)/B+mkn/(B\sqrt M))$。1回のミスで複数語を運ぶので、語数とミス数の単位を混ぜない。
- Smith らの下限との比較に登場する Goto・van de Geijn, [Anatomy of High-Performance Matrix Multiplication](https://www.cs.utexas.edu/~pingali/CS378/2011sp/papers/gotoPaper.pdf#page=8)（[2008](https://doi.org/10.1145/1356052.1356053)、§4.2.1–2）は、連続に詰めたパネルをL2から読み出す設計と、アドレス変換用のTLBが一度にカバーできる範囲を検討している。内側で何度も触る部分だけを取り出し、計画全体がL1に入ることを採用条件にしない。
- この仮定を検討する対照として、Lam・Rothberg・Wolf, [The Cache Performance and Optimizations of Blocked Algorithms](https://doi.org/10.1145/106972.106981)（ASPLOS 1991、[要旨](https://suif.stanford.edu/papers/lam-asplos91.pdf#page=1)）はアクセス間隔とブロック寸法に伴う競合を報告した。Nishtala ら, [When cache blocking of sparse matrix vector multiply works and why](https://doi.org/10.1007/s00200-007-0038-9)（2007、要旨と[先行技術報告](https://www2.eecs.berkeley.edu/Pubs/TechRpts/2004/5535.html)）は、ベクトルの大きさ、非ゼロの密度・分布で効果が変わることを示した。既に近い位置を読む帯行列は、ブロック化のよい負の対照になる。

### 圧縮表を直接使う実装から、辞書に残す値へ

Elgohary ら, [Compressed Linear Algebra for Large-Scale Machine Learning](https://www.vldb.org/pvldb/vol9/p960-elgohary.pdf#page=5)（[2016](https://doi.org/10.14778/2994509.2994515)、§3.3、アルゴリズム1、図6）は、同じ値の組に対し先に内積を計算し、出現位置を使って出力に加える。辞書項目ごとに出力全体を何度も横切るのを避けるため、出力の範囲を区切って走査する。論文で想定するキャッシュはL3であり、区切り幅はそのまま移植できない。

この論文を文献[25]に挙げる Baunsgaard・Boehm, [AWARE: Workload-aware, Redundancy-exploiting Linear Algebra](https://mboehm7.github.io/resources/sigmod2023a.pdf#page=9)（[2023](https://doi.org/10.1145/3588682)、§3.2、§4.2、図3）は、列のグループ化に計算量と保持量を考慮し、行列積では辞書に対応する小さな中間表を使う。これらの先行例を手掛かりに、以下では**値が異なる列でも、内積位置が同じなら共有できる量**を探す。辞書での事前集計自体に新規性は主張しない。
