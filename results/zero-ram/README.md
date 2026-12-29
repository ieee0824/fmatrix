# 初代 Raspberry Pi Zero で圧縮表から積を求める

[実測系列の一覧](runs.csv) · [RAMイメージとQEMUでの照合](replays.csv) · [測定方法](../../tools/zeroprobe/README.md) · [公開14入力の内訳](corpus128/README.md)

**どこに時間がかかるかを分けて比べた。** 左側の行列を圧縮しておくと、別の右辺にも使える。[実機の計時ループ](../../tools/zeroprobe/guest/main_arm.go)では、[事前に一度実行](../../tools/zeroprobe/monitor.c)してから、同じ右辺で所定回数繰り返す。表を使う方式では各回、右辺から和の表を作り、左側に保存した番号でその表を引き、出力を全て書く。ここまでの時間を積と呼ぶ。通常、左を圧縮する時間とUSB転送は含めない。左の準備を含む計測や回収回数の試算は各報告を参照。毎回別の番地の右辺を使う場合や、キャッシュが空の状態からの最初の1回の時間は、この平均からは分からない。

## 実際に効いた範囲

- **入力の違い。** [公開14入力](corpus128/README.md)で、二値128列の左を8列単位にし、空の群を外して最大3群ずつまとめた。非零位置を読む `direct-or-csr` に対し、積の速度比の中央値は2系列で2.7795倍と2.7774倍。13件で速く、1件で遅い。勝った13件では左変換を含めて速くなるまで50〜992回、中央値80回の積が必要だった。比較する相手も空を外して2群までまとめる場合、3群への拡張だけでは5勝9保留、中央値はほぼ同じだった。
- **同じ命令数でも差がある。** [表の間隔](hinge/README.md)を詰めると、39件全てで命令数が同じまま、34件で速くなり残り5件は保留になった。中央値は1.9212倍と1.9174倍。通常のデータキャッシュミスも減った。どんな行列でもこの倍率になるとは言えない。
- **命令が減っても逆転する。** [6列ごとに引く表](rotor/README.md)では、番号をまとめて読んで命令数を減らした `rot6` が `pair6` より全27件で遅かった。8列の場合の比較相手 `fast8` に対する `rot8` の結果は異なる。
- **準備だけの改善もある。** [4行ずつ読み方を決める実験](stage23/README.md)では、同じ圧縮結果を作る処理の速度比が2.8158倍と2.8154倍で60件全て速くなった。積の速度差は60件全て保留だった。

## 実機で終えた84実験

[集計する比較](highlights.csv)を実験ごとに一つ選んだ。速度比は同じ入力での**基準の時間÷候補の時間**の中央値。1より大きいと候補が速い。通常は毎回の右表作成と積、出力を含む。`opening` と `braid` は左の準備から1回の積までを続けて計測した。USB転送は全ての時間から除いた。

各系列で5%の幅を越え、時計、順序、巡の方向までそろったものに限り勝敗を付けた。保留には小差も含む。実験をまたいで入力を再使用しているため、合計件数は独立な標本数を表さない。各報告に他の基準を含めた勝敗、準備と容量、元ログがある。

