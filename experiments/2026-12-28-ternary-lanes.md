# 2ビットのまま何をまとめて読み、いつ桁をそろえるか

[第1回の予備計測](../results/row-order/ternary/pilot/)では左の保持量が小さくてもINT8の密な実装に広く負けた。特に短い右の詰替、端数の表、展開するシフトに注目する。ここでの比較は開発中の選別である。確認用の `confirm` は使わない。

## 同じ条件で競わせる

元の行の順に並ぶ三値の左を1度保持し、右が呼出しごとに変わる。結果は符号付き32ビット。Go 1.27.5、M2、1 OSスレッド、GOMAXPROCS=1。コア番号は固定できない。予熱と校正を行い、1件ごとに計測順をシャッフルしてその逆順も実行する。各区間を独立の行列積で挟む。積の区間には右の再配置、形式が要する表、出力の並べ直し、4枚分の順次実行を含める。左と作業領域は用意済み。左の準備は別に測り、繰返し回数から1回当たりに戻す。準備時に割当が増える区間は反復の上限を設ける。計時中はGCを止める。開始前と終了後に全要素を直接積と照合する。ホスト上のコンパイルやQEMU、他の数値実験は重ねない。別CPUである初代ZeroのUSB計測は継続する。

- `lanes` は1〜4,096行から24種類、128項で1〜4列。`body` が既存の2ビットのカーネル、`auto` は公開API経由、`dense` はINT8。単列は `lane` で同じ行の4個をまとめシフトを後ろに送る。`dup` は1命令のレーン選択と明示的複製の差。`rows` は同じ列の異なる4行を1 Bに入れ、終端で生の積と3種類の積を組み合わせる。`pinned` は右をレジスタに載せたINT8。`lane / body`、`rows / lane`、`rows / pinned` を見る。2・3列では `auto / four` が端の詰替込みの差。4列では12行の `wide / body` を見る。2〜4列では従来のINT8 `tile8` も残す。
- `tails` は8,64,509行で内積長1〜127から25種、1〜4列。表などを使う既定の端を、2ビット固定で表のない `direct` と比べる。`dense` は丸めを含むINT8。幅による判断と行数による判断を分ける。
- `repeat` は前の66形状と同じ入力、同じ名称の方式で測る。`auto` の実装は特に2〜3列で変わった。前回と別プロセス・別の時刻なので、横断差は参考とし、同じ試行中の対照も確認する。
- `streaming` は左の元データが2、8、16、32、64、128 MiBで内積長1,024。1列は `vec8` 、4列は `tile4` と `tile8` も使う。既存の512 KiBや8 MiBの入力と区別して、主記憶から繰り返し大きな左を読む場合の速度比を確かめる。物理メモリ24 GiBに収まる大きさ。キャッシュミスの実測はしていない。

## 集計

[時刻と順序の検算](../tools/tern_product.py)は正逆2方式4区間を単位とし、各方向で基準時間を候補時間で割った2値の幾何平均を取る。各系列でこの値の中央値と、全取得区間の各方式の時間中央値を記録する。前者が1より大きければ候補が速い。二つの中央値の比と必ずしも一致しない。

第1回と同じく、経過時間の95〜105%にプロセスかスレッドのCPU時間が入らないか、前後の参照計算の遅い方が当該系列の20パーセンタイルの1.1倍を超えたら注意印を付ける。4区間をそろえて外した場合も残す。方向を強く言うのは、全系列で2対以上残り、経過・スレッド・プロセスの三つの時計の全対と印除外後の各中央値がすべて1.05を超すか、すべて1/1.05を下回るとき。その他は保留か不足として数える。別系列の速い試行だけを抜き出さない。実験結果を見て形を選び直さず、各入力は同じ重みとする。

[コード](../cmd/ternmulbench/) の `-set` と全引数は下記。実行ファイルSHA-256は `d58337a00177cd0bd8bd529d0f43a8d20bc2cae94f893ea9d96e55d492356d91`。ログはリポジトリに入れる際にgzipで圧縮する。

```sh
go build -tags accelerate -o build/tern-rows ./cmd/ternmulbench
mkdir -p build/tern-r22/{lanes,repeat,tails,streaming}
export GOMAXPROCS=1
set -C
build/tern-rows -set lanes -phase mul -series 1 -pairs 5 -target 4ms -probe 700us > build/tern-r22/lanes/mul1.csv
build/tern-rows -set lanes -phase mul -series 2 -pairs 5 -target 4ms -probe 700us > build/tern-r22/lanes/mul2.csv
build/tern-rows -set lanes -phase mul -series 3 -pairs 5 -target 4ms -probe 700us > build/tern-r22/lanes/mul3.csv
build/tern-rows -set lanes -phase pack -series 1 -pairs 4 -target 4ms -probe 700us > build/tern-r22/lanes/pack1.csv
build/tern-rows -set lanes -phase pack -series 2 -pairs 4 -target 4ms -probe 700us > build/tern-r22/lanes/pack2.csv
build/tern-rows -set tails -phase mul -series 1 -pairs 4 -target 3ms -probe 700us > build/tern-r22/tails/mul1.csv
build/tern-rows -set tails -phase mul -series 2 -pairs 4 -target 3ms -probe 700us > build/tern-r22/tails/mul2.csv
build/tern-rows -set pilot -phase mul -series 1 -pairs 4 -target 4ms -probe 700us -blas > build/tern-r22/repeat/mul1.csv
build/tern-rows -set pilot -phase mul -series 2 -pairs 4 -target 4ms -probe 700us -blas > build/tern-r22/repeat/mul2.csv
build/tern-rows -set pilot -phase pack -series 1 -pairs 3 -target 3ms -probe 700us -blas > build/tern-r22/repeat/pack1.csv
build/tern-rows -set streaming -phase mul -series 1 -pairs 4 -target 6ms -probe 700us > build/tern-r22/streaming/mul1.csv
build/tern-rows -set streaming -phase mul -series 2 -pairs 4 -target 6ms -probe 700us > build/tern-r22/streaming/mul2.csv
```
