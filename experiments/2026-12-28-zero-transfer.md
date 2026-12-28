# 初めて使う行列で、圧縮中の判断を変えずに比較する

[これまでの42件](../results/row-order/emit/README.md)を見ながら、32行ごとに和を開く方法と、答えの出た行から作業表を使い回す方法を選んできた。同じ入力を繰り返し使うと、たまたま都合の良かった形に合う可能性がある。新たに公開データ3種類と合成行列を選び、既存の計算を変更せず、別の行について効果の向きが保たれるか調べる。`emit` までの実装は `298dcc3d`。この時点では `pairs512` の1系列目を取得している。`transfer` の元ZIPの名前、容量とハッシュを確認した。パネル化、辞書探索、計数はこれからである。

## 公開の数値データから作る11件

出典はいずれも UCI Machine Learning Repository、[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。ラベルは使わない。元の特徴の一部を選び、閾値と行分割で二値の行列に変換したものを使う。データの再配布はしない。ダウンロードしたZIPのSHA-256を固定する。

- Duin, R. (1998) [Multiple Features](https://doi.org/10.24432/C5HC70) [配布ファイル](https://archive.ics.uci.edu/static/public/72/multiple%2Bfeatures.zip) `898a50a7637f1ed5a8cee2493aaa0e7f4d52795c412f59b0969ec7c3046ee7bd`
- Cole, R. & Fanty, M. (1991) [ISOLET](https://doi.org/10.24432/C51G69) [配布ファイル](https://archive.ics.uci.edu/static/public/54/isolet.zip) `fe2e0d45f1057d112e051d309070992fc178e7f6922cc7b4e8b2bd310303a053`
- Slate, D. (1991) [Letter Recognition](https://doi.org/10.24432/C5ZP40) [配布ファイル](https://archive.ics.uci.edu/static/public/59/letter%2Brecognition.zip) `3b5f07a334697b6cace4fbae22940393a18fee596e73f68d97ce5973d52dc60f`

1. `multiple` は `mfeat-fac` と `mfeat-pix` で0始まりの偶数行を使う。前者は各列で小さい方から500番目の値を超えたもの、後者は2を超えたものを1とする。両方とも128列ずつ区切る。4件。
2. `spoken` は `isolet5.data` の617列を正なら1、0以下なら0として128列ずつ区切る。5件。
3. `letters` は `letter-recognition.data` の先頭8,192行のうち偶数行を使う。16個の数値を各16列に1個ずつ1を立てて表現し、128列ずつに区切る。2件。

末尾が128列未満なら右端を0で埋める。11件の中央値と合計、出典ごとの内訳も出す。同じ原データの別区画を独立した標本としての有意差検定に使わない。三値の検証を別にするため、`mfeat` の奇数行、`isolet1+2+3+4`、`letters` の8,192行目以降は使わない。

## 読み方の境目を狙う12件

全て4,093行×128列、各行で一様に選んだ異なる列のみに1を立てる。`width` は1の個数を3,4,7,8,11,12,15,16に固定した8件。`mixed` は各行の個数が `[3,4,7,8,11,12,15,16]` の順に巡回、逆順に巡回、区画ごと32行連続で巡回、全行の個数を一様にシャッフルの4件。この4件では元の行を並べ替えるだけにする。これらは左の元の幅であり、圧縮後の幅は異なりうる。公開とは分けてみる。

## 前もって固定する比較

全23件を同じ20方式で計算する。`dense index word4 sized bridge expand bank round8 round pad7 pad fast-half fast-top global single-a fixed-a drop-a drop-c advance-a advance-c`。`dense index word4` をそのまま残す。左と右の内容から解を直接計算し、同じ結果を出すことを先に検証する。生成はホストで固定した辞書と、各方式が機上で作る左の形に分かれる。ホストの作業や転送を除いた機上での準備と、右を交換するたびに表を作り直して出力まで行う積を別計測する。速度比は同一入力の基準時間÷候補時間、勝敗は[先の計測基準](2026-12-27-zero-extensions.md)と同じ。

特に次を調べる。左を詰める `bridge` と比べ、`bank` が積の短縮と準備の両立にどこまで近づくか。長い端数にも対処する `round` と `pad` で積が速くなるか。途中で出力する `drop-a` が `fixed-a` に対し命令を減らし、実時間も短くなるか。2 KiBの `advance-a` が4 KiBの `global` や `fast-top` に対し、保持量の減少に見合うか。どの比較でも変化なし、悪化を含めて残す。

- 積と準備の比較は `bridge/sized expand/bridge bank/expand bank/bridge round/round8 pad/pad7 round/bank pad/bridge fast-half/bridge fast-top/fast-half global/fast-half fixed-a/single-a drop-a/fixed-a advance-a/drop-a drop-c/drop-a advance-c/advance-a advance-c/drop-c advance-c/global advance-a/global advance-a/fast-top advance-a/bank advance-a/bridge advance-a/index advance-a/word4 advance-a/dense fast-half/index fast-half/word4`。
- 機上の準備1回と積1〜128回を合わせた比較は `bridge/sized expand/bridge bank/expand bank/bridge round/round8 pad/pad7 fast-half/bridge fast-top/fast-half global/fast-half fixed-a/single-a drop-a/fixed-a advance-a/drop-a advance-c/global advance-a/fast-top advance-a/bridge fast-half/index`。

## 実験範囲

二値の左128列と符号付き8ビットの右4列の積であり、任意の密行列へ外挿しない。元データの用意や実装差の修正で条件を変更するなら、その理由と時点を残す。
