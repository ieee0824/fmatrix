# 値の表、位置の記録、表を作る時間を別々に比べる

2026年12月27日。二値の左行列 $A$ と符号付き8ビットの右4列 $B$ の積を扱う。左を一度変換し、異なる右に何度も掛けられる場合を想定した。計算は1スレッドで行い、出力は元の行順の符号付き32ビット4列。今回の合成行列は、圧縮方式の強みと欠点を切り分けるために作ったものも含む。

## この時点の結果

| 比較する量 | 具体的な結果 | 適用範囲 |
|---|---|---|
| 積の実時間 | `quick-r` の `ragged` に対する速度比の中央値は1.118倍と1.172倍。両起動で速い15件、遅い0件、保留25件 | [M2で測った40入力](../results/chain-row-inside-native/)。左変換は別、右の準備は毎回含む |
| 表の幅 | 最小239語、1,912 B。非負の部分和だけを使う対照は376語、3,008 B | [特定の128列・3,840行](../docs/TWO_READ_239.md)、1行につき2語の固定加減算 |
| 実際に読む量 | 4個の読直しを避け、出力1行の2語を32 Bから16 Bへ。表を作る読出し費用は別 | [ARM1176、3入力4方式での前後比較](../results/row-order/paint/arm/loads.csv) |
| 左変換の命令数 | `fence` を `both` で割った中央値が2.009。30件のうち28件で減少。積の命令数は28件で同数、2件で6命令増加 | [ARM1176、経路選択](../results/row-order/translate/priced/fence/routes/arm/) |
| 固定表の最小容量 | 20列から7点を選ぶ77,520行を8区間で出すとき22,556語。単一の幅だけを調整した構成より104語少ない | [全組合せの昇順、区間内の補正と正逆の読出し](../docs/COLEX_NESTED.md) |

QEMUの命令数を実機の秒数や速度倍率に読み替えない。左変換の軽量化は一度限りの費用に効き、積のループは同じこともある。

## 3組の相互検討から何が残ったか

### 二つの数を足す表と、直接三つまで足す行指示

グラフと計算手順の担当は、[着色された組に必要な補正](../tools/exploration/rivals/seventeenth/graph/PARTIAL.md)を木に記録し、表と行指示を分けて実装した。色が1周で打ち消せない閉路を含むと失敗する。符号化担当の直接加算にも同じ入力を渡し、2語に絞る利点を調べた。さらに色の最上位ビットだけを指示に入れ、左の補助表を256 Bに収めた。

3,840行の混合順では、`pocket` は左6,016 B、外部作業表なし。`paint16` は左8,037 B、作業表1,912 B。既存の `direct-or-csr` は左31,232 B、作業表なし。積はQEMUで順に562,897、402,413、159,049命令だった。[64,512条件でのキャッシュ模型](../results/row-order/paint/arm/)でも、ミスの減少と実行命令の減少を分けられた。

[実装と範囲](../docs/PAINT.md) ・ [入力を固定した計画](2026-12-27-paint.md) ・ [順列だけを5,024 Bで残す別実験](../tools/exploration/rivals/seventeenth/table/ROUND3.md)

### 左の変換を前後から試す

符号化担当の[短い参照に絞った前向き探索](../tools/exploration/rivals/seventeenth/codec/ROUND2.md)と、表の担当の[右隣で解いた区間の左への延長](../tools/exploration/rivals/seventeenth/table/ROUND2.md)を同じ価格関数で試した。[制限なしの構成](../docs/ROUTES.md)は最小バイト数を保ち、同額なら加減算数を最小にする。最後の探索まで親8個に絞った `both8` は104件中9件で記録が9〜577 B大きくなった。近似しているのは記録の長さだけである。

[比較計画](2026-12-27-routes.md) ・ [104件の選択経路](../results/row-order/translate/priced/fence/routes/profiles.csv)

### 表の一部分を繰り返し読み、出力を順番どおりに作る

構築担当と区間分割担当が、[群と帯の数による下界](../tools/exploration/rivals/seventeenth/build/REVIEW3.md)と[差記号、先行研究、任意切断の検討](../tools/exploration/rivals/seventeenth/modes/RELATED2.md)を突き合わせた。幅を変える層を一つに限ると不十分な反例から、各層の幅を一緒に選ぶ動的計画を得た。

$n\le63$、$2\le a\le\lfloor n/2\rfloor$、$1\le r\le n-2a+2$ の20,305条件で、構成と下界が一致したのは19,825条件。43列以下はこの範囲で全て一致。残る480条件と、最初の1区間を減らす下界を何段も繰り返す一般化は未解決。[幅を選ぶ式と検算](../docs/COLEX_NESTED.md)に証明と有限チェックを分けて記した。[22列11点、2,332〜2,575語の244容量](../docs/COLEX_SHELF.md)は別の証明で最少区間数が分かっている。

## 負荷の取り扱いと再現

M2での積の時間には両起動で5%を超え、正逆の測定と時限検査を通った比較だけに勝敗を付けた。`quick-r` と密な積の比の中央値は3.269倍と3.294倍だが、速い15件、遅い9件、保留16件である。左変換の注意印が一方の起動で16.2%に達したため、[事前の手順](2026-12-27-setup-load.md)に従い同じバイナリで2起動を追加。元の測定も残した。密な積に勝った15件では、準備費を回収する回数の中央値は314回から324回に変わった。[4起動の照合](../results/chain-row-inside-pack-native/four-summary.csv)

この区切りでは `paint` と `routes` のM2用実行ファイルを同じソースから準備し、正誤検査で全48入力×18方式と104入力×14方式を確認した。両系列のM2の実時間や、初代Zero実機での秒数は上の結論に含めていない。

~~~sh
go test ./...
go test -tags purego ./internal/indexpanel
go test -tags chainbench ./cmd/chainbench ./internal/indexpanel
FMATRIX_ORDER=full go test -count=1 -run '^Test(GroupRuns|Nested|IdealTables|Stream)' ./tools/exploration/rivals/seventeenth/ordercheck
FMATRIX_STEPS=full go test -count=1 -run '^Test(Forward|Carry|Routed)' ./internal/indexpanel
python3 -B -m unittest discover -s tools -p 'test_*.py'
python3 -B tools/row_paint_loads.py --check
python3 -B tools/row_paint_arm.py --offline --check
python3 -B tools/row_paint_arm.py --offline --replay --check
python3 -B tools/row_priced_arm.py --study routes --offline --check
python3 -B tools/row_setup_recheck.py inside --check
~~~
