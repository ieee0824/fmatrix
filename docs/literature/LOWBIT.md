# 低ビットの整数行列を圧縮したまま掛ける方法

[既存の積と下限](../LOWBIT.md) · [固定幅の測定](../LOWBIT_RESULTS.md) · [表と例外の測定](../INDEX_RESULTS.md) · [可変幅と倍率](../BLOCKQUANT.md) · [ARMv6での照合](../ARM_CHECK.md)

左の $m\times k$ 行列 $A$ は符号付き $b$ ビット、右の $k\times n$ 行列 $X$ は符号付き8ビットの整数とする。目標は通常の積 $AX$ の全要素を厳密に得ること。元の実数を整数に変える際の誤差は別に評価する。

ここで調べたいのは、**短い区間の内積を表から直接読む方法と、同じビット数を普通の積和命令で処理する方法のどちらが有利か**である。表を作り直す頻度と、表を共有する行数が効く。行列全体をキャッシュに収める必要はない。

## 何を表に入れるか

| 方式 | 番号を決めるデータ | 表から得る値 | 作り直す時点 |
|---|---|---|---|
| [2行の記号と例外](../INDEX.md)、[順位による復号](../RANK.md) | 圧縮した左辺の記号 | 左辺の整数の組 | 左辺・辞書の変更時 |
| [代表行の部分積](../ALGORITHM.md) | 左辺の部分行の参照 | 代表行と右辺の積 | 右辺または代表行の変更時 |
| DeepGEMM | 左右の値の組 | 値の積または短い内積 | 値の集合・符号化の変更時 |
| LUT-GEMM、T-MAC | 左辺の短い区間のビット列 | 右辺に符号を付けた和 | 右辺の変更時 |

[従来のM2の単一スレッド測定](../INDEX_RESULTS.md)では、山形分布の $384\times4096$ と1列の積で、固定4ビットの中央値が13.88 µs、番号から2行を復元する方式が107.57 µsだった。後者は作業領域込みで3.394ビット/要素に減る。[rANS](../ENTROPY.md)も符号を解いてから積を作る。部分積を直接返す表には別の実験が要る。

## 論文をたどった経路

### 分配法則と表の再利用

- **分散演算の出発点。** [White の解説論文（1989、DOI 10.1109/53.29648）](https://doi.org/10.1109/53.29648)の[式 (1)〜(3c)、図1](https://www.ee.iitm.ac.in/~sridhara/ee5030_docs/stanleywhite_DAppr.pdf#page=1)では、固定係数との内積をビット位置ごとにまとめ直し、係数の部分和を表にする。冒頭の引用を[Peled・Liu（1974）](https://research.ibm.com/publications/a-new-hardware-realization-of-digital-filters)までたどった。ここで固定係数の役を担うのは右の列であり、左の各行を処理する間だけ固定できればよい。
- **右辺ごとに表を作る方式。** [Wei らの T-MAC、式 (1)、§3.1〜3.3](https://arxiv.org/pdf/2407.00088#page=4)は低ビット側をビット平面に変換しておき、実行時にもう一方の行列から表を作る。§3.3は正負の対称性による表の半減と、表の値を丸める量子化を分けている。整数の完全一致を目的にする場合、対称性だけを利用できる。
- **T-MAC の文献 [30] と [22] を比較。** [Park らの LUT-GEMM（ICLR 2024）、§3.1、式 (1)](https://proceedings.iclr.cc/paper_files/paper/2024/file/a4f98ce85f440ee269b0df57b4368719-Paper-Conference.pdf#page=4)には、異なる行から同じ符号付き部分和を選ぶ小さな例がある。[Ganji らの DeepGEMM（CVPR Workshops 2023）、§3.2、図2〜3](https://openaccess.thecvf.com/content/CVPR2023W/ECV/papers/Ganji_DeepGEMM_Accelerated_Ultra_Low-Precision_Inference_on_CPU_Architectures_Using_Lookup_CVPRW_2023_paper.pdf#page=4)は両辺2ビットの積を16項、4組の内積を65,536項で表す。入力の値そのものを番号に使えるため表を繰り返し利用できるが、右辺8ビットでは番号が急に長くなる。
- **T-MAC を引用した拡張。** [Wang らの Bitnet.cpp（ACL 2025）、§3.1.1、式 (2)〜(3)、図4〜5](https://aclanthology.org/2025.acl-long.457.pdf#page=4)は、値が $C$ 種類なら $g$ 個の組を $C^g$ 通りのまま表にする選択肢を示す。三値 $-1,0,1$ では3個を5ビットで表せる。任意の符号付き2ビットには $-2$ も含まれ、同じ3個に6ビット必要になる。

### ビット分解と整数の詰め方

- **両辺をビット平面にする比較対象。** [BISMO（2018）、§II、Algorithm 1](https://arxiv.org/pdf/1806.08862#page=2)の文献 [5] は [Umuroglu・Jahre（2017）、§3.1、Algorithms 1〜2](https://arxiv.org/pdf/1709.04060#page=3)。両辺を0と1の平面に分け、論理積の1の個数を数える。最上位の面だけ係数を負にする。左 $b$ ビット、右8ビットなら面の組は $8b$ 通り。ARMv6での比較には1の個数を数えるために生成される命令も含める。
- **固定幅で読む比較対象。** [Katebi らの FullPack（2022）、§3、図2〜3、Algorithm 2](https://arxiv.org/pdf/2211.06982#page=4)は、4ビットの上下を並べ替えてまとめて符号拡張する。関連研究から [Won らの ULPPACK（MLSys 2022）、§3.2〜3.3、図4〜6、Algorithm 2](https://proceedings.mlsys.org/paper_files/paper/2022/file/e09d45e14e9ece7142217550ddd3c4d0-Paper.pdf#page=4)を確認した。複数の小整数を同じ語に置き、必要な内積が特定の桁に集まるよう左右を配置する。桁あふれまでの積和回数が、結果の取り出し頻度を決める。
- **片方だけを詰める系統。** [Anarado・Andreopoulos の整数処理の整理、§III](https://discovery.ucl.ac.uk/id/eprint/1505955/1/TMM-Jan-16-6556_2col_1space.pdf#page=3)から文献 [45] の [Anastasia・Andreopoulos、§3.C、式 (11)〜(14)](https://arxiv.org/pdf/1110.5765#page=4)へ進んだ。片側の行をまとめて掛け、積から各行を取り出す。論文は浮動小数点での精度も扱う。整数の負の桁が上位に与える影響は [DSP-Packing、§V.A、式 (6)〜(7)](https://arxiv.org/pdf/2203.11028#page=3)の丸め補正とも関連する。

いずれも計算の組み立て方に先例がある。各論文の実測にはGPU、FPGA、広いベクトル命令など異なる条件があるため、速度比はARMv6の予測に使わない。