| 実験 | 比べたこと | 候補 / 基準 | 計時 | 入力数 | 速度比 系列順 | 速い / 遅い / 保留 |
|---|---|---|---|---:|---:|---:|
| [paint](paint/README.md) | 同じ疎な行で使わない和を作る量を変える | `paint16` / `plus16` | 積 | 18 | 1.0348 / 1.0348 | 0 / 4 / 14 |
| [colex](colex/README.md) | 前の出力の読み直し方を変える | `half` / `broom` | 積 | 16 | 0.9706 / 0.9709 | 8 / 8 / 0 |
| [routes](routes/README.md) | 左の探索経路を絞る | `both8` / `price2` | 積 | 30 | 1.0000 / 1.0000 | 1 / 0 / 29 |
| [fast](fast/README.md) | 2〜3項をレジスタで読む | `arm-pick24` / `direct-or-csr` | 積 | 18 | 3.3729 / 3.3729 | 18 / 0 / 0 |
| [layout](layout/README.md) | 同じ容量の表を違う位置から引く | `xor-code` / `xor-zero` | 積 | 30 | 1.3302 / 1.3304 | 24 / 0 / 6 |
| [boundary](boundary/README.md) | 出力先を4面で回す | `half-turn` / `broom-turn` | 積 | 15 | 1.6874 / 1.6885 | 15 / 0 / 0 |
| [strips](strips/README.md) | 短い辞書の間隔を詰める | `tight` / `room` | 積 | 48 | 1.8447 / 1.8453 | 39 / 0 / 9 |
| [biaxis](biaxis/README.md) | 一つの列を二つの表に使う | `dual-i` / `left-r` | 積 | 18 | 1.0038 / 1.0039 | 8 / 0 / 10 |
| [rows23](rows23/README.md) | 各行で2点か3点を読む | `raw24` / `ell` | 積 | 42 | 0.9640 / 0.9639 | 12 / 18 / 12 |
| [radii](radii/README.md) | 表の置き場所を選ぶ | `fit` / `code` | 積 | 24 | 1.0115 / 1.0118 | 8 / 0 / 16 |
| [streams23](streams23/README.md) | 4行の番号をまとめて読む | `split4` / `byte4` | 積 | 42 | 1.0919 / 1.0919 | 42 / 0 / 0 |
| [pascal](pascal/README.md) | 全組合せで部分和を共有する | `p8` / `half` | 積 | 51 | 1.2995 / 1.2995 | 44 / 4 / 3 |
| [twins](twins/README.md) | 2群ずつの組分けを最適化する | `match` / `greedy` | 積 | 60 | 1.0001 / 1.0001 | 2 / 1 / 57 |
| [trios](trios/README.md) | 離れた3群の統合も許す | `ops` / `pair-ops` | 積 | 72 | 1.0187 / 1.0189 | 34 / 0 / 38 |
| [switch23](switch23/README.md) | 4行ごとに読出し方を選ぶ | `dp128` / `one` | 積 | 60 | 1.0000 / 1.0001 | 6 / 0 / 54 |
| [stage23](stage23/README.md) | 準備時にレジスタで番号を取り出す | `reg-dp` / `dp128` | 積 | 60 | 1.0001 / 1.0000 | 0 / 0 / 60 |
| [census](census/README.md) | 統合後の種類数を早めに判定する | `gate` / `hash` | 積 | 46 | 1.0000 / 1.0000 | 0 / 0 / 46 |
| [hop](hop/README.md) | 二つの表引きを交互に進める | `pair6` / `hop6` | 積 | 27 | 1.3915 / 1.3911 | 27 / 0 / 0 |
| [rotor](rotor/README.md) | 6ビットの番号をまとめて読む | `rot6` / `pair6` | 積 | 27 | 0.8374 / 0.8378 | 0 / 27 / 0 |
| [hinge](hinge/README.md) | 同じ命令列で短い表の間隔を詰める | `fixed` / `room` | 積 | 39 | 1.9212 / 1.9174 | 34 / 0 / 5 |
| [corpus128](corpus128/README.md) | 公開行列の空の群を除き最大3群を束ねる | `active3` / `direct-or-csr` | 積 | 14 | 2.7795 / 2.7774 | 13 / 1 / 0 |
| [pairtrap](pairtrap/README.md) | 次にもう1群を足せる候補を優先する | `guard` / `gain` | 積 | 24 | 1.0000 / 1.0000 | 6 / 1 / 17 |
| [bases](bases/README.md) | 8表に256通りの非空の形を置く | `lane256` / `apart` | 積 | 30 | 1.0257 / 1.0251 | 2 / 1 / 27 |
| [octets](octets/README.md) | 同じ4列表の積で左の検査と圧縮をまとめる | `word4` / `fast4` | 積 | 27 | 0.9842 / 0.9838 | 0 / 0 / 27 |
| [alternating](alternating/README.md) | 正負の端点を交互に読み列を一つにする | `shared` / `split` | 積 | 33 | 1.0348 / 1.0352 | 12 / 0 / 21 |
| [opening](opening/README.md) | 初回に左を保存する処理を省く | `stream4` / `word4` | 準備込み | 27 | 1.2810 / 1.2812 | 27 / 0 / 0 |
| [braid](braid/README.md) | 表から得た値を使う順を変える | `issue32` / `fold32` | 準備込み | 27 | 1.0439 / 1.0416 | 10 / 0 / 17 |
| [turns](turns/README.md) | 長い区間の中の穴を引く | `signed` / `split` | 積 | 45 | 1.0188 / 1.0187 | 12 / 0 / 33 |
| [arbor](arbor/README.md) | 列ごとの多数派からの差を使う | `center` / `positive` | 積 | 42 | 1.0020 / 1.0019 | 5 / 0 / 37 |
| [bias](bias/README.md) | 同じ12命令で次の表参照を早める | `early` / `control` | 積 | 42 | 1.1687 / 1.1685 | 37 / 0 / 5 |
| [tiles](tiles/README.md) | 8列ごとに表の分け方を選ぶ | `choose` / `sample` | 積 | 42 | 1.0067 / 1.0068 | 10 / 0 / 32 |
| [quads](quads/README.md) | 2項ずつ読む方式と4項ずつ読む方式を比べる | `jump` / `early` | 積 | 42 | 0.9400 / 0.9401 | 17 / 21 / 4 |
| [sprout](sprout/README.md) | 同じ積のまま左の準備を32行ずつに変える | `block` / `jump` | 積 | 42 | 1.0001 / 1.0002 | 0 / 0 / 42 |
| [ribbon](ribbon/README.md) | 短い行をつないで読む | `lines` / `single` | 積 | 42 | 1.1135 / 1.1138 | 23 / 0 / 19 |
| [thread](thread/README.md) | 同じ貪欲な区切りを小さな領域で作る | `bridge` / `greedy` | 積 | 42 | 0.9998 / 0.9997 | 0 / 0 / 42 |
| [pairs512](pairs512/README.md) | 同じ長さの行を256行内でまとめる | `half` / `serial` | 積 | 42 | 1.4974 / 1.4976 | 42 / 0 / 0 |
| [gate](gate/README.md) | 端数と平均で選択方法を比べる | `tail` / `mean` | 積 | 63 | 1.0000 / 1.0000 | 6 / 9 / 48 |
| [position](position/README.md) | 元の行順で次の位置を先に読む | `ahead` / `serial` | 積 | 42 | 1.2866 / 1.2872 | 36 / 3 / 3 |
| [compact512](compact512/README.md) | 16ビットの位置を中間配列なしでまとめる | `fast-half` / `half` | 積 | 42 | 0.9989 / 0.9988 | 0 / 0 / 42 |
| [reclaim](reclaim/README.md) | 使い終わった項の場所に新しい和を置く | `reuse4` / `four` | 積 | 42 | 1.0182 / 1.0176 | 12 / 0 / 30 |
| [unfold](unfold/README.md) | 和を開く位置を全体から32行ごとの計画に変える | `free` / `expand` | 積 | 42 | 0.9937 / 0.9938 | 0 / 3 / 39 |
| [onecol](onecol/README.md) | 右を1列ずつ受け取り三値の読み方を選ぶ | `pick` / `dense` | 積 | 56 | 2.2232 / 2.2224 | 56 / 0 / 0 |
| [emit](emit/README.md) | 一部の和を諦めて次の和を置く | `drop-a` / `fixed-a` | 積 | 42 | 1.0001 / 1.0003 | 11 / 0 / 31 |
| [guardcol](guardcol/README.md) | 非零数を並列に集計して読み方を決める | `guard` / `pick` | 積 | 72 | 1.0000 / 1.0000 | 0 / 0 / 72 |
| [transfer](transfer/README.md) | 新しい入力で途中出力の割当を比較 | `drop-a` / `fixed-a` | 積 | 23 | 1.0259 / 1.0245 | 3 / 0 / 20 |
| [trit](trit/README.md) | 前行をレジスタに残す走査と同じ答えの共有を比較 | `path2` / `unique` | 積 | 26 | 1.1319 / 1.1317 | 14 / 0 / 12 |
| [splice](splice/README.md) | 256行の区画をつなぎ、同じ出力を全体で共有する | `mix2` / `path2` | 積 | 26 | 1.0013 / 1.0012 | 2 / 0 / 24 |
| [book](book/README.md) | 16行まとめる準備と1行ずつの準備を同じ積で比較 | `tile4` / `plain4` | 積 | 26 | 1.0000 / 1.0000 | 0 / 0 / 26 |
| [hold](hold/README.md) | 未使用の30入力で列の和差と前の行の答えを比べる | `plain4` / `ref4` | 積 | 30 | 1.6964 / 1.6951 | 27 / 3 / 0 |
| [gray](gray/README.md) | 三値4個を1回の参照で読む | `walk4` / `mask4` | 積 | 56 | 0.5875 / 0.5874 | 0 / 52 / 4 |
| [narrow](narrow/README.md) | 4桁の巡回から5桁の番号へ | `five4` / `walk4` | 積 | 56 | 1.8185 / 1.8175 | 56 / 0 / 0 |
| [bipolar](bipolar/README.md) | 1行16 Bから20 Bに増やして参照を減らす | `signs674` / `signs44` | 積 | 26 | 0.8624 / 0.8626 / 0.8626 / 0.8626 | 7 / 16 / 3 |
| [overlap](overlap/README.md) | 加算と減算の端数を減らす | `tuned` / `aligned` | 積 | 45 | 1.0085 / 1.0085 | 1 / 0 / 44 |
| [signbands](signbands/README.md) | 符号の表を256行ごとに作り直す | `p256` / `signs44` | 積 | 42 | 1.1653 / 1.1651 | 39 / 0 / 3 |
| [shifts](shifts/README.md) | 区間の切り方を局所的に直す | `local` / `aligned` | 積 | 45 | 1.0085 / 1.0083 | 1 / 0 / 44 |
| [circuit](circuit/README.md) | 4項目と端数で表の読出し直後に残数を減らす | `both` / `stagger` | 積 | 45 | 1.0528 / 1.0536 | 28 / 0 / 17 |
| [passes](passes/README.md) | 左を1ビットに保ったまま2巡に分ける | `rawpass` / `signs44` | 積 | 42 | 1.1446 / 1.1447 | 42 / 0 / 0 |
| [suffixes](suffixes/README.md) | 8列ごとの境界を外して分ける | `live` / `edge1` | 積 | 30 | 1.0086 / 1.0083 | 2 / 0 / 28 |
| [seams](seams/README.md) | 1行16 Bで右の表の境目を重ねる4巡と、別々の表を2巡する方式 | `join4` / `rawpass` | 積 | 42 | 1.2882 / 1.2883 | 42 / 0 / 0 |
| [lanes](lanes/README.md) | 左128符号を4個ずつ検査して圧縮した4巡と2巡。左準備の比較は個別記録を参照 | `lane4` / `lane2` | 積 | 42 | 1.2871 / 1.2870 | 41 / 0 / 1 |
| [votes](votes/README.md) | 少数の誤りを足し引きして直す | `both4` / `right4` | 積 | 42 | 1.0000 / 1.0000 | 1 / 0 / 41 |
| [lanebatch](lanebatch/README.md) | 左128符号を4個ずつ圧縮した4巡と2巡。左準備の計時は行数に応じてまとめた | `lane4` / `lane2` | 積 | 42 | 1.2869 / 1.2869 | 42 / 0 / 0 |
| [laneonce](laneonce/README.md) | 左128符号を4個ずつ圧縮し、2巡と1巡で積を1回 | `lane2` / `lane1` | 準備＋積1回 | 42 | 0.9578 / 0.9579 | 0 / 15 / 27 |
| [lanepair](lanepair/README.md) | 左128符号を4個ずつ圧縮し、2巡と1巡で積を2回 | `lane2` / `lane1` | 準備＋積2回 | 42 | 1.0004 / 1.0007 | 0 / 0 / 42 |
| [lanequad](lanequad/README.md) | 左128符号を4個ずつ圧縮し、2巡と1巡で積を4回 | `lane2` / `lane1` | 準備＋積4回 | 42 | 1.0470 / 1.0470 | 20 / 0 / 22 |
| [bytepasses](bytepasses/README.md) | 8符号の表を出力にも置き、4巡で16回と20回の参照を比較 | `tail16` / `lane4` | 積 | 42 | 0.9628 / 0.9625 | 1 / 19 / 22 |
| [reflected](reflected/README.md) | 全符号反転による半分の表と全表を4巡で比較 | `mirror16` / `full16` | 積 | 63 | 1.0462 / 1.0461 / 1.0462 / 1.0462 | 26 / 9 / 28 |
| [lanetrio](lanetrio/README.md) | 左の128符号を4個ずつ圧縮し、2巡と1巡で積を3回 | `lane2` / `lane1` | 準備＋積3回 | 42 | 1.0296 / 1.0294 | 2 / 0 / 40 |
| [reflectbatch](reflectbatch/README.md) | 反転して半分にした8符号表と4巡を比較し、左の圧縮は一括計時 | `mirror16` / `lane4` | 積 | 63 | 0.9165 / 0.9166 | 0 / 63 / 0 |
| [peel](peel/README.md) | 共通する列を取り出す | `peel16` / `prefix16` | 積 | 30 | 0.8726 / 0.8727 | 4 / 17 / 9 |
| [trifold](trifold/README.md) | 3巡21参照と4巡20参照で、右の表の生成と部分和の読書きを比較 | `tri21` / `lane4` | 積 | 69 | 1.0146 / 1.0146 | 3 / 15 / 51 |
| [grid](grid/README.md) | 表の数を変えたときの共通列の効果を調べる | `peel16` / `prefix16` | 積 | 10 | 2.0386 / 2.0384 | 9 / 0 / 1 |
| [shift48](shift48/README.md) | 48+48+32の3巡と4巡を比較し、端の共有を505枠まで進めたときの費用も測る | `shift48` / `lane4` | 積 | 93 | 0.9782 / 0.9782 | 0 / 12 / 81 |
| [margin](margin/README.md) | 境界付近で2表と4表を比べる | `known2` / `raw4` | 積 | 48 | 1.0383 / 1.0384 | 23 / 9 / 16 |
| [anchor](anchor/README.md) | 共通の1を置く表を変える | `full` / `fixed8` | 積 | 51 | 1.0002 / 1.0003 | 7 / 0 / 44 |
| [found](found/README.md) | 二つの辞書から変換の座標を推定し、同じ原型を小表で足す方式と比べる | `found` / `peel16` | 積 | 10 | 1.2454 / 1.2451 | 8 / 0 / 2 |
| [mend](mend/README.md) | 各列に最大2か所のずれを許して変換を選び、加減算で正確な積に戻す | `mend` / `peel16` | 積 | 23 | 1.1504 / 1.1504 | 16 / 0 / 7 |
| [panel32](panel32/README.md) | 積を変えず、32列の転置、支点の検査、8列の一括分類、入力のビット詰めを比べる | `packed` / `mend` | 積 | 23 | 1.0000 / 1.0000 | 0 / 0 / 23 |
| [pairvote](pairvote/README.md) | 最初の8列にも誤りがある場合、組の多数決と行ごとの補正で変換を回復できるかを測る | `vote73` / `packed` | 積 | 29 | 1.1278 / 1.1276 | 15 / 0 / 14 |
| [splitvote](splitvote/README.md) | 原型の欠けや偏った反転がある辞書で、番号を決める8列を自動で選べるかを測る | `near` / `vote73` | 積 | 36 | 1.1001 / 1.1005 | 21 / 0 / 15 |
| [jump](jump/README.md) | 同じ通常表を8列ずつの分類と32ビット単位の書き出しで準備する費用を測る | `batched` / `small` | 積 | 66 | 1.0000 / 0.9999 | 0 / 0 / 66 |
| [affine](affine/README.md) | 列ごとに0と1を入れ替えた規則を符号付きウォルシュ変換で扱う | `offset` / `near` | 積 | 42 | 1.1563 / 1.1567 | 28 / 2 / 12 |
| [shorten](shorten/README.md) | 8列を追加して256組を超えるとき、分類をやり直さずに番号だけ変える | `stream` / `flat` | 積 | 66 | 1.0000 / 1.0000 | 0 / 0 / 66 |
| [regscan](regscan/README.md) | 同じ1バイトの番号を読み、4基点を行ごとに往復させる | `turn` / `word` | 積 | 46 | 0.9999 / 0.9999 | 0 / 12 / 34 |

