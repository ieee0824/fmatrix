# 小さい右表だけが必要なら、探索の途中で止められる

[先に決めた条件](../../../../experiments/2026-12-28-ternary-host.md) ・ [計時コード](../../../../cmd/ternbench/main.go) ・ [集計と検査](../../../../tools/tern_host.py) ・ [全比較](paired.csv) ・ [各系列の時間と確保量](costs.csv) ・ [負荷検査](audit.csv)

三値の左行列から、繰り返し現れる列の和や差を選ぶ。得られるのは、次に来る右行列から表を作るための短い手順。Apple M2の1スレッドで左の検査、手順探索と選択を測った。行ごとの参照列への変換、USB転送、積は含めない。各比較で両方式が同じ手順、同じ表、同じヒントを返すことを全反復で確かめた。

**2 KiBまでと先に決められる場合の利得が大きかった。** 7案を作ってから上限で3案に絞る `shared2` と、その3案だけを作る `small` の比較で、採用できた15入力は中央値1.859倍、13件で5%を超え、2件は保留。41件は規定の試行数が残らず採用できなかった。印の付いた試行も戻し、全56件で各系列の比を見ると中央値1.845倍。各時計で候補の最も遅い試行と基準の最も速い試行を比べても、42件で5%を超えた。こうした追加の集計と採否は分けた。

## 計算を省いた場所

- `shared / separate` は最初の8,128通りの列対の頻度を、後で区間を作るときの距離にも使う。出現回数の少ない列対を削る前に距離を取り、符号の反対側も残す。[列順が変わる反例](../../../../docs/TRIT_SEARCH_REVIEW.md)がある。
- `shared / unfiltered` は新しく2項から1項を作ったとき、その両方と十分に共起したことのある項だけを次の相手として詳しく調べる。[符号を含めた絞り込み](../../../../docs/TRIT_SEARCH_BASIS.md)をしない版が基準。
- `small / shared2` は[ペアの辞書](../../../../internal/booksearch)と[区間の辞書](../../../../internal/booklut)を両方試す。`short2 / pairs2` はペアだけで同じ打切りを調べる。名目上限での比較であり、大きい上限の手順でも個別に小さく収まるものを拾う場合は打ち切れない。

例えば `hold-copies-257` の全試行の系列別経過時間中央値をさらに4系列でまとめると、`shared2` は4.914 ms、`small` は2.036 ms。1回あたりの追加確保は7,168 Bから1,792 Bになった。作業領域は予熱して再利用したため、この追加確保量に常駐する探索器のメモリは入らない。

## 採否と負荷

Go 1.27.5、darwin/arm64、GOMAXPROCS=1、同じOSスレッド。物理コアの番号は固定できない。前後の整数テストが遅い区間1,968件と、プロセスCPU時間と経過時間が5%の幅から外れる区間108件があった。重複を除いて12,544区間のうち2,001件に印を付けた。各方式の8区間中6区間以上、両順で2区間以上が残ることを4系列すべてに求めた。片方の方式で不足した場合も両方の比較を除外した。

`clean` は主判定、`all` は全区間を含む感度分析。4系列×2時計の比がすべて1.05を超えると速い、すべて1/1.05未満なら遅いとした。各入力で8個の比の中央値を取り、その中央値を表にした。`span` は全試行の両端を突き合わせた場合で、重なるものは保留。比は基準÷候補である。

| 候補 / 基準 | 母集団 | 判定 | 比 | 速い / 遅い / 保留 / 除外 |
|---|---|---|---:|---:|
| `shared` / `separate` | both | clean | 1.1188 | 20 / 0 / 4 / 32 |
| `shared` / `separate` | both | all | 1.1105 | 50 / 0 / 6 / 0 |
| `shared` / `separate` | both | span | - | 5 / 0 / 51 / 0 |
| `shared` / `unfiltered` | both | clean | 1.0732 | 10 / 0 / 7 / 39 |
| `shared` / `unfiltered` | both | all | 1.0677 | 31 / 0 / 25 / 0 |
| `shared` / `unfiltered` | both | span | - | 13 / 0 / 43 / 0 |
| `small` / `shared2` | both | clean | 1.8591 | 13 / 0 / 2 / 41 |
| `small` / `shared2` | both | all | 1.8451 | 47 / 0 / 9 / 0 |
| `small` / `shared2` | both | span | - | 42 / 0 / 14 / 0 |
| `short2` / `pairs2` | both | clean | 1.9542 | 12 / 0 / 4 / 40 |
| `short2` / `pairs2` | both | all | 2.1595 | 46 / 0 / 10 / 0 |
| `short2` / `pairs2` | both | span | - | 45 / 0 / 11 / 0 |

