# 初代 Raspberry Pi Zero の RAM 上で Go の積を測る

[実験の事前計画](../../experiments/2026-12-27-zero-ram.md)と[集計結果](../../results/zero-ram/paint/)を参照。一般の Raspberry Pi 向けインストーラではない。Pi-LLM の開発用カーネル `sara-dev1` が稼働中で、特定の SFM2 モデルを既に読み込み済みの機体に限る。カーネルを RAM で切り替え、同じモデルを保つ。SD のファイルを操作するコマンドはない。モデルを行列積の入力に使うこともない。

## 結果を手元で再集計する

Python 3.11 以降。リポジトリのルートで次を実行する。ボード、モデル、生成済みのバイナリはいずれも不要。

~~~sh
python3 -B -m unittest discover -s tools/zeroprobe
python3 -B tools/zeroprobe/analyze.py paint --check
~~~

`analyze.py` は [元のARM計数](../../results/row-order/paint/arm/counts.csv)とGo側の方式名を突き合わせ、系列番号に対応する実行順を復元する。重複、欠落、配列サイズの変更、起動イメージの混在を拒否する。時刻とボードID、結果の完全性については保存された記録を信頼する。元の計算を独立に再実行する試験は次節を参照。

`paint colex` を除く各実験では `analyze.py` で結果を出した後に `python3 -B tools/zeroprobe/effects.py routes --check` のように対象を指定できる。`effects.py` は主集計を検算した上で、事前に選んだ対について以下を再現する。

- `effects.csv` は入力別、`bands.csv` は比較群別。速度比と変換時間の比は対照を候補で割る。`saved_us` は対照から候補を引いた左変換の差。`first_win_all` は積の判定が速く、かつ全系列で単独時間から回収回数が求まる場合の最大値である。`paid_all` はこの値のある例の数。左と作業域の合計には呼出側の入出力、変換時の一時領域、構造体は含まない。
- `less_miss` は全系列で候補のデータキャッシュミス中央値が対照の95%未満になる条件。`faster_less_miss` はさらに時間の判定も速い場合を数える。イベント数と反復数から得る比の丸めが境界を動かさないよう、整数イベント数の中央値が0.5刻みになることを使って比較する。
- `boundary` はさらに、固定・回転の別に `predictions.csv` と `losses.csv` を出す。予測の正誤は対にした判定で数え、損失は各系列の単独中央値から算出する。保留も損失の計算に含む。
- `strips` の `-eight` は、該当する群のうち隣接群を全て統合できた入力だけの内訳。集計時に全件の行と足し合わせない。

## 複数の実験を照合する

[QEMUの照合記録](../../results/zero-ram/replays.csv)は、実験ごとのソース、イメージと登録表のSHA-256、確認した件数をまとめた。`suite` が同じ実験は同じイメージを使う。`checked` は入力数と方式数の積で、実機で記録した反復回数とは異なる。

[実機の時刻とログの一覧](../../results/zero-ram/runs.csv)は `pairtrap` までの22実験を対象とする。ボードやローカルのビルド資材がない環境でも、以下で全登録イメージの台帳と、実測済みの各実験の入力、方式、反復、集計を検査できる。実験の時間帯の重複、CPUとキャッシュの識別値も照合する。これらの識別値だけで物理的な個体の同一性までは証明できない。

~~~sh
python3 -B tools/zeroprobe/checkpoint.py --check
# 次は全件の再集計を省いて圧縮ログと受領記録を照合
python3 -B tools/zeroprobe/checkpoint.py --receipts-only --check
# 指定した実験までを再集計し、一覧は更新しない
python3 -B tools/zeroprobe/checkpoint.py --through twins
~~~

`--images` を追加すると、無視対象の全ビルド、入力と正解、登録表、QEMU全件照合の記録も調べる。`--through` も `--check` も指定しない場合は、ソースで固定した実測範囲の `runs.csv` を生成する。計測が進んでも、全件を検査して `MEASURED_THROUGH` を更新するまでは公開する範囲を変えない。後続の計測前でもQEMUの登録記録は全件検査する。以上の操作は実機へ接続しない。

## 実験用イメージを組み立てる

Go 1.27.5、Clang と LLVM の objcopy、LLD、QEMU の `raspi0` が必要。Go の起動処理を省くため、実験用ゲストは通常のOS用プログラムとして実行できない。`tools/armprobe` と同じ版の Go でメモリ確保を固定領域内の前進だけに置き換え、標準ライブラリ本体は変更しない。Go の実装が異なるときは作成を中止する。

以下のローカル資材が必要で、生成物と一緒に Git から除外した。

