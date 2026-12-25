# 同じ入力でARMv6の命令とM2の時間を調べる手順

符号付き8ビット同士の行列積を、右が4列、結果が32ビット整数の条件で比較する。左は固定し、右は毎回渡す。研究用のビルドタグを使うため、これらの方式がライブラリの既定の選択に入ることはない。

## 記録の構成

| 実験 | ソース | 入力 | ARMv6の方式数 | M2の方式数 | M2の全バッチ |
|---|---|---:|---:|---:|---:|
| [共通比較](../experiments/2026-12-25-contest.md) | `fa58b31` | 85 | 16 | 25 | 102,000 |
| [走査と位置の例外](../experiments/2026-12-25-scan-controls.md) | `39ec02d` | 90 | 13 | 14 | 60,480 |
| [区画間の合算](ROW_ROUTE.md) | `39ec02d` | 4 | 5 | 6 | 1,152 |

同じ入力が複数の実験に入っている。走査の90件は共通85件に境界用の5件を加えたもので、合算の1件目も共通85件のうちの1件。公開データは [MNIST・Chess の入力](../tools/armprobe/README.md) と、[疎行列・グラフ4件の変換](../tools/armprobe/right_corpus.py)を使う。四つの群は既知66件、追加の公開4件、共有構造の人工12件、部分的に共有する人工3件。ファイル中の `heldout` は元の試験時の名称で、今回の設計前に値を見ている。人工入力の成績を実データでの期待値とは扱わない。

[全く同じ方式名を両環境で使う準備処理](../internal/method4/plan.go)に加え、M2の [3バイトCSR](../cmd/chainbench/contest_arm64.go) を使う。右表の配置にはCPUごとの差がある。例えば、部分和を作ってから読み出す共通試験で、内積長を16の倍数に切り上げた値を K とする。作業領域はARMv6で 8K+16d バイト、M2で 4K+16d バイト。ここで d は部分和の個数。左の配列と積の作業配列は別記し、合計を比較する。元の左は準備後に破棄できると仮定し、入力の右、出力、コード、構造体、スタック、確保単位への丸め、左の変換中のピークはこの合計に含めない。

## 再集計

リポジトリ直下で実行する。1行目はPythonと保存済みのCSVだけを使い、新たな計測やダウンロードを行わない。2行目は公開入力のローカルコピーとGoを使って、元の行列からの照合も行う。後者では参照の走査に対して[全ての始点を試す別の計算](../tools/scan_oracle.py)を実行し、5方式の個別の研究とも照合する。検証時はPython 3.15.3、Go 1.27.5。

```sh
sh tools/contest_check.sh
sh tools/contest_check.sh --verify-inputs
```

[QEMUでの測定手順](../tools/armprobe/README.md)に、使用した版ごとにソースを取り出すコマンドを示した。QEMU 11.1.2 の `raspi0`、1 vCPU。1巡の左準備と積のカウンタを `unified.csv` に保存し、もう1巡が全て一致した場合のみ使用する。SDや実機は不要。

- [ARM集計](../tools/contest_arm.py)は入力のハッシュ、全方式、2段階、作業領域と出力へのアクセス量、カウンタの整合性を照合する。`summary.csv` は絶対値、`totals.csv` は候補÷対照。1より小さいと命令やバイトが減る。
- `reuse.csv` の `sustained_from` は、左準備＋n回の積で、候補の命令数が以後ずっと対照以下になる最初の正整数 n。1積の命令数が多ければ、たとえ初回だけ有利でも `never` とする。
- 16 KiBのキャッシュモデルは各段階の開始時に空にする。M2の時間は同じ配列を繰り返す。両者から機種間の速度や単一命令の所要時間を推定しない。

## M2での再計測

使用した環境はApple M2、メモリ24 GiB、macOS 26.5.1、Goのdarwin/arm64版。Pコア・EコアのデータL1はそれぞれ128 KiB・64 KiB。1本のOSスレッドへ測定ループを固定し、GOMAXPROCS=1とした。物理コアの選択、動作周波数の固定はしていない。右辺の変換が必要な方式は毎回その変換を含む。左の準備、ファイル転送、正解の確認は計時外。同じ右のデータを繰り返すので、新しい内容を毎回外部から読む速度は分からない。

