# 途中がゼロになるときの費用を、同じ回路で比較する

[非零の伝播](../docs/MERGE_FLOW.md) ・ [符号をそろえる時機](../docs/MERGE_FLOW_POSITIVE.md) ・ [分岐を省く伝播](../docs/MERGE_DIRECTFLOW.md) ・ [入力](../internal/flowcases/examples.go) ・ [計時](../tools/flowbench) ・ [判定](../tools/flowbench/report.py)

## 検証すること

計算の途中で部分和が消えたら、次の式への加算を省ける。値が残っているか、どちらの符号で送るかは、右の入力を見てから決まる。その判断と作業配列への書き込みは、節約した演算の時間を超えるかもしれない。算術と記憶量の結果を見た後で、積の時間を別に測る。準備の時間と通信は含めない。

合成の左行列を固定し、**幅1を4本続けて1反復**とする。最初の7件では非零の場所を変えず倍率を変える。残り3件でも一部の入力値の変化が相殺で消える。各反復は同じ4本の繰り返しで、結果を再利用する処理を入れない。従って未知の右辺に合わせて木を学習する性能や、非零位置が毎回変わる場合の平均時間を推定する実験にはならない。

|名前|形状|観察する違い|
|---|---:|---|
|fork-plus、fork-minus|256×512|欠けた項から出る分岐で、片側の符号を変える|
|ready-empty、ready-arrived|512×512|正の寄与が先に届くかを変える|
|opposite|511×512|同じ符号反転を多数の式が要求する|
|reuse-shared、reuse-distinct|510×512|同じ値を持つ項の識別番号をそろえる効果|
|groups-all、groups-eight、groups-scaled|4096×128|4列のまとまりで消える割合と、相殺に必要な倍率を変える|

`reuse` だけ左から順にまとめる木、他は平衡木を作る。通常の伝播、専用の伝播、固定順の全積 `flat` は同じ静的回路を使う。各方式の作業配列は独立。左の計画と作業領域は事前準備する。入力4本を切り替えたときの出力全要素と入力の不変性を、2巡にわたり密積と照合してから測る。整数では正解の各ビットの反転を出力に先に書き込み、上書き漏れを検出する。

- `positive` を主方式とし、正の寄与があるかを判断する規則を使う。`ready` は実際に届いた寄与を見る。他の規則は `guarded`、`immediate`、`deferred`、`credit`。
- `static` は同じ伝播用ワーカーで全積、`flat` は同じ回路を固定順に実行し、毎回の消去や計数を省く。`lazy` は符号の確定を遅らせ、`memo` はさらに同じ二項式を64件まで再利用する。`direct` は専用ワーカーに `positive` を使う。公開 API 内の計数と次回のための消去は実行時間に含める。
- `dense` は int64 の行単位の内積、`csc` は列の等係数をまとめ右のゼロを飛ばす。`cscdiff` は4列の和を使う場合との選択を含む。`ddc4zero` は4列の辞書の値が全て消えた組を飛ばす。[整数の対照実装](../internal/flowcases/plan.go)。
- `blas`、`blas32` はそれぞれ単一スレッドの倍精度、単精度 BLAS。入力をあらかじめ対応する型に変換し、出力もその型で受ける。$k\max|A|\max|x|\le2^{24}$ と全成分の積を確認。BLAS の反復は C 側に置き、行列の幅は増やさない。

### 主比較と副比較

主判定 `primary` では `positive` が整数5方式（`dense`、`flat`、`csc`、`cscdiff`、`ddc4zero`）の全てを上回るかを問う。`alternative` は他の伝播方式との比較。`mode` は `ready` と `positive`、`lazy` は `lazy` と `positive`、`share` は `direct` と `memo` を各々 `lazy` と比較。`baseline` は `positive` と `guarded`・`immediate`、`static` は `flat` と `static`。`reference` は4方式を各々 BLAS 2精度と、`all` は5方式を複製と自己を除く全方式と比較する。比較の一覧と対照は[集計器](../tools/flowbench/report.py)に固定する。

## 共通の計測条件

[圧縮形式の比較](2026-12-30-tapebench.md)で用いた[計測器](../internal/benchpair/run.go)を使う。系列55101と55102で10件の順、条件内の各組の順を変える。入力は変えない。各条件で `positive` と関数・作業域・反復数を共有する `duplicate` を含む18方式、順逆12対。2系列で8,640観測。1積の時間は記録された時間を反復数と4で割る。

- `GOMAXPROCS=1`、実行する goroutine を1本の OS スレッドに固定、Accelerate に単一スレッドを指定。物理コアは固定できない。計測期間中には他の実験、ビルド、テストを並行しない。
- 測る前に独立した密積による参照計算を32回測る。第29値が第4値の1.10倍以下であれば開始。4回試みても通らなければ全方式を記録して判定を保留する。各方式の前後にも参照計算を入れる。参照と測定の各目標は50ミリ秒。順序を反転した対で比の幾何平均を取り、その中央値で比べる。
- 安定な試行では、前後の各参照の1回あたり時間が同条件内の中央値の0.85〜1.15倍、相互の比が1.15倍以内、プロセスおよびスレッドのCPU時間がそれぞれ経過時間の0.95〜1.05倍。対照と候補の往復4観測全てでこの条件を満たす対を安定対とする。
- 各系列で安定対が6対以上。複製との経過時間比も全対と安定対で $[1/1.05,1.05]$ の内側にあり、複製同士の比較も6対以上安定していることを要する。
- 対照を候補で割った比が、経過、プロセス、スレッドの各時間で全対と安定対の全6項目で1.05を超え、順と逆の経過時間の中央値もそれぞれ1を超える場合に高速。逆方向の同条件なら低速。2系列で判定がそろわない場合は保留。複数対照では全対照に勝てば高速、一つでも負けたら低速、それ以外は保留。条件の除外や好成績の系列への交換を行わない。
- [順序の再生](../tools/schedulecheck)で、測定ログの全観測が予定した順序に一致するかを検査する。これは安定性の検査と独立に行う。速度は試験機、入力と実装の組合せごとに解釈する。

## 追試

~~~sh
go build -tags accelerate -o build/flow551 ./tools/flowbench
export GOMAXPROCS=1 VECLIB_MAXIMUM_THREADS=1
build/flow551 -audit > build/flow551-audit.csv
cmp results/flowbench/audit.csv build/flow551-audit.csv
for seed in 55101 55102; do
    p=build/flow551-product-$seed
    build/flow551 -series "$seed" -health "$p-window.csv" > "$p.csv"
done
for seed in 55101 55102; do
    go run ./tools/schedulecheck -series "$seed" -roster build/flow551-audit.csv \
        "build/flow551-product-$seed.csv"
done
mkdir -p build/flow551-results
python3 -B tools/flowbench/report.py --from-build --out build/flow551-results
~~~

別環境での正しさの検査は `go test ./tools/flowbench ./internal/benchpair ./tools/schedulecheck`。Accelerate なしで `-audit` も実行できる。完全な時間比較の集計では BLAS のない部分結果を受け付けない。