* `../pi-llm` の `link.ld` と `build/sarashina/dev-cold` の `start.o`、`cache.o`、`hal.o`、`target/armv6-none-eabihf/release/libsarashina_zero.a`、`boot/kernel.img`。QEMU が起動を再現するための `build/sarashina/dev/boot/MODEL.SFM`。開発用カーネルのダイジェストは `build/zeroprobe/image.json` に残る。
* `build/row-groups-inputs/*.pmm1`。`row_paint_arm.py`、`row_colex_arm.py`、`row_priced_arm.py --study routes`、`row_biaxis_arm.py` の各計数実験で使った左、右、全出力の正解をまとめたデータ。実行時に1入力だけを計算用領域に置く。

~~~sh
python3 -B tools/zeroprobe/build_probe.py
python3 -B tools/zeroprobe/run.py --direct --smoke
python3 -B tools/zeroprobe/run.py --smoke
python3 -B tools/zeroprobe/run.py --family paint
~~~

実測時のイメージは組ごとに固定している。最初の `paint colex routes biaxis` は `95ff187a` のソースで作った `build/zeroprobe` を使用した。新しいソースで同じ入力の正しさを検証できても、再ビルドされたイメージの命令配置は異なり得る。異なるイメージの測定値は同一系列に足さない。

表の配置と高速な走査の実験は別の `build/zeroprobe-layout` を使う。先に `python3 -B tools/row_zero_arm.py layout` と `python3 -B tools/row_zero_arm.py fast` で両組の計数を検証する。入力は上記の paint と routes の一部を使う。

~~~sh
python3 -B tools/zeroprobe/build_probe.py --suite layout
python3 -B tools/zeroprobe/run.py --direct --smoke --family fast
python3 -B tools/zeroprobe/run.py --family fast
python3 -B tools/zeroprobe/run.py --family layout
~~~

この版（`12c41de9`）からQEMUはシリアルの起動応答を待ってから検査を始める。USB接続時にはシリアル用の端子設定を変更しない。復帰時には整列に関する制御レジスタの2ビットを起動時の値に戻す。

出力の[再利用と切替点の試験](../../experiments/2026-12-27-zero-boundary.md)は `build/zeroprobe-boundary` に分けてある。

~~~sh
python3 -B tools/row_boundary_arm.py --check
python3 -B tools/zeroprobe/build_probe.py --suite boundary
python3 -B tools/zeroprobe/run.py --direct --smoke --family boundary
python3 -B tools/zeroprobe/run.py --family boundary
go tool objdump -s '^main.repeatBoundary$' build/zeroprobe-boundary/board.elf
~~~

`boundary`（`14d0e85a`）は同じ積を出力先だけ変えて呼ぶ。固定・回転に共通の反復ループは `AND $3` で面番号を決め、面間隔を掛けたオフセットを用い、同じ場所から `BLX` で計画を呼ぶ。4面を一巡できるように反復回数は4の倍数。最後に固定なら0面だけが正解で残り3面は反転値、回転なら4面全てが正解のはずである。各面に終端の印を設ける。単独の積を数える `row_boundary_arm.py` は反復の外側の処理を含まない。

[等間隔の表の実験](../../experiments/2026-12-27-zero-strips.md)には `build/zeroprobe-strips` を使う。今回はローカルの開発用生成物に一部欠落があり、Pi-LLM の `d865307` から別の作業ディレクトリで `SARA_QPU=1 SARA_DEV=1 SARA_DEV_V1=1` の構成を再作成した。開発用モデルは既存コピーとサイズ、CRCを照合した。開発用カーネルには先に保存した `return.bin` を用い、`boundary` のフロントエンドを新しいオブジェクトで再リンクして、以前のものとの全バイト一致を確認した。別のルートを使う場合はイメージ作成とQEMUの両方に `--pillm ディレクトリ` を追加する。

~~~sh
python3 -B tools/row_strips_arm.py --check
python3 -B tools/zeroprobe/build_probe.py --suite strips
python3 -B tools/zeroprobe/run.py --direct --smoke --family strips
python3 -B tools/zeroprobe/run.py --family strips
~~~

以降の実験 `rows23 radii streams23 pascal twins trios switch23 stage23 census hop rotor hinge corpus128 pairtrap bases suffixes votes peel grid margin anchor duo tags paths` は、それぞれ同じ名前の `--suite` と `--family` を指定し、イメージを分けて保存する。実際に使ったソースのコミットは上の照合記録を参照。最初に各 `tools/row_実験名_arm.py` の計数用の入力を用意する。公開原本については [corpus128 の手順](../../results/row-order/corpus128/)を参照。例として `trios` の場合は次の通り。

~~~sh
python3 -B tools/row_trios_arm.py --check
python3 -B tools/zeroprobe/build_probe.py --suite trios
python3 -B tools/zeroprobe/run.py --direct --smoke --family trios
python3 -B tools/zeroprobe/run.py --family trios
~~~

