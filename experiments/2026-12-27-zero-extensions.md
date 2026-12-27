# 初代Zeroで入力の繰り返し方を変える

12月27日、[最初の18件](../results/zero-ram/paint/)の測定後、残る3組の実時間を採る前に比較を固定した。命令数は公表済みで、同じイメージをQEMUの開発用ローダーで実行し、全入力でウォームアップと計測後の全要素が正解に一致することも確認済み。繰り返し数は既存のARM計数値から決め、時間による選別をしない。

## 焦点

- [colex](../results/row-order/colex/arm/) の16入力、19方式。1行にある1の個数を固定し組合せ順に並べた場合。`half/broom half/lookup half/short long/half half/tree half/star broom/path` 。表の大きさと直前の出力への依存の違いを見る。
- [routes](../results/row-order/translate/priced/fence/routes/arm/) の30入力、14方式。左の記録を作る経路の一部を省略・変更する場合。`both/fence both8/both both/front4 both/carry both8/probe8 both8/price2` 。変換時間が短くなれば、積でも有利かを区別する。積で同じ候補に落ち着く場合は実際に時間が変わったかも見る。
- [biaxis](../results/row-order/categorical/cartesian/dual/arm/) の18入力、14方式。実データの長さ違い8件と人工10件。`dual-i/left-r dual-i-work/left-work dual/ragged dual-work/ragged-work dual-i/quick-r` 。二つの表を使う効果がM2以外でも現れるか。

それぞれ密計算と位置による直接加算も残す。全対比較も保存し、上記の焦点以外は探索結果とする。3組の入力と方式は別々に集計する。

## 方法

同じ [Zero の計画](2026-12-27-zero-ram.md) に従う。系列ごと4巡、各巡で無作為な順と逆順を2対。左の変換は別計測、積は毎回の右表準備込み。2系列で両方の全対・有効対・サイクル比の中央値が1.05倍の判定幅を越え、巡別と順逆別でも向きが一致することを要求する。主判定は積。変換時間と回収回数は単独中央値を使った参考値である。

`paint` で使った7種の同一実装による負の対照はここでは構成できない。`colex` と `biaxis` の `-go` は実際に命令数が異なるため同等性を仮定しない。周波数・あふれ・2 msの条件、いずれかの系列で注意印が15%以上なら追加2系列を残す規則は維持する。USBで測定ごとのカウンタが得られなければ未完了とし、断片から都合の良い測定を採用しない。
