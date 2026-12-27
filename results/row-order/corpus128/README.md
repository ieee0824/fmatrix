# 公開データ14件を同じ128列にそろえた積

[計画](../../../experiments/2026-12-28-zero-corpus128.md)で決めた17方式を、単一の ARM1176 を指定した QEMU で順逆に試した。各方向238通り。各行で観測した0と1をそのまま使い、二値の左行列 $m\times128$ と符号付き8ビットの右行列 $128\times4$ を掛けて、4列全てを整数で照合した。

左行列を8列ずつに区切る。どの行でも0の群だけを取り除き、残った群について `active1` は1群、`active2` は最大2群、`active3` は最大3群を同時に1バイトで読む。どれも実際に現れた組だけを辞書に入れる。同じ行に現れる組が256種類を超えると1バイトに収まらない。条件を満たす分割の中で、[行数と辞書の種類数から見積もった費用](../../../docs/COINDEX.md)を最小にする。

## 命令数

右の表を作るところから全ての答えを書くまでの動的命令数を比べた。左の変換は別に計数した。右の3列の値はそれぞれ**基準の命令数を `active3` の命令数で割った値**。1を超えると `active3` の命令が少ない。時間比には換算しない。`direct-or-csr` は行ごとに非零位置を直接たどる。

| 入力 | 行数 | 0を足す前の幅 | 1の数 | 表数 1 / 2 / 3 | 対 `active1` | 対 `active2` | 対 `direct-or-csr` |
| :-- | --: | --: | --: | --: | --: | --: | --: |
| uci-tic | 958 | 27 | 8622 | 4 / 3 / 3 | 1.134 | 1.000 | 1.711 |
| uci-mushroom | 8124 | 117 | 178728 | 15 / 8 / 5 | 2.408 | 1.413 | 2.765 |
| uci-nursery | 12960 | 27 | 103680 | 4 / 2 / 2 | 1.507 | 1.000 | 2.203 |
| uci-connect | 4096 | 126 | 172032 | 16 / 8 / 6 | 2.210 | 1.233 | 4.213 |
| uci-car | 1728 | 21 | 10368 | 3 / 2 / 2 | 1.194 | 1.000 | 1.801 |
| uci-balance | 625 | 20 | 2500 | 3 / 2 / 2 | 1.141 | 1.000 | 1.167 |
| uci-chess | 3196 | 73 | 115056 | 10 / 5 / 4 | 1.864 | 1.118 | 4.562 |
| mnist-0 | 10000 | 128 | 14263 | 11 / 6 / 4 | 2.180 | 1.332 | 0.685 |
| mnist-1 | 10000 | 128 | 205987 | 16 / 9 / 9 | 1.595 | 1.001 | 1.828 |
| mnist-2 | 10000 | 128 | 268007 | 16 / 11 / 11 | 1.356 | 1.000 | 1.902 |
| mnist-3 | 10000 | 128 | 244312 | 16 / 10 / 10 | 1.460 | 1.000 | 1.907 |
| mnist-4 | 10000 | 128 | 262612 | 16 / 11 / 11 | 1.360 | 1.000 | 1.879 |
| mnist-5 | 10000 | 128 | 57054 | 14 / 7 / 5 | 2.256 | 1.270 | 1.249 |
| mnist-6 | 10000 | 16 | 124 | 2 / 1 / 1 | 1.370 | 1.000 | 0.694 |

`active1` に比べると14件全てで減り、比の中央値は1.483。`active2` に比べて表がさらに減ったのは Mushroom、Connect-4、Chess、画像の0番と5番の5件。`direct-or-csr` に対しては12件で減り、中央値は1.853。MNISTの先頭と末尾では逆転した。末尾は1万行に1が124個しかない。1表に集めても全行でその表に触れる。行が空でも辞書の番号を読む方式には不利になる。

## 出典と変更

UCI Machine Learning Repository の以下の資料は [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。目的変数を外し、属性ごとに現れた値を列に割り当て、該当する値の位置だけに1を置いた。欠損を示す記号も1値として数えた。Chessは既存の符号化順を使った。Connect-4は全件で列を決めて先頭4,096行を使用。他は全行を元順で使用した。

- D. Aha [Tic-Tac-Toe Endgame](https://doi.org/10.24432/C5688J)、[Mushroom](https://doi.org/10.24432/C5959T)、V. Rajkovic [Nursery](https://doi.org/10.24432/C5P88W)、J. Tromp [Connect-4](https://doi.org/10.24432/C59P43)。
- M. Bohanec [Car Evaluation](https://archive.ics.uci.edu/dataset/19/car+evaluation)、R. Siegler [Balance Scale](https://archive.ics.uci.edu/dataset/12/balance+scale)、A. Shapiro [Chess (King-Rook vs. King-Pawn)](https://doi.org/10.24432/C5DK5C)。

[LeCun、Cortes、Burges の MNIST](https://www.lri.fr/~marc/Master2/MNIST_doc.pdf) はテスト画像の1万枚を全て使った。各画素が128以上のとき1とし、並びを変えず128列ずつに切り分けた。全入力とも右に0を足して128列にした。7区間は同じ画像の別の場所で、独立した7標本としては扱えない。画像の分類と画像1枚全体の実行時間は評価していない。

## 再現

[入力の集計](cases.csv)、[選んだ辞書](plans.csv)、[準備と積の計数](arm/counts.csv)。原本と生成した行列はリポジトリに含めていない。保存した集計のみの整合性を調べるには次を実行する。

```sh
python3 -B tools/row_corpus128_arm.py --offline --check
```

原本からは計数時点の `d68123e9` で、GoとQEMU用の[計測環境](../../../tools/armprobe/)を用意し、以下を実行する。最初の4行は原本がなければ取得し、ダイジェストを照合する。生成した入力は後続の辞書の実験も共用する。

```sh
python3 -B tools/row_categories.py --download
python3 -B tools/row_digits.py --download
sh tools/chess.sh
sh tools/mnist.sh
python3 -B tools/row_corpus128_arm.py --check
```
