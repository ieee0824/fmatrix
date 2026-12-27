# 2 行分の符号係数を重ねて読む方式の先行調査

2026-12-27 JST。対象は `tools/exploration/rivals/sixth/table/README.md` 第 1～5 節、第 8 節と `check.py` の `nested_windows`。文献のページは、断りがなければリンクした PDF のページで示す。

**結論**　二進の任意の n 次 de Bruijn 語を接頭辞に固定し、任意の k≥n+2 次へ延長できることは、既存の二つの結果から直ちに従う。今回の 2→4、3→6、4→8 はすべてそこに含まれる。重なる窓を表の復号に使う例、NEON の定数マスクをずらして読む例、低ビット行列積の表を符号対称性で半減する例もそれぞれある。今回の符号係数の使い方まで一致する実装・論文は、今回確認した一次資料の範囲では見つからなかった。

## 1. 接頭辞を保つ拡張

### Verónica Becher, Pablo Ariel Heiber, 2011

[On extending de Bruijn sequences、原論文 p.930 の定義と Theorem 1](https://staff.dc.uba.ar/becher/papers/edb.pdf#page=1)、[pp.931–932 の Lemma 5 と証明](https://staff.dc.uba.ar/becher/papers/edb.pdf#page=2)。Information Processing Letters 111, 930–932。[出版情報](https://doi.org/10.1016/j.ipl.2011.06.013)。

著者の二進 n 次語は長さ 2^n+n−1 の線形語であり、長さ n の全窓が各 1 回ずつ現れる。二進で次数を 2 増やす拡張が Theorem 1 にある。今回の小さい巡回列の後ろに先頭 n−1 記号を足したものが、この線形語に一致する。この定理の反復で偶数差をすべて扱える。

### Lior Fishman, Keith Merrill, David Simmons, 2016 年公開、2018 年刊

[Uniformly de Bruijn Sequences and Symbolic Diophantine Approximation on Fractals、公刊版の著者所属機関収録 PDF p.13、本文 p.12、§4 Proposition 4.5](https://eprints.whiterose.ac.uk/id/eprint/126995/8/10.1007_2Fs00026_018_0384_2.pdf#page=13)。[プレプリント p.9、同じ命題](https://arxiv.org/pdf/1605.07953#page=9)、[p.10、Corollary 4.7 の証明冒頭](https://arxiv.org/pdf/1605.07953#page=10)。Annals of Combinatorics, 271–293。[出版情報](https://doi.org/10.1007/s00026-018-0384-2)。

命題の記号では k は文字種数。二進の k=2 で、任意の (n−2) 次語を延長する (n+1) 次語の個数に正の下限を与えている。すなわち任意の二進 de Bruijn 語から次数を 3 増やせる。証明は最初の語を保って末尾を補い、残るグラフのオイラー路を数える。Corollary 4.7 の証明でも二進の増分を 3 と明記している。

### 二つの結果から得られる範囲

以下の k は目標次数とする。d=k−n≥2 が偶数なら +2 を d/2 回、奇数なら +3 を一度と +2 を (d−3)/2 回行う。いずれも指定した線形語が接頭辞に残る。この形で「任意の k≥n+2」と一括して述べた独立の定理番号は確認できなかったが、上の 2 件で存在は保証される。次数を 1 増やす場合の議論は必要ない。

| 1 行の符号数 s | 2 行の符号数 2s | 適用 |
|---|---|---|
| 2 | 4 | Becher–Heiber を 1 回 |
| 3 | 6 | Fishman–Merrill–Simmons を 1 回 |
| 4 | 8 | Becher–Heiber を 2 回 |

先頭 2^s 個の開始位置に s 次の全符号が揃うので単独末尾の索引を s ビットに収められる。今回の 3 辺の迂回による証明は、必要な接頭辞を固定し、対象の大きさで直接列を作る説明として残せる。この証明手順そのものの先取性は未確認である。

## 2. 重なる窓と表の復号

### Saska Dönges, Simon J. Puglisi, SEA 2025

[Succinct Rank Dictionaries Revisited、§3、本文 pp.15:5–15:7、特に p.15:6「Weighted de Bruijn sequences」と図 1–2](https://drops.dagstuhl.de/storage/00lipics/lipics-vol338-sea2025/LIPIcs.SEA.2025.15/LIPIcs.SEA.2025.15.pdf#page=6)。

RRR の辞書で固定重みのビット列を重みごとの巡回列にまとめ、ブロックの位置を巡回列中のオフセットで表す。末尾での読出し用に先頭を複製し、隣り合う重みの列も一部共有する。復号時にはバイトを読み、マスク・シフトと重みに応じたビット補正を行う。窓の開始位置を符号とし、末尾複製で境界を処理する点が近い。対象はビット列の復号で、今回のように各記号を 16 ビットの乗数に展開してロードする例はこの節にはない。

### Google XNNPACK の AArch64 NEON 実装

[ソース本体、コミット 3bcfd0a1、f32-dwconv2d-chw の 5×5・stride 2、3×4 カーネル、37–39 行](https://chromium.googlesource.com/external/github.com/google/XNNPACK/+/3bcfd0a1e816afd4aaf335b74cb58fe708453dc5/src/f32-dwconv2d-chw/gen/f32-dwconv2d-chw-5x5s2p2-minmax-aarch64-neonfma-3x4-acc2.c#37)。同じ箇所の [GitHub 上のソース](https://github.com/google/XNNPACK/blob/3bcfd0a1e816afd4aaf335b74cb58fe708453dc5/src/f32-dwconv2d-chw/gen/f32-dwconv2d-chw-5x5s2p2-minmax-aarch64-neonfma-3x4-acc2.c#L37-L39)。

Google の公開ソースから当該カーネル冒頭の定数とロード式を確認した。8 個の 32 ビット語に全ビット 1 と全ビット 0 を 4 個ずつ並べ、入力幅に合わせて 1 語刻みで開始位置を変えながら 4 語を `vld1q_u32` で読む。隣り合う位置で 3 語が重なる。NEON レジスタに複数種類の定数ベクトルを直接読み込む先例である。作るのは端処理用の連続マスクで、任意の符号組を網羅する巡回列は用いていない。

## 3. 二値・低ビット行列積への適用

### Yongkweon Jeon ほか、2020

[BiQGEMM: Matrix Multiplication with Lookup Table For Binary-Coding-based Quantized DNNs、p.5、§III-A Definition 5 と §III-B、図 5–6](https://arxiv.org/pdf/2005.09904#page=5)。

長さ μ の全 2^μ 個の ±1 ベクトルを列挙し、実入力の部分ベクトルとの積を前計算する。量子化済み重みのビット列が索引になる。全符号パターンを部分内積に用いる点が近い。ここで引くのは入力に依存した前計算結果である。今回重ねているのは入力の数値に依存しない乗数列である。

### Jianyu Wei ほか、2024 年公開

[T-MAC: CPU Renaissance via Table Lookup for Low-Bit LLM Deployment on Edge、pp.6–7、§3.3 と図 5、表 1](https://arxiv.org/pdf/2407.00088#page=7)。

正負の対称性を利用して片方の値だけを保持し、もう片方を符号反転で得る。NEON と AVX2 の表引き実装にも言及がある。右の部分和を半分にする発想に直接関係する。2 行分の符号を 1 回の重複窓ロードで供給し、奇数末尾も同じ係数表で処理する構成は上記の記述には見当たらない。

## 4. 何が残るか

今回の方式では、左の変換時に 2s 個の符号を窓の開始位置 j に置き換える。右の値に依存しない係数列を ±16,384 の半語で置き、2j バイト目から D/Q レジスタへ直接読み出す。各レーンの係数を SQRDMULH または SQRDMLAH に渡すときの丸めは [Arm の SQRDMULH by element「Operation」](https://support.arm.com/documentation/ddi0602/2025-06/SIMD-FP-Instructions/SQRDMULH--by-element---Signed-saturating-rounding-doubling-multiply-returning-high-half--by-element--?lang=en)、[SQRDMLAH by element「Operation」](https://support.arm.com/documentation/ddi0602/2023-12/SIMD-FP-Instructions/SQRDMLAH--by-element---Signed-Saturating-Rounding-Doubling-Multiply-Accumulate-returning-High-Half--by-element--?lang=en)、[共通擬似コード RShr](https://support.arm.com/documentation/ddi0602/2026-09/Shared-Pseudocode/shared-functions-common) で確認できる。これらは命令の意味を確認する資料で、特定の表配置の先行実装を示す資料ではない。

今回確認した範囲では、次の 3 点を合わせた行列積の報告例を特定できなかった。

1. 非巡回の s 次語を 2s 次語の先頭に固定し、1 行と 2 行の索引幅をそれぞれ s と 2s に保つ。
2. 重なりを許した係数表から ±16,384 の全符号組を 2 B 刻みのロードで直接得る。
3. 固定重み 16 の行に対し、半表の復元を群ごとの床・天井丸めで厳密に行い、奇数末尾も同じ係数表から読む。

調査対象は次数拡張、重み付き de Bruijn 列による表圧縮、SIMD マスク用定数表、二値・低ビット行列積と Arm の命令仕様である。検索では de Bruijn sequence / prefix extension / overlapping lookup table / SIMD mask / sign coefficient / binary matrix multiplication / SQRDMULH / SQRDMLAH などを組み合わせた。全コードベースや各国の特許を網羅した調査ではない。公開時は既知の拡張結果を明示し、今回はその適用先、表の実バイト数、正しさ、実測した範囲を記すのが妥当である。
