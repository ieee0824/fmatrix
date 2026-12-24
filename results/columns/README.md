# 低ビットの密な表と列の変換

[結果の解説](../../docs/COLUMN_RESULTS.md) · [装置](../../tools/armprobe/README.md) · [全件の生データ](unified.csv) · [1積1行の集計](summary.csv) · [各回の版と対象](runs.json)

## 再現

`92e1b68` のゲストと生成器で同時に測った数値を採用した。リポジトリのルートで次を実行する。照合と集計は現行のツリーで行う。

```sh
mkdir -p build
sh tools/chess.sh
sh tools/mnist.sh
python3 -B tools/armprobe/columns.py --timeout 3600 \
  public edges rows widths long layout related tree-tails offsets bounds mass >build/columns-unified.csv
cmp results/columns/unified.csv build/columns-unified.csv
python3 -B tools/armprobe/column_report.py --check
```

各組を個別に指定できる。public 以外は外部データ不要。過去の全ファイルについても [runs.json](runs.json) の source、methods が空でなければ `--methods` にその文字列、products のキーを組名として指定する。use のない回は履歴の検査だけである。新しい実装で取り直す場合、コンパイラ、ゲストの配置、選択した方法数が変わると命令やコールドモデルの数値が変わり得る。

## 集計の範囲

- 11組で294入力を測定した。long と layout の3入力と、related と offsets の12入力が重なる。入力名で区別すると279。7,303件の積、1順18,746,529要素は測定した全件を数えた数で、互いに独立な標本数ではない。
- ケース内の手法は昇順ではなく生成器が定義した順に実行する。別の起動では逆順。全てのカウンターと全出力の照合に合格してから片方を記録する。転送時間、Pythonの計算、QEMU自体のCPU時間は含めない。
- left は元のバイト列から左を準備する区間。未圧縮の対照は空区間の1命令。fresh は右辺の変換、必要な探索や幅判定、表の構築、積、復元、出力まで。右辺を詰め直す lowbit の fresh_arena_B は使い捨て配列等の単調割り当てを含む。そのほかは fresh で追加割り当て0。first_insns は両区間の和。
- byte_control は各入力で fresh の命令数が最少だった通常のバイト積和。2列を1語に入れたバイト積和を含む。reuse_vs_byte は同程度の右が毎回来ると仮定し、左の準備を1回含む合計がその対照を厳密に下回り、以後も下回り続ける最初の正の回数。0はそのような回数がない場合。min_first、min_fresh はそれぞれ全候補で最小なら1。計算後の比較であり、実行前にこの選択を行ったわけではない。
- together は3〜4列が収まったパネルの件数。split は2列ずつに戻った件数。exceptions はtogetherのうち1行を個別に計算した件数。tables は該当方式で作った8要素表の数。通常の表引きにはこの診断を入れていないので0になる。列数や右によりパネル長も変化する。
- retained_B は左の保持配列、work_B は呼び出し側の作業配列。右の入力、出力の4mnバイト、Goの管理情報とスタックは別。stack_B はスタックへの参照バイト数で、スタックの深さとは違う。cold_B などは[共通の定義](../armprobe/README.md)を使う。積の中で使用する判定用のヒストグラムなどはスタック上にも存在する。
