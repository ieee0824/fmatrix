# 同じ部分和を違う形式で実行すると時間と容量はどう変わるか

[計測コード](../tools/sumbench/tape_timing.go) ・ [データ照合と集計](../tools/sumbench/tape_report.py) ・ [計数](../results/tapebench/counts.csv) ・ [先に測った木の時間](../results/mergebench/PRODUCT.md)

公開28区画の形状、加算数、保存量と、前の計測での全方式の時間を見た後に、次の時間比較を決めた。実行ファイルは `caf7bc5166f68bd55e25969780cfc89620f08c54` から `-tags accelerate` で作り、SHA-256 は `8f2e866517ac50176d9bb9603a0b90d7fbb7f97224c6510e9f70e8f1ae579dc9`。全区画の出力検算と、2条件ずつの短い予備運転を実施。予備運転の時間は比較に使わない。同じ入力での追加検証である。

## 問いと比較の単位

[共通木](../docs/MERGE_TREE.md)の部分和は、中間値をいつどこに書くか、出力までの命令数、参照番号の幅に自由度がある。ベクトルを1本ずつ掛ける場合と4本を同時に掛ける場合で、次の三点を調べる。

1. 全加算を二項のままにし、書き込み先を命令順から推定する `binary` が、従来の方式の全てを上回るか。
2. 加算数を変えずに手順を短くして時間が縮むか。4本に同じ手順を一度に適用する効果がどれだけあるか。
3. 木を選ぶ準備を軽くした場合、積で失う時間との釣り合いが変わるか。

前回の[整数14方式](2026-12-30-mergebench.md)に、共通木で加算数を厳密に最小化した `tree`、行和共有の実行命令を短くした `stream` と、その計画で加算と共有に重みを付ける `stream-price` を加える。後者の価格は加算1、共有2、探索予算は $2^{22}$ とする。`stream` は `rowsum` と加算数が等しいことを全入力で照合する。別途単精度 BLAS を置く。

| 比較する方式 | 木と計算順の要点 |
|---|---|
| `binary` | `tree` の加算と係数倍を保存。全ての二項加算を順に格納する。[二項と展開](../docs/MERGE_TAPE_BOUND.md) |
| `binary-scalar` | 同じ命令列で、作業領域を1本分に制限し、4本でも列ごとに解釈する |
| `fold` | 1回だけ使われる中間和を式に展開。式の長さを別に記す |
| `trim` | 一部の共有を外して式を短くする。加算数が増える場合がある |
| `runs` | 出力の境界で式を途中まで展開し、同じ項数が続く区間にまとめる。区間の価格は参照4個分。[出力の区間](../docs/MERGE_RUNS.md) |
| `stages` | 出力に加え共有部分も区間にまとめる。共有の価格は参照6個分。[依存関係](../docs/MERGE_STAGE.md) |
| `rings` | 加算の二つの項の順番を使い、中間値を二つの循環領域に格納。[再利用規則](../docs/MERGE_RINGS.md) |
| `carry` | 同じ項や隣の結果を使う規則、等間隔の参照を使う規則を選ぶ。元の `fold` や `runs` も候補にする。[符号化](../docs/MERGE_CARRY.md) |
| `first` | 使う直前に作り、以降も必要な値だけを残す。右辺を直接参照し、4本でも列ごとに解釈する。[最初の使用](../docs/MERGE_FIRST.md) |
| `grown`、`grown-runs` | 木を作るとき[段ごとに幅を増やす](../docs/MERGE_GROWTH.md)。初段は4。`binary` または `runs` で実行 |

`tree` と同じ加算数を要求するのは `trim`、`grown`、`grown-runs` 以外の上表の方式。計数では1本あたりの加算、乗算、計画を残すのに必要なバイト数と積の作業配列のバイト数を分ける。`retained_B` は表とそれを含む構造体等の合計で、`payload_B` を含む。両者は足さない。入力と出力の行列が別にあるので、作業配列との合計は実行プロセス全体の使用量を示さない。

## 計時前に固定する判定

入力、右辺の生成、単一スレッド設定、ウォームアップ、複製、安定性、三つの時計と回収回数の推定方法は[前の計画](2026-12-30-mergebench.md)と同じ。左辺は公開28区画の全て。積は完成した手順を繰り返し、準備は符号付き8ビット密行列から手順を作る費用を測る。4本の右辺は横に並べた行列。出力・作業領域の確保、右辺の形式変換、通信はどちらの時間にも含めない。

系列は 43201 と 43202。積は56条件で各30方式、準備は28条件で変換不要の `dense` を除く各29方式。ここには同じ反復数での `binary` の複製が含まれる。各条件で順逆12対、2系列合計で積 80,640 観測、準備 38,976 観測を予定する。物理コアは固定できない。別の計測やテストを並行せず、準備後の独立した参照計算32回で第29値と第4値の比が1.10以下になるまで最大4窓。通らなければ記録して保留。実行した系列は取り替えない。

対照ごとの判定は両系列でそれぞれ安定6対以上、複製の中央値が所定の範囲、全対と安定対で経過・プロセス・スレッド時間の六つの時間比が全て1.05を超え、順と逆の経過比もそれぞれ1を超えるときに高速とする。低速は逆数側。同じ対照との判定が系列間で食い違えば保留。複数対照で全てに勝てば高速、一つでも負ければ低速、残りは保留。

* 主判定 `primary` は `binary` 対整数17方式。`reference` は対照に BLAS を加える。
* `tree` と `compact` はそれぞれ上表の各候補と `tree`、各候補と `binary` の比較。自分自身を除く。
* `alternatives` は `binary` 以外の上表の各方式と整数17方式。`direct` は上表の各方式と `dense`、BLAS。
* `all` は `binary`、`runs`、`grown`、`grown-runs` をそれぞれ複製と自分自身を除く全ての方式と比べる。`paired` は対照ごとの記録。副次比較から後で有利なものだけを選んでも、主判定を置き換えない。

~~~sh
go build -tags accelerate -o build/tape432 ./tools/sumbench
export GOMAXPROCS=1 VECLIB_MAXIMUM_THREADS=1
build/tape432 -tapes -set public -phase counts > build/tape432-counts.csv
cmp build/tape432-counts.csv results/tapebench/counts.csv
python3 -B tools/sumbench/tape_report.py --counts
for phase in product setup; do
  for seed in 43201 43202; do
    p=build/tape432-$phase-$seed
    build/tape432 -tapes -set public -phase "$phase" -seed "$seed" \
      -health "$p-window.csv" >"$p.csv"
  done
done
mkdir -p build/tape432-results
python3 -B tools/sumbench/tape_report.py --from-build --out build/tape432-results
~~~