ARM1176JZF-Sの1コア、OSなし。日本時間2026年12月27日 21:11から2026年12月29日 20:39までに記録した172系列、1,460,480バッチを再集計した。積に注意印が付いたバッチは0件、準備でカウンターがあふれたのは0件。[各系列の時刻と検査結果](runs.csv)を参照。

各系列で入力と方式の順序を正逆に入れ替え、同じ積の反復を測った。反復の途中で毎回出力を読むと計測が変わるため、計測前の暖機とバッチの最後に、出力の全成分、入力のCRC、領域の境界などを検査する。計測時のRAMイメージは実験ごとに固定し、切替時には開発用の互換イメージへRAM上で復帰する。SD上の起動ファイルは変更しない。

## 実機の時間と区別した記録

[QEMUでRAMの起動と復帰を確認した台帳](replays.csv)には93イメージ、97実験、入力と方式の組が51,645件ある。実機の測定まで終えたのは44,668件。次の13実験、計6,977件はQEMU照合までで、初代Zeroでの速度は未確定。

[duo](../row-order/duo/) · [tags](../row-order/tags/) · [paths](../row-order/paths/) · [hot](../row-order/hot/) · [a32](../row-order/a32/) · [slots](../row-order/slots/) · [relay](../row-order/relay/) · [bundle](../row-order/bundle/) · [nine](../row-order/nine/) · [gap](../row-order/gap/) · [shade](../row-order/shade/) · [varied](../row-order/varied/) · [ledge](../row-order/ledge/)

公開行列以外に、理論の上限を確かめるための人工入力も使う。一般のFP32行列積や学習全体、モデルの処理速度への換算は行わない。

## 手元で再集計する

リポジトリのルートから実行する。Gitの履歴に固定したソースを残している。ボード用バイナリ、モデル、元データそのものは不要。

~~~sh
python3 -B -m unittest discover -s tools/zeroprobe
python3 -B tools/zeroprobe/checkpoint.py --check
python3 -B tools/zeroprobe/table.py --check
python3 -B tools/row_a32_price.py --check
python3 -B tools/row_a32_plan.py --offline --check
python3 -B tools/row_a32_arm.py --offline --check
python3 -B tools/row_a32_report.py --check
~~~