### 入力を分けた場合

`book` は開発入力26件、`hold` は異なる行を使った30件。複数の区画が同じ標本に由来する。幅は全て128。

| 候補 / 基準 | 母集団 | 判定 | 比 | 速い / 遅い / 保留 / 除外 |
|---|---|---|---:|---:|
| `shared` / `separate` | book | clean | 1.1307 | 6 / 0 / 2 / 18 |
| `shared` / `separate` | book | all | 1.1198 | 23 / 0 / 3 / 0 |
| `shared` / `separate` | book | span | - | 4 / 0 / 22 / 0 |
| `shared` / `unfiltered` | book | clean | 1.1713 | 6 / 0 / 2 / 18 |
| `shared` / `unfiltered` | book | all | 1.0926 | 16 / 0 / 10 / 0 |
| `shared` / `unfiltered` | book | span | - | 9 / 0 / 17 / 0 |
| `small` / `shared2` | book | clean | 1.3214 | 5 / 0 / 2 / 19 |
| `small` / `shared2` | book | all | 1.5021 | 17 / 0 / 9 / 0 |
| `small` / `shared2` | book | span | - | 14 / 0 / 12 / 0 |
| `short2` / `pairs2` | book | clean | 1.2487 | 4 / 0 / 4 / 18 |
| `short2` / `pairs2` | book | all | 1.6722 | 16 / 0 / 10 / 0 |
| `short2` / `pairs2` | book | span | - | 16 / 0 / 10 / 0 |
| `shared` / `separate` | hold | clean | 1.1172 | 14 / 0 / 2 / 14 |
| `shared` / `separate` | hold | all | 1.1090 | 27 / 0 / 3 / 0 |
| `shared` / `separate` | hold | span | - | 1 / 0 / 29 / 0 |
| `shared` / `unfiltered` | hold | clean | 1.0459 | 4 / 0 / 5 / 21 |
| `shared` / `unfiltered` | hold | all | 1.0637 | 15 / 0 / 15 / 0 |
| `shared` / `unfiltered` | hold | span | - | 4 / 0 / 26 / 0 |
| `small` / `shared2` | hold | clean | 1.9506 | 8 / 0 / 0 / 22 |
| `small` / `shared2` | hold | all | 1.9420 | 30 / 0 / 0 / 0 |
| `small` / `shared2` | hold | span | - | 28 / 0 / 2 / 0 |
| `short2` / `pairs2` | hold | clean | 2.2404 | 8 / 0 / 0 / 22 |
| `short2` / `pairs2` | hold | all | 2.3388 | 30 / 0 / 0 / 0 |
| `short2` / `pairs2` | hold | span | - | 29 / 0 / 1 / 0 |

## 再計算

[生の系列1](run1.csv.gz) ・ [2](run2.csv.gz) ・ [3](run3.csv.gz) ・ [4](run4.csv.gz) ・ [集計](summary.csv)

```sh
python3 -B tools/tern_host.py --check
python3 -B -m unittest discover -s tools -p test_tern_host.py
```

新規測定時には `book` と `hold` のローカル入力が必要。計時コードは `ad9d0546` に記録した。実行ファイルは同コミット直前にそのソースからビルドしたもの。SHA-256 は `5cf1eab384d0925d5d9e004d4dd4c39eeed4f76bd74fa0e2494fd30120180729`。ホストのほかの数値計算やコンパイルを止め、別のZeroでUSB測定を続けた。

```sh
go build -o build/ternbench ./cmd/ternbench
build/ternbench --verify
# 保存分と別の作業ツリーで、新規4系列を取得する場合
for i in 1 2 3 4
do
  build/ternbench --series "$i" > "build/tern-host-$i.csv"
done
# --collect は既存の異なる系列を置換しない。出力先は空のディレクトリを使う。
python3 -B tools/tern_host.py --collect
```
