# 同じ入力でARMv6の命令とM2の時間を調べる手順

符号付き8ビット同士の行列積を、右が4列、結果が32ビット整数の条件で比較する。左は固定し、右は毎回渡す。研究用のビルドタグを使うため、これらの方式がライブラリの既定の選択に入ることはない。

## よく使われるベンチマークとの関係

| 何を測りたいか | 代表例 | 今回との関係 |
|---|---|---|
| 密な行列どうしを掛ける | BLASの [GEMM](https://netlib.org/blas/sgemm.f) | 演算の仕様。掲載した `dense` は同じ寸法・整数精度で比べるための実装。リンク先の単精度SGEMMの速度とは別 |
| 連立一次方程式を解く | [HPL](https://netlib.org/benchmark/hpl/)（[TOP500のLINPACK](https://www.top500.org/project/linpack/)） | 倍精度で密な連立一次方程式を解く。単独の行列積とは測る範囲が異なる |
| 疎な問題で共役勾配法を反復する | [HPCG 3.1](https://raw.githubusercontent.com/hpcg-benchmark/hpcg/master/README.md) | 準備時間を500回に配分する考え方を[追加の集計](../results/chain-reuse-intervals/README.md)で参考にした |
| 疎な行列と密な行列を掛ける | [SpMM-Bench](https://ieeexplore.ieee.org/abstract/document/11106104) | COO、CSR、ELLPACK、BCSRなどを比較する。今回の問題に近い。右が1列ならSpMV、ここでは4列なのでSpMM |
| どの行列を使うか | [SuiteSparse Matrix Collection](https://sparse.tamu.edu/about) | 実際の問題に由来する入力の集まり。[パターン2件](../tools/armprobe/right_corpus.py)と[実数行列9件から作る二値・符号の入力](../tools/armprobe/cut_sources.py)に使用 |

ここでの測定器はリポジトリ内のもの。これらのベンチマークの公式スコアは出していない。行列の形が同じでも、要素の型、ゼロを飛ばす規則、右の列数、両辺を並べ替える時間の扱いが違えば、時間の比をそのまま使えない。特に、CSRの対照も今回の整数演算に合わせて実装している。外部のライブラリに対する速度比の主張は含まない。

## 記録の構成

| 実験 | ソース | 入力 | ARMv6の方式数 | M2の方式数 | M2の全バッチ |
|---|---|---:|---:|---:|---:|
| [共通比較](../experiments/2026-12-25-contest.md) | `fa58b31` | 85 | [16](../results/chain-contest/README.md) | [25](../results/chain-contest-native/README.md) | 102,000 |
| [走査と位置の例外](../experiments/2026-12-25-scan-controls.md) | `39ec02d` | 90 | [13](../results/chain-scans/README.md) | [14](../results/chain-scans-native/README.md) | 60,480 |
| [区画間の合算](../experiments/2026-12-25-rebase-repeat.md) | `39ec02d` | 4 | [5](../results/chain-rebase/README.md) | [6](../results/chain-rebase-native/README.md) | 1,152 |
| [頻出値と連続区間を使う](../experiments/2026-12-25-raw.md) | `596ca2d` | 110 | [17](../results/chain-raw/README.md) | [20](../results/chain-raw-native/README.md) | 105,600 |
| [例外と連続区間を同じ行で使う](../experiments/2026-12-25-joint.md) | `dd6ef63` | 123 | [17](../results/chain-joint/README.md) | [20](../results/chain-joint-native/README.md) | 118,080 |
| [同じ係数を行ごとにくくる](../experiments/2026-12-25-scale.md) | `f0a446e` | 28 | [17](../results/chain-scale/README.md) | [20](../results/chain-scale-native/README.md) | 26,880 |
| [列の区画ごとに部分和を作る](../experiments/2026-12-25-cut.md) | `12d7119` | 47 | [25](../results/chain-cut/README.md) | [28](../results/chain-cut-native/README.md) | 63,168 |
| [区画ごとに共有と直接加算を選ぶ](../experiments/2026-12-25-share.md) | `5ef39dd` | 51 | [33](../results/chain-share/README.md) | [36](../results/chain-share-native/README.md) | 88,128 |
| [容量とアクセスに異なる重みを置く](../experiments/2026-12-25-price.md) | `b1e2d7a` | 60 | [17](../results/chain-price/README.md) | [20](../results/chain-price-native/README.md) | 57,600 |
| [行数も含めて共有の候補を選ぶ](../experiments/2026-12-25-offers.md) | `2bb11fc` | 41 | [19](../results/chain-offers/README.md) | [22](../results/chain-offers-native/README.md) | 43,296 |
| [係数の個数表が同じ行をまとめる](../experiments/2026-12-25-bag.md) | `498e20a` | 50 | [13](../results/chain-bag/README.md) | [16](../results/chain-bag-native/README.md) | 38,400 |
| [一つの行の一部だけを連長で読む](../experiments/2026-12-25-mixbag.md) | `11ed358` | 60 | [15](../results/chain-mixbag/README.md) | [20](../results/chain-mixbag-native/README.md) | 57,600 |

12実験で延べ749入力。寸法と入力・出力のハッシュまで同じものをまとめると209通りで、169通りは複数の実験で使用した。これらは独立標本の個数を意味しない。表の分はARMv6の1巡で13,194積・44,475,248個の出力、M2の事前検査で15,883積・53,737,464個の出力。M2の時間は762,384バッチで測った。[同じ種・同じ順での合算の再測定](../experiments/2026-12-25-rebase-repeat.md)の1,152バッチと[時刻検査で棄却した原本](../experiments/2026-12-26-raw-clock.md)の105,600バッチはこの集計の外に置く。

後から、次の2実験を独立に計画した。前の12実験に固定した反復検査と優劣の向きの集計には加えない。

| 追試 | ソース | 入力 | ARMv6の方式数 | M2の方式数 | M2の全バッチ |
|---|---|---:|---:|---:|---:|
| [共有に使える容量と読み書き](../experiments/2026-12-25-guard.md) | `569aeec` | 31 | [14](../results/chain-guard/README.md) | [17](../results/chain-guard-native/README.md) | 25,296 |
| [1本の索引列](../experiments/2026-12-25-cursor.md) | `ee16393` | 24 | [10](../results/chain-cursor/README.md) | [11](../results/chain-cursor-native/README.md) | 12,672 |

[追試2件を含む14実験](../results/chain-study-counts.csv)は延べ804入力、異なる問題は232通り、うち175通りが複数実験に出現する。ARMv6は1巡で13,868積・46,894,728出力、M2は16,674積・56,558,220出力を検査し、800,352バッチを計時した。[入力数の検算](../tools/study_counts.py)では同じ寸法と同じ左右の入力・出力を1件とした。命令数や時間の中央値を出す際は、実験、入力の種類、比較元を明示した。合算の測り直しに加え、[Goの呼び出しが1段多い版](../results/chain-cursor/adapter.csv)（`560ae43`）もこの個数から外した。さらに[自動選択の費用](../results/chain-cursorauto/README.md)（`ef0a701`）は同じ24入力×4方式の別記録で、14実験に重複して加算しない。

次はQEMUでの追加検査。圧縮される表現を変えずに準備の命令を比較する[有限状態](../results/chain-state/README.md)（`07fb50c`）、[区切り位置の削減](../results/chain-lattice/README.md)（`a6c2425`）、[位置集合の事前判定](../results/chain-screen/README.md)（`9b27b50`）、および[端数だけを変える試験](../results/chain-bag/tails.csv)（`b3e29c0`）を実施した。圧縮結果を保つ組では、積の出力と命令の一致を確認した。事前判定のうち `share-cert` だけは候補を変えるので、積の命令と準備の回収も比較する。

走査の90件は共通85件に境界用の5件を加えたもので、合算の1件目も共通85件のうちの1件。この3実験の公開データは [MNIST・Chess の入力](../tools/armprobe/README.md) と、[疎行列・グラフ4件の変換](../tools/armprobe/right_corpus.py)を使う。共通の四つの群は既知66件、追加の公開4件、共有構造の人工12件、部分的に共有する人工3件。ファイル中の `heldout` は元の試験時の名称で、今回の設計前に値を見ている。人工入力の成績を実データでの期待値とは扱わない。

[全く同じ方式名を両環境で使う準備処理](../internal/method4/plan.go)に加え、M2の [3バイトCSR](../cmd/chainbench/contest_arm64.go) を使う。右表の配置にはCPUごとの差がある。例えば、部分和を作ってから読み出す共通試験で、内積長を16の倍数に切り上げた値を K とする。作業領域はARMv6で 8K+16d バイト、M2で 4K+16d バイト。ここで d は部分和の個数。左の配列と積の作業配列は別記し、合計を比較する。元の左は準備後に破棄できると仮定し、入力の右、出力、コード、構造体、スタック、確保単位への丸め、左の変換中のピークはこの合計に含めない。

## 再集計

リポジトリ直下で実行する。1行目はPythonとリポジトリ内の記録だけを使い、新たな計測やダウンロードを行わない。2行目は公開入力のローカルコピーとGoを使って、元の行列からの照合も行う。後者では参照の走査に対して[全ての始点を試す別の計算](../tools/scan_oracle.py)を実行し、5方式の個別の研究とも照合する。検証時はPython 3.15.3、Go 1.27.5。

```sh
sh tools/contest_check.sh
sh tools/contest_check.sh --verify-inputs
```

[QEMUでの測定手順](../tools/armprobe/README.md)に、使用した版ごとにソースを取り出すコマンドを示した。QEMU 11.1.2 の `raspi0`、1 vCPU。1巡の左準備と積のカウンタを `unified.csv` に保存し、もう1巡が全て一致した場合のみ使用する。SDや実機は不要。

- [ARM集計](../tools/contest_arm.py)は入力のハッシュ、全方式、2段階、作業領域と出力へのアクセス量、カウンタの整合性を照合する。`summary.csv` は絶対値、`totals.csv` は候補÷対照。1より小さいと命令やバイトが減る。一方、容量制限を調べる `budget.csv` における `open_ratio`、`capped_ratio` は対照÷候補なので、1より大きいと候補が少ない命令で済む。
- `reuse.csv` の `sustained_from` は、左準備＋n回の積で、候補の命令数が以後ずっと対照以下になる最初の正整数 n。1積の命令数が多ければ、たとえ初回だけ有利でも `never` とする。
- 16 KiBのキャッシュモデルは各段階の開始時に空にする。M2の時間は同じ配列を繰り返す。両者から機種間の速度や単一命令の所要時間を推定しない。

## M2での再計測

使用した環境はApple M2、メモリ24 GiB、macOS 26.5.1、Goのdarwin/arm64版。Pコア・EコアのデータL1はそれぞれ128 KiB・64 KiB。1本のOSスレッドへ測定ループを固定し、GOMAXPROCS=1とした。物理コアの選択、動作周波数の固定はしていない。右辺の変換が必要な方式は毎回その変換を含む。左の準備、ファイル転送、正解の確認は計時外。同じ右のデータを繰り返すので、新しい内容を毎回外部から読む速度は分からない。

再実行にはmacOS/arm64とSDOT対応CPUを使う。[入力の取得](../tools/armprobe/README.md)でMNIST、Chess、`right_corpus.py --download` の4ファイル、CollegeMsg、Bitcoin OTC、HBの2群、手書き数字3種を事前に保存しておく。データ取得は試行に含めない。以下は毎回空の作業用ディレクトリを作り、既存の測定結果を残す。ソースの取り出しには各コミットを含む履歴が必要。計時中はほかの検査・計測やQEMUを実行しない。まず実行ファイルを13本作る。走査と合算は同じものを使う。

```sh
set -eu
mkdir -p build
work=$(mktemp -d "$PWD/build/compare-XXXXXX")
echo "$work"
for item in contest=fa58b31 scan=39ec02d raw=596ca2d joint=dd6ef63 scale=f0a446e cut=12d7119 share=5ef39dd price=b1e2d7a offers=2bb11fc bag=498e20a mixbag=11ed358 guard=569aeec cursor=ee16393; do
    rev=${item#*=}
    name=${item%=*}
    mkdir "$work/src-$name"
    git archive "$rev" -- '*.go' '*.s' '*.h' '*.c' '*.json' go.mod go.sum | tar -x -C "$work/src-$name"
    (cd "$work/src-$name" && go build -buildvcs=false -trimpath -tags chainbench -o "$work/$name-pinned" ./cmd/chainbench)
done
```

同じシェルで次を実行する。これは14実験と再検査をまとめて再現する手順。保存した測定では、最初の3実験を終え、残り11実験の前に合算を再検査した。さらに4番目に測った `raw` の初回が時刻順の検査で停止したため、[再計測の条件を記録して](../experiments/2026-12-26-raw-clock.md)、全110入力を最後に測り直した。ここでは採用した記録の実行順を示す。

```sh
python3 -B tools/factor_inputs.py
studies="contest scans rebase joint scale cut share price offers bag mixbag guard cursor raw"
for mode in $studies; do
    case "$mode" in
        scans|rebase) name=scan ;;
        *) name="$mode" ;;
    esac
    python3 -B tools/contest_native.py --program "$work/$name-pinned" --mode "$mode" --dir "$work/$mode" --run
    if [ "$mode" = rebase ]; then
        python3 -B tools/contest_native.py --program "$work/scan-pinned" --mode rebase --dir "$work/repeat" --run
    fi
done
for mode in $studies; do
    python3 -B tools/contest_native_report.py --mode "$mode" --dir "$work/$mode"
    case "$mode" in
        scans|rebase) ;;
        *) python3 -B tools/contest_budget.py --native --mode "$mode" --dir "$work/$mode" ;;
    esac
done
python3 -B tools/contest_budget.py --native --extended --dir "$work/contest"
python3 -B tools/contest_native_report.py --mode rebase --dir "$work/repeat"
```

[測定器](../tools/contest_native.py)は事前に全出力と計画の容量を検査する。計測前後で実行ファイルのSHA-256を確認し、`program.sha256` に残す。環境やコンパイラが変われば実行ファイルのハッシュや時間が変わり得る。`plan.csv` に入力の順序と方式の順序を決めるシード、`raw.csv.gz` に全観測値を残す。

### 速度比と負荷の確認

[実行の順序](../internal/single/single.go)は4巡。1巡で1入力につき1プロセス。1プロセスで6組、それぞれの組で全方式を異なる乱数順とその逆で1回ずつ測る。バッチの反復数は方式ごとに目標5 msへ合わせ、同じプロセス内で固定。各バッチの前後に共通の96角FP32積を目標2 msで実行する。計測中に別のプロセスがCPUを使用しても、対象のスレッドのCPU時間にはその待ち時間は入らない。物理コアの変更や動作周波数による影響は残り得る。

[計時区間と負荷の検査](../results/chain-timing-windows.csv)で、採用した14実験と合算の再検査について、あるバッチの開始時刻とその所要時間が次のバッチの開始に重ならないことをマイクロ秒まで照合する。`first_start` と `last_start` はUTCで最初と最後の積のバッチを開始した時刻。ウォームアップと検算、他のアプリの利用状況は含まない。`cpu_outside_5` と `thread_outside_5` はプロセスとスレッドのCPU時間が壁時計の±5%を外れた数、`probe_over_110` は直前・直後の基準計算の時間が1.10倍を超えて開いた数、`any_flag` は一つでも該当した数。以下の組ごとの判定とは集計の単位が違う。[検査コード](../tools/timing_windows.py)に `--check --binaries "$work"` を渡すと、各バイナリも保存したハッシュに照らして検査できる。

[時刻順を満たさなかった原本](../results/chain-raw-native/rejected-clock/raw.csv.gz)は上の集計に含めない。ここだけは105,600バッチ全体を棄却した。全てを保存し、実行ファイルと順序が再計測時と同じであること、元の検査で失敗すること、逆行した2バッチを同定できることを同じコマンドで確認する。この時刻順の異常は、基準計算の所要時間の変動やスレッドの待ち時間とは別に扱った。採用した801,504バッチの中で、プロセスのCPU時間の基準を外れたのは1,285、スレッドで1,322、直前直後の比で10,253、どれかを満たさなかったのは10,731だった。これらも全組の主値に含める。

1. [集計](../tools/contest_native_report.py)は同じ組の正逆の1積あたりの時間から幾何平均を求め、対照÷候補を計算する。**M2の速度比は1より大きいと高速。** 組ごとの比の中央値を取り、群ではさらに入力を等重みで中央値にする。時刻の順序、正逆の対応、入力・正解のハッシュ、方式、反復数、バイト数を照合する。
2. 主値は各入力の24組全て。壁時計に対するプロセス・スレッドのCPU時間がどちらも±5%以内で、比較する2方式×正逆の4バッチを挟む8回の基準計算の最大÷最小が1.10以下ならその組を合格とする。12組以上で全4巡に合格組があれば、負荷を確認した中央値にも十分な標本があるとして `enough=1`。2%・1.05の厳しい条件も併記。合格した観測だけを主値に置き換えない。
3. `timings.csv` に1積の所要時間、`comparisons.csv` に入力ごとの比較、`totals.csv` に群別の値を収録する。時間の中央値どうしの比と、組ごとの比の中央値は一般に違う。`sensitivity.csv` では基準計算で時間を補正した場合、1巡を外した場合、1入力を外した場合を調べる。
4. 共通85件の [容量別の集計](../tools/contest_budget.py) には[事前に定めた基準](../experiments/2026-12-25-memory-controls.md)を使う。どの基準も容量に収まらないときは比較から外す。M2の `strong` は全組と合格組の中央値で1.05以上、全巡が1超、`enough=1`。`beats_all` は範囲の全基準にそれを満たす場合。測定後に選んだ最速の比較元と、事前に実装した実行時の選択方法は区別する。
5. ほかの実験の容量比較も、各実験で先に定めた対照に同じ手順を適用する。候補と同じか少ない配列で済む対照がないときは `under_all=1` とし、条件つきの勝敗を `NA` にする。左の準備を含めた回収点はQEMUの命令数に基づく。これをM2の損益分岐回数には転用できない。
6. [繰り返しの検査](../results/chain-repeat/README.md)は、[指定した14組](../experiments/2026-12-25-repeated-controls.md)について同一の問題を複数の実験で見つけ、各実験で独立に求めた速度比の範囲を調べる。別の実行ファイルにまたがる所要時間を直接は割らない。候補と対照が同じ順で並んでいない実験でも、同じ実験内で正逆をまとめてから比べられる。
7. [ARMv6とM2の優劣の向き](../results/chain-portability/README.md)は[先に組を指定した](../experiments/2026-12-25-portability.md)別の集計。既に時間を見た実験には `prior=1` と記した。時間は逆向きにも全組を元から計算し、全4巡と負荷条件を確認する。方向がそろっても、QEMUの命令比から実機の時間比は推定しない。

### 容量をそろえた表の読み方

各実験の表では、事前に指定した対照の中から、入力ごとに1積の所要時間の中央値が最小のものを選ぶ。同じ時間なら合計容量が小さいもの、さらに同じなら方式名の順を使う。選んだ後に時間を同じ組で割った比が `open_ratio`。入力ごとの速度比の中央値を「速度比」、1倍超の件数を「勝」、全対照に上記4の条件を満たした件数を「安定」とした。この最後の判定では最速の対照との比較だけに絞らない。

容量は圧縮済みの左と積の作業配列の合計。「最小未満」は候補の合計が全対照の合計をそれぞれ下回る件数。候補と同じか少ない容量だけで比べるときには対象外になる。残りの入力ごとに、容量内で最速の対照を改めて選ぶと `capped_ratio` になる。例えば10件のうち3件で比較相手がなく、残りのうち2件で容量内の全対照に安定して勝てば、表の最後の欄は 2 / 7 とする。制限のない場合にどの対照が勝ったかはこの分母に影響しない。

表に含める入力の範囲は実験ごとに異なる。空行、最大の添字、区切りの直前と直後など、正しさを検査するための例も対象に含めている。同じ入力に対し複数の候補が同時に条件を満たし得る。行ごとの勝ち数の和から、実用上高速になる行列の割合を推定することはできない。
