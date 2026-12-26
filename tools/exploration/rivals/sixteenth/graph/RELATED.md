# 差分グラフの距離と、辺数の最小化で使う既知結果

元のグラフを G、頂点数を n とする。位置の重複を禁じた r 個の同種トークンの配置を頂点にし、1個を空いている隣接点へ動かせば隣接とするグラフが F_r(G) である。以下のページはリンク先の PDF で数えた。r≤n/2 と置けるのは、埋まった点と空き点を入れ替えれば F_r(G) と F_{n−r}(G) が同型になるためである。

## 何を固定しているか

|量|最適化と固定対象|
|---|---|
|距離 d(R,T)|G、初期集合 R、目標集合 T を固定した最短手数|
|離心率 D(G,R)|G と R を固定し、全 T について d(R,T) を最大化|
|半径|G を固定し、全 R について D(G,R) を最小化|
|直径|G を固定し、全 R について D(G,R) を最大化|
|今回の辺数|n と r と離心率の上限を指定し、G および R を選んで G の辺数を最小化|

途中も終点も全 r 点集合を許す。たとえば n=22、r=3 で全目標を4手以内とするには [TWO_STEPS.md](TWO_STEPS.md) により35辺を要する。実装で必要な一部の三つ組だけを目標にする場合に、この35辺は下限として使えない。

## 既知の距離公式とアルゴリズム

* Ruy Fabila-Monroy ほか、[Token Graphs §2–3、pp.3–5](https://arxiv.org/pdf/0910.4774#page=3)。補集合による同型と、埋まった中間点がある道を使っても、道の長さの回数で両端だけを交換できることを扱う。[定理1](https://arxiv.org/pdf/0910.4774#page=4) は連結な G の直径を δ として r(δ−r+1)≤diam F_r(G)≤rδ を与える。
* Katsuhisa Yamanaka ほか、[Swapping Colored Tokens on Graphs §4.2、補題5・定理6、pp.8–9](https://arxiv.org/pdf/1803.06816#page=8)。2色のトークンを占有と空きに対応させる。初期と目標の点の間で G の最短距離を費用にした最小重み完全マッチングの費用が d(R,T) に一致し、最短の交換列も O(n³) で構成できる。[§4.3、補題7・定理8、pp.10–11](https://arxiv.org/pdf/1803.06816#page=10) は木の辺を切った片側における占有数の差の絶対値を辺ごとに足す公式と、値の線形時間計算を与える。
* Ruy Fabila-Monroy、Sergio Gerardo Gómez-Galicia、Pablo Pérez-Lantero、Ana Trujillo-Negrete、[Algorithmic Distance Problems in Token Graphs 補題1.1、p.3](https://arxiv.org/pdf/2612.12351#page=3) と [命題4.1、pp.7–8](https://arxiv.org/pdf/2612.12351#page=7) でも、対応による公式と木の辺ごとの公式を確認できる。[定理4.2、p.9](https://arxiv.org/pdf/2612.12351#page=9) は木で R を固定した最遠点を時間 O(nr²)、空間 O(nr) で求める。[定理4.4、p.11](https://arxiv.org/pdf/2612.12351#page=11) は木の直径を時間 O(nr⁴)、空間 O(nr²) で求める。
* 同論文の [補題4.3、pp.9–10](https://arxiv.org/pdf/2612.12351#page=9) は直径を実現する互いに交わらない配置が存在することを示す。R を指定した後で T を R と交わらない集合に制限することはできない。[THRESHOLD.md 第2節](THRESHOLD.md) に、木でこの制限が下界を実際に崩す例を置いた。
* Emmanuel Acosta Troncoso、César Hernández-Cruz、Ana Trujillo-Negrete、[Token graphs of stars 補題3.5・系3.6、p.9](https://arxiv.org/pdf/2611.11191#page=9)。論文の S_t は葉が t 枚なので、ここでの n 点の星は S_{n−1} と読む。F_r(S_{n−1}) の半径は 2r−1、直径は min(2r,n−1)。n≥2r+1 で半径を達成する初期集合は星の中心を含むもの、n=2r では全ての初期集合である。

## 今回使った追加の議論

固定した木に対する既知の公式から出発し、[THRESHOLD.md](THRESHOLD.md) では全ての木と初期集合にわたる下界を帰納法で示した。[TWO_STEPS.md](TWO_STEPS.md) では G も選べる問題で、根を1点残す目標を用いて必要な2手の経路を数え、辺数と等号構造を調べた。既知結果との関係はここに挙げた範囲での比較であり、初出の断定はしない。
