# 短い行をまとめる準備を積の前に何回分削れるか

[前回の命令数](../results/row-order/ribbon/README.md)で、短い行をまとめると左は小さくなったが、準備を含む命令数を取り戻すには公開14件合計で116回以上の積が必要だった。全く同じ42入力、同じ列の組、同じ総項数のヒント、同じ右、同じ計算順の積を使い、準備中の一時配列とデータの転記を減らす。

## 仮説

- `clasp` は `cross` と同じ最小走査命令数の全バイトを保ち、同じ幅の区間を先に分けて、必要な区間だけ動的計画法を使う。上書きできない場合には出力用に別配列を取る。
- `reed-go` と `reed` は32行分の転置と組の置き換えの直後に、同じ長さと反復をまとめて完成形を書く。両者は同じ32行の単位で必ず区切る。番号の散布までは共通のARMv6命令、最後の区切りと転記はGoとARMで比較。大きな中間配列を使わない分、`greedy` より準備は安くなると予想する。
- `thread` は未確定の最大4行と反復数を持ち越し、`bridge` は直前の区画末尾だけを必要時に組み直す。どちらも区切らない `greedy` と同じバイト列にする。`gap` は `bridge` と同じ区切りで、配列の中央にすき間が残った場合には最後に後半を詰めず、既にある早期復帰用の値を1 B書く。積で行列1枚あたり6命令と初期値の読取り1回が余分に要ると予測する。すき間のある方式はその分も完成後サイズに含める。
- `protect` と `pair` は[証明した二つの反復規則](../docs/RIBBON_RATIO.md)を使う。最悪走査比はそれぞれ61/49、55/49。3行まで保留する。これまでのデータでは積に大きな差が出ないと予測する。準備、保持量、最悪の並びへの耐性を分けて判定する。
- 直接書く方式の予約には、列の組の数が正か元の番号総数 $T<128$ のとき、行数 $m$ に対して $\min(m+T,4T+2\lceil m/32\rceil)$ Bを使う。これに共通の辞書と4 B整列を足す。確保した配列の容量、使ったバイト数、準備時の累積確保量を別々に記録する。過小・過大のヒント、128項による全行の従来形式への復帰、空行、255行の境界を別途試す。

## 実験と判定

基準の `dense index word4 word-rot sized choose cross greedy` も同じイメージに含める。対比は `clasp/cross reed-go/greedy reed/reed-go reed/greedy thread/greedy bridge/thread bridge/reed bridge/greedy gap/bridge protect/thread pair/protect pair/greedy pair/cross clasp/sized reed/sized bridge/sized gap/sized pair/sized bridge/choose bridge/index bridge/word4 bridge/word-rot`。主眼は `bridge/sized` の積と準備、`bridge/greedy` の準備、`gap/bridge` の両方。

左1回と積1〜128回の比較および[探索込みの感度分析](2026-12-28-search-envelope.md)は `clasp/cross reed/greedy bridge/reed bridge/greedy gap/bridge pair/greedy clasp/sized reed/sized bridge/sized gap/sized pair/sized bridge/choose bridge/index bridge/word4 bridge/word-rot` に固定する。公開14入力と全42入力を区別し、[従来の基準](2026-12-27-zero-extensions.md)で正逆の対、2系列、5%の幅を使う。USB転送と照合を計時に含めない。初代Zeroでの計測前に、通常のARM用とRAM転送用の両方をQEMUで検査する。
