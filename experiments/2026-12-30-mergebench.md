# 加算の共有は公開行列の実行時間に効くか

[加算を数える原理](../docs/MERGE_TREE.md) ・ [最小加算と必須の組](../docs/MERGE_CORES.md) ・ [一斉に決められる切断](../docs/MERGE_WAVES.md) ・ [計時前の計数](../results/mergebench/counts.csv) ・ [計測コード](../tools/sumbench/merge_timing.go) ・ [判定コード](../tools/sumbench/merge_report.py)

実行ファイルを作ったコミットは `d64cb8f11be2fc19adefe628185bea18292aedaf`、SHA-256 は `e4150fad665d28abfed297991e30a0cbfcb64c5d752aebe33238201f256c3565`。すでに加算回数、命令列の保存量、予備試験の成否を見ている。以下はそれらと方法の設計を終えた時点で固定する**時間の比較**。行列の独立な選び直しや未知入力に対する精度試験ではない。

## 入力と出力

[従来の比較](../results/sumbench/README.md)と同じ[公開28区画](../results/row-order/varied/cases.csv)全てを選ぶ。UCI、MNIST、Fashion-MNIST、Kuzushiji-MNIST から得た二値行列。列数128、同じ画像から取った区画もある。[入力の作り方](../results/row-order/varied/README.md)に倣い、`build/row-groups-inputs` の各 pmm1 の左辺と付属右辺を合わせたハッシュを照合する。

積には新たに `PCG(20261229,128000+n)` から作った右辺4枚を順に使う。幅 $n=1,4$、各成分は符号付き8ビットの全域から取り、64ビット整数に入れる。全手法が同じ値を使い、単純な3重ループで各要素の答えを照合する。BLAS には単精度の値を渡し、幅1は SGEMV、幅4は SGEMM とする。128項の絶対値の総和は $128^3<2^{24}$ 以下なので、浮動小数でも各積と部分和を正確に表せる。計測はそれぞれの表現で準備済みの右辺を使う。転送時間は含めない。

別に、計数だけの対照を設ける。各列の出現回数を保って行を独立にかき混ぜた28件と、合成24件を合わせた計80件である。元のデータ、かき混ぜたデータ、合成は分けて報告する。

## 同じ条件で何を変えるか

`tree` は列順固定の区間木に限って加算数を厳密に最小化する。`sparse-tree` は非零の三つ組に変換してから同じ最小化を行う。`cores` と `waves` は余分な加算のない境界を先に除く。最小値の同じ木でも、値を保持する場所と出力順が変わり得る。`guard` と `greedy` は別の価格を使う貪欲法。`half` はほぼ等しい長さの二つに分け、`chain` は左からつなぐ。`byrow` と `guard-rows` は、それぞれ均等分割と貪欲法を転置側で行い、対応する計算を逆向きに適用する。

- 主判定 `primary` は `tree` 対、[整数14方式](../tools/sumbench/plans.go)の全て。密、CSR、最頻値補正、ビット列、幅4・8・16・32・全幅の辞書、接頭辞1本、区間ごとの接頭辞、記憶量も加味した接頭辞、行の和の共有2種類である。
- `reference` は主判定に BLAS を加える。`direct` は密整数と BLAS に絞る。`prefix` は `trie` との比較、`balance` は `half` との比較とする。加算回数の差には木の選択と表現の両方が影響し得るため、均等分割との時間差も残す。
- `alternatives` は `cores`、`waves`、`guard`、`greedy`、`half`、`byrow`、`guard-rows` をそれぞれ従来の整数14方式と比較する。`all` は `tree`、`half`、`guard`、`byrow` をそれぞれ自身を除く他の全方式と比較する。`paired` は各対照ごとの結果。
- 準備は密な符号付き8ビットの左辺から開始する。疎な三つ組を得る時間を含め、左辺をそのまま使う `dense` の準備は零とする。BLAS の準備は左辺を単精度に変換するだけである。各積用の右辺、出力領域、作業配列の確保は準備にも積にも算入しない。積では計算後の出力を毎回書き込む。方式間でキャッシュは消去しない。

## 負荷と判定

[局所階数の実験](2026-12-30-rankbench.md)の参照窓、安定性、複製、判定を維持する。

Go 1.27.5、Apple M2、GOMAXPROCS=1、OSスレッドを固定、物理コアは未固定。別の計測やテストは併走させない。種35001、35002をこの順に使う。積、準備の各段階で入力順を並べ替え、各条件は12対の無作為順とその逆。

各条件の準備後、時刻区間の校正より前に[独立の参照計算](../internal/single/single.go)を追加した。目標20 msずつのウォームアップ10回、観測32回。昇順の第29値が第4値の1.10倍以下なら通過。最大4回までこの窓を取り直す。通過しなくても全方式を測りログに残す。各系列の最後の窓が通らない条件は主判定で保留。参照窓の判断で実行済みの系列を差し替えない。

各区間および前後の参照は各50 msが目標。準備は割付が多いため反復数に上限を置く。以降は[前回の基準](2026-12-29-starbench.md)を維持する。参照窓の要件を外した前回と同じ判定も感度確認のため別に保存する。時間の値は参照で割らない。全方式ごとに順逆4点が安定な対を6以上必要とし、同じ回数に校正した `tree` の複製も安定6対以上かつ経過の全対と安定対の両中央値が $[1/1.05,1.05]$ の範囲にあることを求める。全対・安定対の経過・プロセス・スレッドの速度比の中央値が全て1.05を超え、順と逆の経過もそれぞれ1を超えたときに高速とする。低速はその逆数。二系列で一致したものを採用する。対照群全てに勝てば高速、一つでも遅ければ低速、それ以外を保留とする。

回収回数は積が速いと判定した整数の組について、密行列からの準備時間の差を積1回当たりの中央値同士の差で割り、切り捨てて1を足し、最低1とする。両系列で準備の窓・複製・安定6対と正の積の差を要する。この数は実測からの推定であり、連続実行の計測ではない。全量で積 69,888 件、準備 33,600 件の予定。

```sh
mkdir -p build
go build -tags accelerate -o build/merge350 ./tools/sumbench
export GOMAXPROCS=1 VECLIB_MAXIMUM_THREADS=1
build/merge350 -merge -set all -phase counts >build/merge350-counts.csv
cmp build/merge350-counts.csv results/mergebench/counts.csv
python3 -B tools/sumbench/merge_report.py --counts
for phase in product setup; do
  for seed in 35001 35002; do
    prefix=build/merge350-$phase-$seed
    build/merge350 -merge -set public -phase "$phase" -seed "$seed" \
      -health "$prefix-window.csv" >"$prefix.csv"
  done
done
mkdir -p build/merge
python3 -B tools/sumbench/merge_report.py --from-build --out build/merge
```
