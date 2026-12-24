# 混合差分のQEMU記録

[読み方と主要な結果](../../docs/ARM_PROBE_RESULTS.md) · [測定器と必要なツール](../../tools/armprobe/README.md) · [列の検証](../../tools/armprobe/report.py)

[unified.csv](unified.csv) は同じゲストで取り直した全11組の生データ。手法の順を入れ替えた2起動で全項目が一致した1組分を保存した。[summary.csv](summary.csv) は1積1行。両方とも大小の形状を含み、1件は1入力に1手法を適用したもの。測定を平均したデータではない。

## 再現

リポジトリのルートで次を実行する。過去と同じビルドには [runs.json](runs.json) の source のリビジョンを別の作業ツリーで使う。すべての組を同じ順で収録した版は `fdeb1ac`。公開データの取得とホストでの入力生成は計数区間の外にある。

```sh
mkdir -p build
sh tools/college.sh
python3 -B tools/armprobe/probe.py
python3 -B tools/armprobe/run.py --timeout 5400 \
  pilot controls limits structure islands points more-points gaps \
  big-tree big-waves big-islands >build/armprobe-unified.csv
cmp results/armprobe/unified.csv build/armprobe-unified.csv
python3 -B tools/armprobe/report.py --check
```

古い作業ツリーで作ったファイルは現行ツリーで比較する。より小さい確認なら `python3 -B tools/armprobe/run.py pilot` でよい。ホストが遅いときは1起動当たりの秒数制限を延ばす。時間切れを数値として扱わない。アドレス配置が違う場合にキャッシュ列だけが変わり得るため、版をまたいだ比較には注意する。

## 列の読み方

- `source` が dense のとき、input は各側を int32 から混合差分に変換する費用。marks なら変化点の配列から読み込む費用。prepare は個別の計画を作る費用。mul は準備済み入力の積。開始点 start が gaps の手法は間隔を直接受け取れる。
- `first_insns` は必要な側だけの input、prepare、mul の和。両辺とも密なままなら input は0。prepare の空区間は1命令。min_first は同じ開始点の中での最小、min_mul はそのケースの準備済みの全方式の中での最小。同率なら全てに1を付ける。
- `za,zb` は左右の変化点数、`s,r,v,d,p,rank,changes` は順に次数方式の項数、区間方式の内部訪問数、交代方式の実訪問数、右の異なる内積位置数、正の長さの交差数、交差長行列の各ランクの和、単語長の交代方式が保持する更新数。適用できない word の changes は0。古い記録には一部の列がない。
- `retained_B` は準備後に積が参照する配列の容量。`work_B` は呼び出し側が別に確保する一時配列。`out_B` は64ビットの密な出力。各区間の単調割り当て arena_B は使い捨ての準備用配列等も含むので、別の列として読む。これらの和を最大常駐量と解釈しない。
- `access_B` はスタックを含む読書きの合計。出力の読書きはその内数。`cold_B` は仮定したコールドキャッシュの充填、汚れた行の追い出し、終了時の汚れた行をそれぞれ32倍した合計。実機のメモリ転送量とは区別する。

過去の各CSVの版、手法指定、組ごとの積の数は runs.json に残した。methods が空なら当時の既定の対象全て。products のキーが組名、use が集計に採る組の一覧で、空配列のファイルは整合性検査だけを行う。集計には同一ケースの別ビルドの数値を混ぜない。
