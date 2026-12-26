# QEMU で Go の整数カーネルを直接計数する

保存済みの結果だけならリポジトリのルートで `sh tools/armprobe/check.sh`。Python 3を使い、[検査スクリプト](check.sh)が生のカウントから集計を作り直して比較する。通信やQEMUの起動はない。入力も再生成する系列が必要なら `sh tools/mnist.sh` と `sh tools/chess.sh` のほか、[公開グラフの準備](../../docs/TWO_RANGE_EVALUATION.md)と、後述の追加の公開データを用意した後、`sh tools/armprobe/check.sh --verify-inputs` とする。公開入力の[出典と扱い](../../docs/RESULTS.md)と、[変換とチェックサム](columns.py)を参照。再生成するのは後述の配置、疎な列、距離、周期表、行優先の積の系列である。

ルートから `python3 tools/armprobe/probe.py` を実行する。Go 1.27.5、QEMU 11.1.2 の qemu-system-arm と同じ配布物の qemu-plugin.h（API 7）、C コンパイラ、pkg-config、GLib ヘッダを使う。macOS ARM64 で確認した。ヘッダが別のディレクトリなら `QEMU_INCLUDE`、ホストコンパイラの選択には `HOST_CC` を指定できる。生成物は `build/armprobe.*` に置く。

