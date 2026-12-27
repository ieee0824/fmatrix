# 8 B 半表の ARM64 走査の独立査読

2026-12-27 JST。対象は `check.py` の `nested_windows` 追加後と `README.md` の第1～9節。M2 計測への干渉を避け、算術・命令定義・コードを読み合わせた。ここでは検算、アセンブル、逆アセンブル、実機測定を実行していない。

**判定**　各行が正確に 16 位置を選び、4 成分の右が符号付き 8 ビットである条件の下で、4 経路の算術に誤りは見つからない。以下の係数表は A64 のリトルエンディアンを前提とする。速度の比較は未確定。

## 1. 符号と丸め

各 D 群の代表マスクの最上位は 0。元の最上位が 1 なら下位を反転し、群全体の補集合が代表になる。従って実際の選択和を M、群和を T、格納値を D とすると σD=2M−T。最後の群では基準位置 a の差分だけが 0 で、選択の有無を記録せずに済む。16Bₐ により平行移動を戻す。

[Arm SQRDMLAH](https://support.arm.com/documentation/ddi0602/2023-12/SIMD-FP-Instructions/SQRDMLAH--by-element---Signed-Saturating-Rounding-Doubling-Multiply-Accumulate-returning-High-Half--by-element--?lang=en)、[SQRDMULH](https://support.arm.com/documentation/ddi0602/2025-06/SIMD-FP-Instructions/SQRDMULH--by-element---Signed-saturating-rounding-doubling-multiply-returning-high-half--by-element--?lang=en)、[共通演算 RShr](https://support.arm.com/documentation/ddi0602/2026-09/Shared-Pseudocode/shared-functions-common) によれば、k=σ·16,384 で飽和前は

    floor((2^16 A + 2Dk + 2^15)/2^16)
      = A + floor((σD+1)/2)
      = A + ceil(σD/2).

SQRDMULH は A=0。例えば σD=−3,−1,1,3 の加算値は −1,0,1,2。負の半整数でも同じ向きに丸まる。式は `check.py` の `qrdmlah` と一致する。

| 経路 | D 側の寄与 | P 側の補正 |
|---|---|---|
| SQRDMULH と SQRDMLAH | 各群の ceil(σD/2) の和 | 各群の floor(T/2) の和 |
| SQRDMULH と ADD | 上と同じ | 上と同じ |
| MUL・MLA と SHADD | 成分ごとに floor((ΣσD)/2) | 成分ごとに ceil((ΣT)/2) |
| GP と ASR | floor((ΣσL(D))/2) | ceil((ΣL(T))/2) |

[SHADD](https://support.arm.com/documentation/ddi0602/2023-12/SIMD-FP-Instructions/SHADD--Signed-Halving-Add-) では群を合わせた後に下へ丸める。SQRDMLAH と同じ P を流用すると、例えば二つの T がいずれも 1 で対応する M が 0 の場合に 1 小さくなる。算術右シフトは負数でも床関数であり、0 方向への整数除算を使う実装では負の奇数に注意する。

## 2. 中間値

* 差分の絶対値は 255 以下、倍化した差分は 510 以下。D の根 −T から展開した各表項目は各差分に ±1 を付けて一度ずつ足したものになり、絶対値は 11×255=2,805 以下。丸め乗算の増分は 1,403 以下。
* P 起点の系列は、足し込んだ群だけ floor(T/2)+ceil(σD/2)=M に戻す。未処理群は floor(T/2) のままなので、構築中も含め絶対値 2,048+31×255=9,953 以下。各群の丸め誤差を別々に加算する必要はない。D だけの系列は群幅合計が 25 以下なので 6,375 以下。Psh も 9,953 以下。
* 丸め前の分子の絶対値は (9,953+1,403)×65,536 以下で 2^31 未満。丸め後は 16 ビットの飽和を起こさない。最終値は 16×[−128,127]=[−2,048,2,032]。

## 3. GP の符号付き線形和と桁の分離

G=2^16、L(v)=Σv_c G^c、U=L(1,1,1,1) とする。4 個の 16 ビット語の連結 W は、負のレーンごとに G^(c+1) 余計に含む。よって

    W − 2(W & 0x8000800080008000) ≡ L(v)  (mod 2^64).

最上位レーンの補正は 2^64 の倍数で消える。符号付き範囲に収まるため、64 ビットの符号付き解釈で L(v) に一致する。中間の各レーンが独立に読めることは必要ない。

x=ΣσL(D)、t=ΣL(T) とすれば x+t=2ΣL(M) であり、x と t は同じ偶奇。負の奇数を含め

    floor(x/2)+ceil(t/2)=(x+t)/2.

これが GP の ASR が成立する理由である。上位の奇数桁が下位桁の最上位ビットへ流れ込んでも、二つの補正を合わせた整数が厳密に一致する。例として x=−G、t=G なら両項の寄与は −32,768 と 32,768 で相殺する。各桁を独立に ASR したと考えるのは誤りである。

|x|≤6,375U、|Pg|≤12,001U+1 はどちらも 2^63 未満。最後の L(Y)+2,048U は各桁 0～4,080 の通常の基数 G 表現になる。従って FMOV で下位 64 ビットを渡し、[USUBL](https://support.arm.com/documentation/ddi0602/2025-12/SIMD-FP-Instructions/USUBL--USUBL2--Unsigned-subtract-long-) で各桁を 32 ビットへゼロ拡張して 2,048 を引けば、負の出力も正しい 2 の補数表現になる。

## 4. CMN とレーン

[CMN](https://support.arm.com/documentation/ddi0602/2024-03/Base-Instructions/CMN--shifted-register---Compare-Negative--shifted-register---an-alias-of-ADDS--shifted-register--) は [ADDS](https://support.arm.com/documentation/ddi0602/2025-06/Base-Instructions/ADDS--shifted-register---Add-optionally-shifted-register--setting-flags-) の結果を捨てる別名である。32 ビット W の自己加算では 2W の bit32 が C、bit31 が N となるため、元の bit31,30 をその順で得る。X 形式での自己加算には置き換えられない。

| 上位 2 ビット | C | N | V | CS, MI で反転する D |
|---|---|---|---|---|
| 00 | 0 | 0 | 0 | なし |
| 01 | 0 | 1 | 1 | D₁ |
| 10 | 1 | 0 | 1 | D₀ |
| 11 | 1 | 1 | 0 | D₀, D₁ |

[CNEG](https://support.arm.com/documentation/dui0801/g/A64-General-Instructions/CNEG) は条件が真のときに反転する。LT は N と V の排他的論理和を見て元の bit31 を再取得してしまう。2 個の CNEG を終えるまでフラグを保存する。5 群時は W を 2 ビット左へ移してから同じ操作をすれば bit29,28 を取得できる。MSR NZCV の案は検算コードの対象外である。

符号表の第 i 係数は索引の bit s−1−i に対応する。ペア版では行 0 が索引の下位 s ビット、行 1 が上位 s ビット。4 群では有効係数が 6 個で、LDR Q の 16 B 間隔により末尾の範囲外読出しを防ぐ。係数のレジスタは V0～V15。C の場合、[Arm Neon Intrinsics Reference](https://arm-software.github.io/acle/neon_intrinsics/advsimd.html) の `*_lane_s16` はレーン 0～3、4 群・5 群のペアで上半分も参照するときは `vqrdmulh_laneq_s16` と `vqrdmlah_laneq_s16` を使える。後者の命令には FEAT_RDM が必要である。

## 5. ペアと機械語の照合

第5節の 32 列・3 群では 9,10,10 ビットずつを bit 0,9,19 および bit 29,38,48 から切り出す。通常版の bit 58 は単独末尾、bit 59 は最終ペア、bit 60～63 は係数索引となる。各 4H 命令で lane の下位 2 ビットは bit 21～20、上位 1 ビットは bit 11。係数レジスタ V6 の指定を含め、記載の 0x0f46d000、0x2f56d022、0x0f66d063、0x2f76d085 と一致した。ペア本体は 1+2+12+4+2+1+1=23 命令。これは入口・末尾・機能判定を含まない。

行数 m=0 は読出し前に戻り、m=1 は単独処理に入る。ペア処理の末尾単独は 4 B のみを読み、1 回処理して戻る。接頭辞テストの単独残りでは元の最終行フラグが立っていない場合もあるので、そこで通常の反復を開始しない。`check_pairs` はペアのビット列・係数・長さを調べ、`read` は元の単独語で算術を調べる。命令列の実行やメモリ境界の実測とは区別する。

## 6. 係数表を重ねる追加案

共同で検討した任意の変形。s=q−1、二進 de Bruijn 列の次数を 2s とする。ペアに必要な 2s 個の符号をレーン順に並べ、循環列でその窓が始まる位置 z をあらかじめ求める。係数列は各符号を ±16,384 の半語に展開し、先頭からロード幅より 1 個少ない半語を末尾へ複製する。

| q | 主列の半語数 | 末尾の半語数 | 表の全バイト数 | 単独とペアの逆引きを 1 B ずつ持つ場合の準備領域 |
|---|---|---|---|---|
| 3 | 16 | 3 | 38 | 4+16=20 B |
| 4 | 64 | 7 | 142 | 8+64=72 B |
| 5 | 256 | 7 | 526 | 16+256=272 B |

表担当の案では z を上位 2s ビットに置き、その下を 0、次を最終ペア印にする。LSR で 2z を得て [LDR D/Q のバイトオフセット](https://support.arm.com/documentation/ddi0602/2023-12/SIMD-FP-Instructions/LDR--register--SIMD-FP---Load-SIMD-FP-Register--register-offset--) を使う。通常メモリで非整列アクセスが可能な環境を前提とする。m の偶奇はループ外で判定する。単独末尾も位置を上位 s ビットに置き、直下のビットを 0 にすれば同じ表を使える。CMN による生の符号の抽出とは別の符号形式である。

### 単独用の窓を先頭に置ける理由

表担当の一般証明を照合した。s 次の二進 de Bruijn 列の 1 周に先頭 s−1 桁を付けた列を接頭辞にする。長さ 2s−1 の語を頂点、長さ 2s の語を辺とするグラフから、接頭辞中の 2s 桁の辺を除く。削除開始位置は j=0,…,2^s−s−1。各始点はその第 2 桁からの s 桁によって一意に決まる。これは位置 j+1 の窓が 1 周内で重複しないためである。

削除辺 u→v ごとに u の先頭を反転した u′、v の末尾を反転した v′ を取る。u からの他の辺は消えず、u′ からは 1 本も消えない。よって u→v′、u′→v′、u′→v の 3 辺が残り、向きを忘れた連結性が保たれる。入出次数の差は除いた道の両端でのみ生じるので、残りをその終点から始点へのオイラー路にできる。これで最初の 2^s 個の窓だけで単独行の全符号も表現できる。

`nested_windows` は取り除く辺の数 2^s−s、本体の閉じた巡回列、単独・ペアの逆表の要素数、全開始位置の読出し幅と係数を確認する。`check_pairs` の短縮版では通常の 2d ビットの添字だけを維持して上位を再構成する。元の終端印を残してしまう誤りがなく、短縮版用の番地と最終ペア印を分離できる。行数 0,1,2,3 の分岐も照合した。

さらに符号を 0x40/0xc0 の 1 B に置き、[SHLL Vc.8H,Vc.8B,#8](https://support.arm.com/documentation/ddi0602/2022-06/SIMD-FP-Instructions/SHLL--SHLL2--Shift-Left-Long--by-element-size--?lang=en) を 1 命令追加すれば、S/D ロードで 19,71,263 B にできる。これらの縮小版の速度、前符号化の費用、アラインメントの影響は未測定である。