再実行にはmacOS/arm64とSDOT対応CPUを使う。[入力の取得](../tools/armprobe/README.md)のうちこの3実験に必要なのはMNIST、Chess、`right_corpus.py --download` の4ファイルである。データは他の比較にも使うためダウンロード済みなら再取得は不要。以下は別のディレクトリを毎回作り、既存の測定結果を残す。同時に別のベンチマークやQEMUを実行しない。

```sh
set -e
mkdir -p build
work=$(mktemp -d "$PWD/build/compare-XXXXXX")
for rev in fa58b31 39ec02d; do
    mkdir "$work/$rev"
    git archive "$rev" -- '*.go' '*.s' '*.h' '*.c' '*.json' go.mod go.sum | tar -x -C "$work/$rev"
    (cd "$work/$rev" && go build -buildvcs=false -trimpath -tags chainbench -o "$work/bench-$rev" ./cmd/chainbench)
done
python3 -B tools/factor_inputs.py
for mode in contest scans rebase; do
    case "$mode" in
        contest) rev=fa58b31 ;;
        scans|rebase) rev=39ec02d ;;
    esac
    python3 -B tools/contest_native.py --program "$work/bench-$rev" --mode "$mode" --dir "$work/$mode" --run
done
for mode in contest scans rebase; do
    python3 -B tools/contest_native_report.py --mode "$mode" --dir "$work/$mode"
done
python3 -B tools/contest_budget.py --native --dir "$work/contest"
python3 -B tools/contest_budget.py --native --extended --dir "$work/contest"
```

[測定器](../tools/contest_native.py)は事前に全出力と計画の容量を検査する。計測前後で実行ファイルのSHA-256を確認し、`program.sha256` に残す。環境やコンパイラが変われば実行ファイルのハッシュや時間が変わり得る。`plan.csv` に入力の順序と方式の順序を決めるシード、`raw.csv.gz` に全観測値を残す。

### 速度比と負荷の確認

[実行の順序](../internal/single/single.go)は4巡。1巡で1入力につき1プロセス。1プロセスで6組、それぞれの組で全方式を異なる乱数順とその逆で1回ずつ測る。バッチの反復数は方式ごとに目標5 msへ合わせ、同じプロセス内で固定。各バッチの前後に共通の96角FP32積を目標2 msで実行する。計測中に別のプロセスがCPUを使用しても、対象のスレッドのCPU時間にはその待ち時間は入らない。物理コアの変更や動作周波数による影響は残り得る。

1. [集計](../tools/contest_native_report.py)は同じ組の正逆の1積あたりの時間から幾何平均を求め、対照÷候補を計算する。**M2の速度比は1より大きいと高速。** 組ごとの比の中央値を取り、群ではさらに入力を等重みで中央値にする。時刻の順序、正逆の対応、入力・正解のハッシュ、方式、反復数、バイト数を照合する。
2. 主値は各入力の24組全て。壁時計に対するプロセス・スレッドのCPU時間がどちらも±5%以内で、比較する2方式×正逆の4バッチを挟む8回の基準計算の最大÷最小が1.10以下ならその組を合格とする。12組以上で全4巡に合格組があれば、負荷を確認した中央値にも十分な標本があるとして `enough=1`。2%・1.05の厳しい条件も併記。合格した観測だけを主値に置き換えない。
3. `timings.csv` に1積の所要時間、`comparisons.csv` に入力ごとの比較、`totals.csv` に群別の値を収録する。時間の中央値どうしの比と、組ごとの比の中央値は一般に違う。`sensitivity.csv` では基準計算で時間を補正した場合、1巡を外した場合、1入力を外した場合を調べる。
4. 共通85件の [容量別の集計](../tools/contest_budget.py) には[事前に定めた基準](../experiments/2026-12-25-memory-controls.md)を使う。どの基準も容量に収まらないときは比較から外す。M2の `strong` は全組と合格組の中央値で1.05以上、全巡が1超、`enough=1`。`beats_all` は範囲の全基準にそれを満たす場合。測定後に選んだ最速の比較元と、事前に実装した実行時の選択方法は区別する。