`hot` までの各イメージのソースは[台帳の `source` 列](../../results/zero-ram/replays.csv)を参照。`duo`、`tags`、`paths`、`hot` は個別のイメージである。現時点の `bases` 以降の記録はQEMU照合で、実機時間は未収録。たとえば `hot` の組合せは26入力×9方式。開発用資材を別の場所に置く場合、ここでは `build/zeroprobe-local` を例にする。エミュレーションにはその下に `link.ld` と上記と同じディレクトリ構成の資材が必要になる。Gitには含めていない。

~~~sh
python3 -B tools/zeroprobe/build_probe.py --pillm build/zeroprobe-local --suite hot
python3 -B tools/zeroprobe/run.py --pillm build/zeroprobe-local --family hot --direct --smoke
python3 -B tools/zeroprobe/run.py --pillm build/zeroprobe-local --family hot
~~~

`--direct` でゲストに直接入る。通常の実行は元の開発用カーネルから始める。QEMUではUART、実機ではUSB CDCを使う。古いカーネルの開発用プロトコルで32 KiB以内の断片ごとにCRCを確認し、全体のCRCが一致してモデルの転送を求められなかった場合だけ実行する。QEMUは破損フレーム、登録外の要求、回数の異常、異なる復帰先、PMUの誤使用を拒否する試験も行う。

全件実行と復帰に成功するとイメージと登録入力のSHA-256、検証した件数を `replay-*.json` に残す。この記録を確認してから `--hardware --family paint` を同じプログラムに渡すと実機で2系列を測る。既存の記録は上書きしない。`--replicate` は追加2系列用。実験の間は Pi-LLM と同じ排他ロックを取る。`--hardware --restore` は同一のモニターを識別できた場合だけローカルに保存していた復帰先へ戻す。転送を再開したり別のイメージを送ったりしない。通信不能なら電源再投入でSDの元の起動先に戻る。

## 測っている区間

1. 登録済みの入力とCRCが一致することを確認する。Go の作業領域の上限はモデル領域より手前に固定した。
2. 左行列の変換を1回測る。左の保持量、一時作業域、準備時のアリーナ増分を検査する。
3. 全出力に正解のビット反転を書き、1回暖機して全要素を照合する。もう一度反転して、出力を書かない実装を検出できるようにする。
4. 同じ右辺で積を所定回数繰り返す。毎回の右表生成と出力書込みも含める。コールと振り分けを含む区間全体を機体のタイマで測り、回数で割る。PMUはその外側でタイマ読出しも含めて測る。USBを処理するポーリングはこの間停止している。
5. 最後の積で全要素を照合し、出力と作業領域の終端の印、積のアリーナ増分がゼロ、入力のCRCが不変であることを確認する。反復の途中ごとの結果は読み戻さない。失敗した要求には計測結果を返さない。

Go のコードと静的データは `0x00400000` から `0x00808000` 未満。Go のスタック上端は `0x00d00000`。受信、入力、出力、作業用に `0x01000000` から4 MiBずつ、計16 MiB を確保する。アリーナは `0x02000000` から `0x04000000` 未満。モデルは `0x05000000` から。復帰先のコピーには既存の開発用ローダーの領域を使う。転送先アドレスをホストから指定する機能はない。

[2表と4表の並べ替え実験](../../experiments/2026-12-28-zero-duo.md)の `duo`、[1ビット差の実験](../../experiments/2026-12-28-zero-tags.md)の `tags` と[最小修正の実験](../../experiments/2026-12-28-zero-paths.md)の `paths`、[頻出語の実験](../../experiments/2026-12-28-zero-hot.md)の `hot` では、PMUの第0カウンターだけを `0x02`（データ依存に伴う停止サイクル）に切り替える。列名は `setup_dep`、`product_dep`、集計では `dep1` 等。ビルド時に固定し、ホストはイメージの指定、実機は停止直前のイベント番号を照合する。第1カウンター `0x0B`（データキャッシュミス）は共通。以前の第0カウンター `0x0A`（アクセス回数）とは意味が違う。

大きい入力の `grid`、`anchor`、`duo`、`tags` は同じ範囲の中で、受信と入力に各10 MiB、出力と作業用に各4 MiB、アリーナに20 MiBを使う。開始位置は順に `0x01000000`、`0x01a00000`、`0x02400000`、`0x02800000`、`0x02c00000`。最大65,536行、入力とコマンドの長さ、出力と作業用の末尾の検査語、準備の確保量を確認する。アリーナ上端とモデル領域は共通。受信幅はイメージのビルド時に固定される。

復帰時は組込み済みの開発用イメージのCRCを転送前後に照合し、RAM起動したカーネルのイメージCRC、モデルCRC、待機状態を確認する。SD起動時のカーネルを読み出したものではなく、同じ形式のローカルビルドを使う。SD起動時のCPUやGPIOの全状態、対話中の一時状態までは再現しない。
