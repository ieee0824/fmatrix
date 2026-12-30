# 入力をまとめると得点の計算は速くなるか

[対象と計算法](../../docs/WEIGHT_PROGRAMS.md) ・ [事前の条件](../../experiments/2026-12-29-weight-program.md) ・ [正解数と予測の照合](check.txt) ・ [全比較](summary.csv) ・ [計測器](../../tools/weightaudit/measure.go)

対象は[λMの48バイト版](https://github.com/Gabfuwak/lambda-m/commit/bb0a6a674c2f5fc9f206421bfd073004d4244909)。28×28の画像1万枚から47特徴を作り、47行10列の係数行列を掛けて最小得点の数字を答える。出力は全方式で同じ1万バイト。[32バイト版](https://x.com/PrateekVJoshi/status/2137722802421842348)の時間と精度はこの実験では測れていない。

**係数を毎回作る場合には、36種類にまとめると得点計算が1.176倍と1.185倍になった。** ただし、この2方式とも3,760バイトの係数を保持して通常の行列積を行う `dense` より時間がかかった。画像を読むところからの総時間では、まとめる効果は確認できなかった。

## 条件と数字の読み方

Apple M2、Go 1.27.5、darwin/arm64 v8.0、GOMAXPROCS=1で同じOSスレッドに固定した。物理コアは指定できない。`score` は事前に取り出した特徴から得点、最小位置の決定、保存まで。`image` は画像配列からの特徴抽出も含む。入力のファイル読込み、プログラムの解析、展開した表の初回準備は計時外。表を持たず毎回作る方式では、その計算は計時内。

各試行は1万枚を同じ順番で処理。方法の順番を変えてから逆順で繰り返す。各対で順逆の時間の幾何平均を取り、対照を候補で割った比の中央値を報告する。時間は1万枚あたりの中央値で、時間同士の比とは多少ずれる。`duplicate` と `dense` は同じ関数。全対を残し、前後の参照計算に10%超の変化がある場合などを印付きとする。[集計器](../../tools/single.py)の安定対は、さらにスレッド時間と参照計算の全体の中央値からのずれも検査したものである。

### 負荷確認を4 msにした4系列

[1](run1.csv) ・ [2](run2.csv) ・ [3](run3.csv) ・ [4](run4.csv)。各系列で順逆8対。`score` の `compact/stream` は全対で1.1559〜1.1808倍の系列中央値を得たが、安定対は順に0、1、1、0対。`grouped/dense` も安定対が1〜2対で、この4系列での判定は保留とした。

### 負荷確認を50 msにした2系列

[1](long1.csv) ・ [2](long2.csv)。各系列で順逆12対。`compact/stream` の得点で安定対が9対と12対残り、安定対での比も1.1742と1.1852になった。一方、展開済みの `grouped/dense` の得点は1.0425、1.0302で、どちらも5%に届かなかった。`image` では基準関数の一部の測定に大きな遅れがあり、同一関数同士の比でも最大1.55まで振れた。これも削除していない。

| 区間 | 順序の種 | 候補/対照 | 候補 ms | 比 | 最小 | 最大 | 印なし | 安定 | 安定対の比 | 判定 |
|---|---:|---|---:|---:|---:|---:|---:|---:|---:|---|
| score | 753001 | `compact/dense` | 3.300 | 0.7017 | 0.6860 | 0.7376 | 9 | 8 | 0.7034 | slower |
| score | 753001 | `duplicate/dense` | 2.301 | 1.0073 | 0.9677 | 1.0587 | 10 | 9 | 1.0070 | mixed |
| score | 753001 | `grouped/dense` | 2.229 | 1.0425 | 0.9987 | 1.1018 | 12 | 11 | 1.0400 | mixed |
| score | 753001 | `indexed/dense` | 2.566 | 0.8998 | 0.8765 | 0.9682 | 12 | 11 | 0.8991 | slower |
| score | 753001 | `stream/dense` | 3.895 | 0.5934 | 0.5714 | 0.6424 | 12 | 11 | 0.5927 | slower |
| score | 753001 | `compact/stream` | 3.300 | 1.1760 | 1.1481 | 1.2439 | 9 | 9 | 1.1742 | faster |
| image | 753002 | `compact/dense` | 98.247 | 0.9936 | 0.9682 | 1.0609 | 11 | 11 | 0.9925 | mixed |
| image | 753002 | `duplicate/dense` | 97.721 | 0.9972 | 0.9710 | 1.0567 | 11 | 11 | 0.9979 | mixed |
| image | 753002 | `grouped/dense` | 98.264 | 0.9915 | 0.9646 | 1.0853 | 11 | 11 | 0.9879 | mixed |
| image | 753002 | `indexed/dense` | 97.925 | 1.0025 | 0.9559 | 1.0542 | 11 | 11 | 1.0027 | mixed |
| image | 753002 | `stream/dense` | 99.812 | 0.9891 | 0.9430 | 1.0321 | 10 | 10 | 0.9891 | mixed |
| image | 753002 | `compact/stream` | 98.247 | 1.0046 | 0.9631 | 1.0703 | 11 | 11 | 1.0048 | mixed |
| score | 753003 | `compact/dense` | 3.256 | 0.6967 | 0.6646 | 0.7205 | 12 | 12 | 0.6967 | slower |
| score | 753003 | `duplicate/dense` | 2.279 | 1.0044 | 0.9424 | 1.0313 | 11 | 11 | 1.0073 | mixed |
| score | 753003 | `grouped/dense` | 2.186 | 1.0302 | 0.9962 | 1.0619 | 12 | 12 | 1.0302 | mixed |
| score | 753003 | `indexed/dense` | 2.509 | 0.9057 | 0.8671 | 0.9236 | 10 | 10 | 0.9086 | slower |
| score | 753003 | `stream/dense` | 3.806 | 0.5968 | 0.5749 | 0.6009 | 12 | 12 | 0.5968 | slower |
| score | 753003 | `compact/stream` | 3.256 | 1.1852 | 1.1142 | 1.2169 | 12 | 12 | 1.1852 | faster |
| image | 753004 | `compact/dense` | 97.763 | 0.9865 | 0.9561 | 1.5579 | 11 | 11 | 0.9826 | mixed |
| image | 753004 | `duplicate/dense` | 97.802 | 0.9870 | 0.9648 | 1.5507 | 9 | 9 | 0.9852 | mixed |
| image | 753004 | `grouped/dense` | 96.908 | 1.0023 | 0.9760 | 1.5426 | 11 | 10 | 0.9980 | mixed |
| image | 753004 | `indexed/dense` | 96.924 | 0.9961 | 0.9681 | 1.5707 | 11 | 11 | 0.9942 | mixed |
| image | 753004 | `stream/dense` | 97.959 | 0.9851 | 0.9735 | 1.5213 | 11 | 11 | 0.9847 | mixed |
| image | 753004 | `compact/stream` | 97.763 | 0.9999 | 0.9676 | 1.0311 | 12 | 12 | 0.9999 | mixed |

`mixed` は一貫した5%以上の差を認めない。`faster`、`slower` はその系列の全対と印なしの対での条件を満たした。結論には両系列で同じ判定かつ安定対と同一関数の対照の条件も課した。

## 再集計と再測定

```sh
python3 -B tools/weight_report.py --check
go build -o build/weightaudit ./tools/weightaudit
GOMAXPROCS=1 build/weightaudit -bench 752901 > build/short-trial.csv
GOMAXPROCS=1 build/weightaudit -long -bench 753001 > build/long-trial.csv
python3 -B tools/single.py --base dense build/long-trial.csv
python3 -B tools/single.py --base stream build/long-trial.csv
```

入力ファイルは[検算手順](../../docs/WEIGHT_PROGRAMS.md)を参照。短い参照計算の4系列は `bc11c2ae`、長い2系列は `139edf00` でビルドした。測定の順序の種は上の例から2ずつ増やした。短い計測と長い計測では時間を直接合算していない。