[raspi0](https://www.qemu.org/docs/master/system/arm/raspi.html) の仮想RAMにELFを直接ロードする。SD・OS・USB・ネットワークは不要。単一の vCPU、TCG の単一スレッドを使う。ホストで起動するプラグインの処理時間は結果に入らない。

## ゲストの範囲

- Linux/ARM のリンカで出力した ELF の開始番地を [専用の起動コード](guest/boot_arm.s) に設定する。GOARM=6。通常の Go ランタイムの初期化、パッケージ初期化、OS呼び出し、GC、スタック伸長、goroutine は使えない。整数のみで動作する、既知の小さな試験コード専用。通常の Go アプリを起動する仕組みではない。
- [ビルドスクリプト](probe.py) が、このゲストに限り Go の `-overlay` で mallocgc に固定領域からの割り当てを追加する。GOROOT とライブラリのソースには書き込まない。Go 1.27.5 に固定し、サイズ別の割り当てと早期解放を無効にした。同じメモリを使い直すときもゼロ初期化が必要な割り当てはゼロにする。準備の計数はこの方式に依存し、普通の Go ヒープの費用を表さない。
- イメージは1〜8 MiB、固定スタックは8〜15 MiB、16 MiB に割り当て位置、32〜96 MiB に一時領域、96〜192 MiB にテストデータ、192〜224 MiB に出力、224 MiB 以降に作業配列を置く。これらはアドレスの予約範囲。記録する必要量とは区別する。対象は自前の検査済みデータだけ。停止・領域超過・不一致は測定の失敗として扱う。

## 数えるもの

[TCG プラグイン](https://www.qemu.org/docs/master/devel/tcg-plugins.html)で命令ごとにディスパッチを数え、成功したデータ読み書きのアドレス・方向・バイト数を取得する。[icount](https://www.qemu.org/docs/master/devel/tcg-icount.html) の仮想時間やホストの所要時間は速度として扱わない。`insns` には条件が偽だった命令も含む。データアクセスは複数レジスタを扱う1命令で複数回起こり得る。区間は start の復帰後から end への分岐までで、空区間は1命令。呼び出し準備や復帰を含めた値をそのまま保存する。

[trace.c](trace.c) は全データ参照を通す、初期状態が空の 16 KiB、32 B/行、4 way、LRU、write-back、write-allocate のモデルを区間ごとにリセットする。命令フェッチやプリフェッチは含めない。読みミス、書きミス、汚れた行の追い出し、末尾に残った汚れた行を分ける。これは仮想アドレス列に対する仮定で、実機のミス数やサイクル数ではない。出力とスタックのバイト数は全体の内数。

[行順の比較](../../results/row-order/README.md)では、行ループの式と実測した命令数を照合した。オプションでライン単位のアクセス列を保存し、[作業領域の全128配置を比較する手順](../../results/row-order/alignment/README.md)も用意した。連続する同一ラインへのアクセスを一つにまとめるので、この列から汚れた行の数は復元できない。

起動ごとに空区間、条件付きロードと4語ロード、同一集合の5本目で書き戻しが起きる14命令の既知の列、Go の3行3列の積を検査する。校正コマンドは仮想時計の刻みを変えて2回起動し、全列の一致を要求する。

## 同一入力の比較、混合差分の基本形式

`python3 tools/armprobe/run.py pilot >build/pilot.csv` で小さい端の条件をまとめて検査する。出力先に build がない場合は先に作る。初回は手法番号の昇順、再起動時は降順で、仮想時計のシフトも3から7に変える。各回で全出力と番兵、積の際に追加割り当てがないことを調べ、全カウンターの一致を確認してから1回分だけ出す。一致しない場合に速い方を選ぶ処理はない。

1. ホストの [生成器](input/main.go) が入力・正解とメタデータを作る。小規模な密行列の正解は整数の3重ループ、大きなものは片側の末尾累積、展開不能な内積長は全変化点対の直接式。既存の次数方式との一致も要求する。[内部形式](wire/wire.go) は正解を入力と別の領域に収める。ゲストには測定対象の行列と比較用の値だけを渡す。
2. [ゲスト](guest/bench.go) は左右を個別に読み込む。source=dense は Pack、marks は New の費用で、phase=input の left と right に対応する。各方式の prepare と mul は独立に計測する。左右の読み込みは共通で各方式の先頭に一度だけ行い、準備の前に割り当て位置を同じ場所へ戻す。密な3重ループと時刻差の式の準備は空区間。時刻差の式は元の間隔配列を初めから使える場合だけの対照である。
3. 保持量 retained_B はその時点で必要な配列容量。入力と準備後で共有する配列があるので足し合わせない。work_B は積の作業領域、arena_B はその区間の単調割り当て量。出力は一律 $8mn$ バイト。入力データの生成、出力先と作業領域の番兵による上書き、UART、全要素の照合は計数外。積の中にあるクリアや書き戻しは計数内。
4. 大きさ以外の列 s、r、v、d は次数方式の項数、区間方式の内部訪問数、交代方式が実際に処理する組数、位置方式の作業語数である。処理した組数はホストでの診断用走査だけで調べる。ゲストの準備では組を列挙しない。

## 分岐と区間内の転送

`detail=True` の記録は [trace.c](trace.c) のA32用の追加カウンタを含む。`bcc` はリンクを張らない条件付き直接分岐 `B<cond>`。条件付きデータ処理、条件付きロード、間接分岐は数えない。分岐直後のPCが落ち先のPCと異なるかで `taken` を数える。両方の行き先が同じで区別できない命令は拒否する。`flips` は同一PCの直前の結果から変わった回数で、初回を除く。

`model_mispredict` は各PCに独立な2ビット飽和カウンタを与え、初期値1、2以上を分岐成立予測にした場合の外れ数。測定区間ごとにリセットする。実機の分岐予測器やペナルティを再現した値ではない。`arena_read_B` と `work_read_B` はゲストの動的確保領域と固定の作業アドレス領域で読んだバイト数、`*_rmiss` はそれぞれの仮想L1読みミス。領域はアドレスで決まり、その中身は系列によって違う。

[分岐校正](guest/branch_arm.s)は40命令中12回の対象分岐、8回成立、6回変化、モデルの外れ8回。確保領域は48バイトを読み2ミス、作業領域は12バイトを読み1ミス。`probe.py` は追加計数を外しても元のカウンタが変わらないことを検査する。大きな出力を区切って検算する場合は `pause` と `resume` で計数を外し、検算の前のモデル状態を保持する。校正では4命令と2ロードで、同じ行の2回目のロードがヒットすることも検査する。

## 測定の入口と版

次の表のフォルダに、計測時のコミット、各回のコマンドと解釈を記録している。同じ方法名でも、異なる版で命令の配置、スタックの位置、入力の並びが変わる。同じ版・同じ入力での対照から比を計算する。古い数値を再現するときは別フォルダに `git archive <コミット>` で展開し、当時の生成器とゲストを使い、集計の照合は新しいツリーで行う。`build/` はGit管理外なので公開データは必要な版に別途用意する。

|対象|生成と計測|結果|
|---|---|---|
|混合差分と語長|[run.py](run.py)|[基本](../../results/armprobe/README.md) · [連続処理](../../results/runs/README.md) · [倍率](../../results/scaled/README.md) · [復元](../../results/lifts/README.md) · [独立準備](../../results/streams/README.md)|
|訪問数とランクの推定|[visits.py](visits.py) · [rank.py](rank.py) · [windows.py](windows.py)|[訪問](../../results/visits/README.md) · [標本](../../results/rank/README.md) · [層別](../../results/strata/README.md) · [割当](../../results/balanced/README.md) · [連続する境界](../../results/windows/README.md)|
|同じ左辺、出力の分割|[repeat.py](repeat.py) · [large.py](large.py)|[8反復](../../results/repeat/README.md) · [分割幅](../../results/panels/README.md) · [32 GiB相当の出力](../../results/large/README.md)|
|低ビットの整数|[columns.py](columns.py)|[列数と表](../../results/columns/README.md) · [疎なマスク](../../results/masks/README.md)|
|二値の周期表|[cycles.py](cycles.py)|[積](../../results/cycles/README.md) · [検出](../../results/detectors/README.md) · [共通の読み方](../../results/cycle-shared/README.md)|
|配置、ブロックの省略|[layout.py](layout.py)|[境界](../../results/layout/README.md) · [索引](../../results/indexed/README.md) · [ビットマップ](../../results/bitmap/README.md)|
|行のグループと列の組|[band.py](band.py)|[行の分割](../../results/bands/README.md) · [ARM向けCSR](../../results/armcsr/README.md) · [近い列](../../results/near/README.md) · [語単位の準備](../../results/near-words/README.md)|
|列共有と行末|[fork_cases.py](fork_cases.py) · [tail_lengths.py](tail_lengths.py)|[準備の一時領域](../../results/shared-bounded/README.md) · [列の重複](../../results/fork/README.md) · [端数](../../results/tail/README.md)|
|4列と任意の右幅|[panel4.py](panel4.py) · [product.py](product.py)|[位置の記録](../../results/panel4-fused/README.md) · [行優先の積](../../results/product/README.md) · [1区間](../../results/product-controls/README.md)|
|標本と2区間|[select_report.py](select_report.py) · [two_report.py](two_report.py) · [two_delta.py](two_delta.py)|[自動選択](../../results/product-holdout/README.md) · [21方式](../../results/product-final/README.md) · [ずれたアドレス](../../results/product-carry/README.md)|
|距離別の要素数|[radius.py](radius.py)|[全距離](../../results/profile/README.md) · [小さい作業領域](../../results/profile-stack/README.md)|
|任意段数の周期表|[periodic.py](periodic.py)|[境界対と一括法](../../results/periodic/README.md) · [巡回](../../results/periodic-walk/README.md) · [方式選択](../../results/periodic-select/README.md) · [作業領域別](../../results/periodic-budget/README.md)|

### 内部パケットの区別

ゲストと生成器の間だけの形式。先頭の識別子はリトルエンディアン。基本形式 `APT1` のモードは0/1が通常、2/3が訪問数、4/5がランク推定、6/7が固定左辺、8が区間除外の校正、10/11が大きな出力の逐次検査、12/13が連続する境界の計数。対の2番目は逆順を示す。`CBD1` は分岐だけの校正用。ほかに `COL1`（低ビット、別ビルド）、`CYT1`（二値周期）、`LBT1` と `LBT2`（配置と疎な行）、`PPF1`（距離別集計）、`PRD1`（任意段数の周期表）がある。回ごとの入力と作業領域の検査は[ゲストの分岐](guest/bench.go)および[別ビルド](guest/columns.go)を参照。測定専用の入力だけを読み、一般の外部ファイルを受け入れる用途には使わない。

## 行優先の積を再現する

[実験順と測定したコミット](../../experiments/2026-12-24-checkpoint.md)。`PMM1` は $A,B$ と独立な整数積を行優先で受け取る。4番目の語のbit 0は方式順の反転、bit 1は例外付きの方式を追加、bit 2は1回以上または準備済みの選択費を先に測定、bit 3は2区間版を追加する指定。選択は17方式、2区間の比較は21方式で実行する。方式ごとに左準備と、右の格納から出力までを別に計数する。

`6c01a42` での再測定例。`--two` は新規56入力、`--development` は従来107入力、`--addresses` は先頭位置を変えた208条件。公開データとコンパイラは上記のものを使う。ファイルは既存の結果と別に作る。

```sh
for stage in final final-known carry; do
    opt=
    case "$stage" in
        final-known) opt=--development ;;
        carry) opt=--addresses ;;
    esac
    mkdir -p "build/$stage"
    python3 -B tools/armprobe/product.py --two $opt >"build/$stage/unified.csv"
    python3 -B tools/armprobe/two_report.py $opt --dir "build/$stage" --verify-inputs
    cmp "build/$stage/unified.csv" "results/product-$stage/unified.csv"
done
```

選択の未使用64入力は `a054b43` で `python3 -B tools/armprobe/product.py --select build/picks.csv --holdout >build/unified.csv`。検算は `python3 -B tools/armprobe/select_report.py --holdout --dir build`。開発版との違いは[選択の結果](../../results/product-holdout/README.md)に記載した。過去の結果は記録した各版で再生する。別のコンパイラや版を使えば、呼び出し命令数やキャッシュ上の配置も変わり得る。

## 3本以上の密区間を使う25方式

`PMM1` のbit 4は区間数を固定しない4方式を追加する。`--chain` 単独で新規72入力、`--prior` で従来の56入力、`--development` で既知の107入力。下の測定コマンドは [測定版](../../results/chain-stream/README.md) `b51c2bc` で実行し、集計コマンドは `414b44c` 以降で実行する。`build` 内の公開データを用意し、両版で同じ作業ディレクトリを使う。

```sh
for stage in chain-stream chain-stream-prior chain-stream-known; do
    opt=
    case "$stage" in
        chain-stream-prior) opt=--prior ;;
        chain-stream-known) opt=--development ;;
    esac
    mkdir -p "build/$stage"
    python3 -B tools/armprobe/product.py --chain $opt >"build/$stage/unified.csv"
done
```

```sh
for stage in chain-stream chain-stream-prior chain-stream-known; do
    opt=
    case "$stage" in
        chain-stream-prior) opt=--prior ;;
        chain-stream-known) opt=--development ;;
    esac
    cmp "build/$stage/unified.csv" "results/$stage/unified.csv"
    python3 -B tools/armprobe/chain_report.py --dir "results/$stage" --segmented $opt --check --verify-inputs
done
python3 -B tools/armprobe/chain_ablation.py --dir results/chain-stream --check
python3 -B tools/armprobe/chain_delta.py --check
for count in 1 2 3 4 8 16; do
    python3 -B experiments/twoarmcheck/check.py --chains --segments "$count"
done
```

区画別の費用を計算し、最後の行まで合計した命令数・読み書き量の**差**を検証する。単独ループの検査は準備した記述語列を直接渡し、正解とカウンタの**絶対値**を照合する。[費用式](../../docs/ROW_CHAINS.md)の範囲を参照。

## 例外を使わず全てを覆う26番目の方式

`PMM1` のbit 5で `local-cover` を追加する。[被覆の費用式](../../docs/BLOCK_COVER.md)と、末尾から空セルを1つ飛ばすか4セルを取るか選ぶ[別解](cover_cases.py)を照合する。最初の72入力、公開由来の6入力、大きな8入力の順に、各系列で昇順と降順の2回起動する。公開入力にはMNISTとChessのファイルが必要。最初の2行はゲストを測った版 `829a0c5` で、残りは[結果](../../results/chain-cover/README.md)を収録した版で同じ `build` を使う。

```sh
mkdir -p build/chain-cover
python3 -B tools/armprobe/product.py --cover >build/chain-cover/unified.csv
cmp build/chain-cover/unified.csv results/chain-cover/unified.csv
python3 -B tools/armprobe/cover_report.py --check --verify-inputs
```

25方式から引き継いだ78入力は、入力・正解のハッシュと圧縮形式の内訳を前回と照合する。計数値は今回の同一バイナリ内で比較する。38入力については同じデータを使った[M2の実時間](../../results/chain-native/README.md)も別に記録する。

同じ4列の中で位置を交換する[追加12入力](../../results/chain-slots/README.md)は、`7f566d6` のゲストで次のように測定した。1組の左右で答えと全被覆の区間構成が一致することも確認する。同じ方法で過去のCSVを再生する場合は測定時の版で最初の2行を実行し、収録版で比較と検算を行う。

```sh
mkdir -p build/chain-slots
python3 -B tools/armprobe/product.py --cover zipcase >build/chain-slots/unified.csv
cmp build/chain-slots/unified.csv results/chain-slots/unified.csv
python3 -B tools/armprobe/cover_report.py --zip --check --verify-inputs
```

## 右の表に使う領域を変える

`PMM1` のbit 6で同じ左に右の3方式を適用する。ビット0で方式と表の配置の順序を反転する。内積長は16の倍数、出力は4列。個別のフレームの6番目の語が1のときだけ作業表の位置を追加で変える。[計測版](../../results/chain-half/README.md) は `df1f85f`。MNISTとChessを用意して最初の2行を実行する。検算では元の左を別の分割法で作り直し、既知の48入力を過去の測定とも照合する。

```sh
mkdir -p build/chain-half
python3 -B tools/armprobe/half.py >build/chain-half/unified.csv
cmp build/chain-half/unified.csv results/chain-half/unified.csv
python3 -B tools/armprobe/half_report.py --check --verify-inputs
```

## セル内の組を選ぶ

[16件の追加対照](../../results/chain-votes/README.md)は `ab2c0ca` の26方式。左の配置を決める種、係数と右の種を共通にし、同じセル内でどの2個を使うかを変える。4種類の相関で全被覆の形状を照合する。測定版で最初の2行、結果を収録した版で残りを実行する。

```sh
mkdir -p build/chain-votes
python3 -B tools/armprobe/product.py --cover vote-high vote-low >build/chain-votes/unified.csv
cmp build/chain-votes/unified.csv results/chain-votes/unified.csv
python3 -B tools/armprobe/cover_report.py --votes --check --verify-inputs
```

[66入力の測定](../../results/chain-cells/README.md)は `54bcab9` の `PMM1` bit 7を用いる。全列共通、16列単位、4列単位の3通りを自然順の記録と比べる。MNISTとChessを使用する。準備、右を作る積、積だけの順で計数する。右4列、内積長が4の倍数、両入力は整列済みである。セル単位の選択結果を2ビットに詰めて計数対象外でホストに返し、CSVの `codes` に展開して保存する。

```sh
mkdir -p build/chain-cells
python3 -B tools/armprobe/cells.py >build/chain-cells/unified.csv
cmp build/chain-cells/unified.csv results/chain-cells/unified.csv
python3 -B tools/armprobe/cell_report.py --check --verify-inputs
```

## 右の整列、固定長の位置、相対位置

[公開APIの費用](../../results/chain-pairs-aligned/README.md)・[位置を12ビットに固定した場合](../../results/chain-octets/README.md)・[基準位置から1バイトの範囲で束ねる場合](../../results/chain-frames/README.md)

以下の4方式の比較はいずれも1 vCPUの `raspi0` で実行した。各系列を2回起動して実行順を逆にし、仮想時計の設定も変える。全出力、左右の保持量と作業領域、計数値を突き合わせる。計測用のゲストが1回の起動で処理するのは1系列である。系列を足した件数を1巡として記録している。

| flags の反転ビットを除いた値 | 試験 | 測る処理 |
|---:|---|---|
| 256 | `local_pairs.py` | 左の準備、右の整形を含む1積。Dense、CSR、LocalChain、LocalPairs |
| 512 | `octets.py` | 左の準備、右の整形を含む積、右を再利用する積。元の語の4・8件展開、16・12ビットの位置 |
| 1024 | `frames.py` | 同じ3区間。元の語の8件展開、12ビットの位置、相対位置の4・8件展開 |
| 2048 | `base8.py` | 同じ3区間。12ビット、相対位置の8件展開、2つの12ビット列、前半の位置を8件64ビットにする版 |
| 4096 | [rightmost.py](rightmost.py) | 同じ3区間。元の語、固定8件、係数を交互にした版、連続の制約を外した版 |
| 8192 | [countdown.py](countdown.py) | 同じ3区間。残りを元の語で持つ版、先頭の相対位置を使う版 |
| 16384 | [entry.py](entry.py) | 同じ3区間。端数を扱う命令列の途中へ直接入る2方式。着地点を計測 |
| 32768 | [direct_entry.py](direct_entry.py) | 同じ3区間。先頭で2形式を選択。保持量、命令数、命令数に上限を設けた保持量を順に最適化 |
| 65536 | [factors.py](factors.py) | 右4列。各行の積と、同じ係数対が現れる行集合から作った部分和の積を2形式で比較 |
| 131072 | [gather.py](gather.py) | 右4列。上の4方式にA32で複数語をまとめて取り出して足す2方式を追加 |
| 262144 | [contest.py](contest.py) | 右4列、85入力。左の準備と右の変換を含む積を別々に測定。共有、参照の圧縮、行差、係数の種類、位置の符号を含む16方式 |
| 524288 | [scans.py](scans.py) | 右4列、90入力、13方式。連続する行の部分和を両方向にたどる方式と、位置の例外を符号内に入れる方式を検査 |
| 1048576 | [rebase.py](rebase.py) | 右4列、4入力、5方式。内積を複数区画に分けたときの行差の復元を比較 |
| 2097152 | [raw.py](raw.py) | 右4列、110入力、17方式。位置と係数を分ける場合と、4列の倍数の区間を詰める場合 |
| 4194304 | [joint.py](joint.py) | 123入力、17方式。共通係数、例外、連続区間の混在 |
| 8388608 | [scale.py](scale.py) | 28入力、17方式。係数をくくり出した位置列と、表または整数乗算で展開するマスク |
| 16777216 | [state.py](state.py) | 123入力、3方式。全く同じ混在の表現を作る探索の比較 |
| 33554432 | [cut.py](cut.py) | 47入力、25方式。同じ区画で同じ位置集合を持つ行の部分和を共有 |
| 67108864 | [share.py](share.py) | 51入力、33方式。位置の直接格納と共有、保存容量と論理読書き量を別々に最小化 |
| 134217728 | [lattice.py](lattice.py) | 51入力、12方式。分割の候補を減らし、記録そのものが変わらないことを検査 |
| 268435456 | [price.py](price.py) | 60入力、17方式。命令数の近似単価と選択後の実際の命令数を比較 |
| 536870912 | [screen.py](screen.py) | 34入力、7方式。探索前に仮想行を除外し、複数候補から1つだけを符号化 |
| 1073741824 | [offers.py](offers.py) | 41入力、19方式。行別単価の選択と予算を直接指定する方法 |
| 2147483648 | [bag.py](bag.py)、[bagdelta.py](bagdelta.py) | 50入力と端数10入力、各13方式。行内の係数順をそろえて共有 |
| 2147483650 | [mixbag.py](mixbag.py) | 60入力、15方式。部分和を使う項をグループごとに選択 |
| 2147483652 | [guard.py](guard.py) | 31入力、14方式。共有によって直接読む場合より容量や読み書きが増えるのを防ぐ |
| 2147483656 | [cursor.py](cursor.py) | 24入力、10方式。16ビット列の1本化と見出しの減算カウンタを分ける |
| 2147483664 | [cursorauto.py](cursorauto.py) | 同じ24入力の4方式で、実際の選択にかかった準備の命令を数える |

識別子は最下位ビットだけを除外し、残りの値全体で比較する。最後の5行は符号なし32ビットの上限側を使う。末尾に近い実験の `--timeout` は1回の起動ごとの実時間の上限であり、測定値には使わない。負荷が高く時間切れになれば上限を延ばして同じプログラムを再実行できる。

[離れた8件の検証](../../results/chain-rightmost/README.md)と入力の再生成では `python3 -B tools/armprobe/right_corpus.py --download` を事前に実行する。原ファイル4件を `build/rightmost-inputs` に置き、読み込む前にSHA-256を検査する。入力を使わない通常の `sh tools/armprobe/check.sh` には不要。

追加の公開データは次の手順で準備する。[手書き数字の出典と特徴列の選択](../../experiments/2026-12-25-mixbag.md)、[疎行列を追加する条件](../../experiments/2026-12-25-offers.md)も参照。左の係数は[接触の有無、回数、評価の違い](raw_sources.py)と、[対称疎行列の符号と非ゼロの違い](cut_sources.py)から作る。ネットワークにアクセスするのはデータを取得するときだけ。入力を再構成する際にも保存されている圧縮ファイルのSHA-256を検査する。

```sh
sh tools/college.sh
python3 -B tools/armprobe/raw_sources.py --download
python3 -B tools/armprobe/cut_sources.py --download
python3 -B tools/armprobe/cut_sources.py --offers --download
sh tools/optdigits.sh
python3 -B tools/armprobe/digit_sources.py --download
```

固定した版ごとにソースを別の場所へ取り出す。公開データはこのページの手順で `build` に準備する。下の例はリポジトリ直下で新しい作業ディレクトリを作り、計測したCSVをそのまま保存する。別のGoやQEMUを使った場合には命令数などが変わり得る。

```sh
set -e
root="$PWD"
mkdir -p build
work=$(mktemp -d "$root/build/replay-XXXXXX")
measure_at() {
    version=$1
    folder=$2
    driver=$3
    shift 3
    mkdir -p "$work/$folder/build"
    git archive "$version" -- '*.go' '*.s' '*.h' '*.c' '*.py' '*.json' go.mod go.sum | tar -x -C "$work/$folder"
    for f in t10k-images-idx3-ubyte.gz kr-vs-kp.data CollegeMsg.txt.gz optdigits.tes; do
        ln -s "$root/build/$f" "$work/$folder/build/$f"
    done
    case "$driver" in
        rightmost|countdown|entry|direct_entry|factors|gather|contest|scans|rebase|raw|joint|scale|state|cut|share|lattice|price|screen|offers|bag|bagdelta|mixbag|guard|cursor|cursorauto)
            ln -s "$root/build/rightmost-inputs" "$work/$folder/build/rightmost-inputs" ;;
    esac
    (cd "$work/$folder" && python3 -B "tools/armprobe/$driver.py" "$@") >"$work/$folder/unified.csv"
    case "$folder" in
        bagdelta) cmp "$work/$folder/unified.csv" results/chain-bag/delta.csv ;;
        cursor-adapter) cmp "$work/$folder/unified.csv" results/chain-cursor/adapter.csv ;;
        *) cmp "$work/$folder/unified.csv" "results/chain-$folder/unified.csv" ;;
    esac
}
measure_at dcdd51a pairs local_pairs
measure_at 041d407 pairs-direct local_pairs
measure_at 041d407 pairs-tiny local_pairs tiny
measure_at 8751998 pairs-aligned local_pairs
measure_at 8751998 pairs-tiny-aligned local_pairs tiny
measure_at 773b78e pairs-one local_pairs
measure_at 773b78e pairs-tiny-one local_pairs tiny
measure_at 77bd103 pairs-single local_pairs
measure_at 77bd103 pairs-tiny-single local_pairs tiny
measure_at b670bb7 octets octets
measure_at 4ea21ef frames frames
measure_at 14d4b52 frames-direct frames
measure_at 6c0754c base8 base8
measure_at ff3f6b6 rightmost rightmost
measure_at 2f21968 countdown countdown
measure_at d7fcde4 entry entry
measure_at 0c15964 direct-entry direct_entry
measure_at c796eb4 factors factors
measure_at e8505fc gather gather
measure_at fa58b31 contest contest --timeout 5400
measure_at 39ec02d scans scans --timeout 5400
measure_at 39ec02d rebase rebase --timeout 600
measure_at 596ca2d raw raw --timeout 5400
measure_at dd6ef63 joint joint --timeout 5400
measure_at f0a446e scale scale --timeout 5400
measure_at 07fb50c state state --timeout 5400
measure_at 12d7119 cut cut --timeout 5400
measure_at 5ef39dd share share --timeout 5400
measure_at a6c2425 lattice lattice --timeout 5400
measure_at b1e2d7a price price --timeout 14400
measure_at 9b27b50 screen screen --timeout 14400
measure_at 2bb11fc offers offers --timeout 14400
measure_at 498e20a bag bag --timeout 14400
measure_at b3e29c0 bagdelta bagdelta --timeout 5400
measure_at 11ed358 mixbag mixbag --timeout 14400
measure_at 569aeec guard guard --timeout 14400
measure_at 560ae43 cursor-adapter cursor --timeout 14400
measure_at ee16393 cursor cursor --timeout 14400
measure_at ef0a701 cursorauto cursorauto --timeout 14400
sh tools/armprobe/check.sh --verify-inputs
```

`pairs_delta.py` は最初に左の準備だけを変え、次に右の整列だけを変えた差を計算する。`one_cell.py` は小さい条件を別に比較する。`octet_report.py`、`frame_report.py`、[`base8_report.py`](base8_report.py) は1組当たりの命令と読み書きの差も検算する。`frame_packing.py` は圧縮後の語と積のカウンタを照合し、準備中に確保した累計を比較する。上の最後のコマンドは記録済みの生データと入力データからの照合だけを行い、QEMUを再起動しない。
