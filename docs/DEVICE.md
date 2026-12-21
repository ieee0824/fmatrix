# Pi Zero の起動とUSB転送

対象は [BCM2835搭載の初代 Raspberry Pi Zero / Zero W](https://www.raspberrypi.com/documentation/computers/zero.html)。OS、LinuxのUSBガジェット、常駐するPC側サーバーは不要。SDにあるVideoCore起動ファイルから常駐モニター（現在のカードは `fmrecov.img`）を読み、ARM1176のVFPv2・MMU・キャッシュを有効化する。GPIO14/15を使うUARTと、ポーリング式のUSB CDC ACMを備える。起動・USB処理は同じ作業環境の `pi-llm`、そのUSB処理の元は `FIDO2-sim`。レジスタの仕様は [BCM2835 ARM Peripherals](https://pip-assets.raspberrypi.com/categories/579-raspberry-pi-zero/documents/RP-008249-DS-1-bcm2835-peripherals.pdf) に基づく。

## 今回のSDカード

16 GBの既存FAT32カードにOSを追加せず、パーティションを維持した。元の `kernel.img` とBroadcomの起動ファイルを残し、`config.txt` の `kernel=` 行だけを切り替えた。

| 起動先 | 設定の保存先 | 役割 |
|---|---|---|
| `kernel.img` | `CONFIG.BAK` | 元の用途 |
| `fmatrix.img` | `FMV1.BAK` | 最初のFMatrixモニター |
| `fmrecov.img` | `config.txt` | 現在のモニター。USB再試行、ACT点滅、初期アプリ第14版を内蔵 |

使用中のモニターは[復旧版のソース](../firmware/monitor.c)に対応するタグ `pi-recovery-v1` で作成した。以前の用途へ戻す場合は、Piの電源を切ってSDをMacで開き、該当する設定ファイルの内容を `config.txt` に戻す。計算プログラムの世代は `FMATRIX0.BIN` と `FMATRIX1.BIN` の中で管理している。通常のUSB更新ではモニターと起動設定を変更しない。

USB接続には電源専用の PWR IN の隣にある USB データ端子を使う。Macでの通常の接続先は `/dev/cu.usbmodemFMZERO11`。複数台ある場合は `-port` を指定する。ほかのプログラムで同じポートを開いたままにしない。

### USBが認識されないとき

復旧版は [DWC2のソフト切断](https://github.com/torvalds/linux/blob/v6.12/drivers/usb/dwc2/gadget.c) を使って接続開始を明示する。初回の構成に失敗すると、USBコントローラへ給電できている場合に限り約4.5秒ごとに最大4回再初期化する。ハブの給電は操作しない。正常な接続中には実行しない。

緑のACT LEDは起動直後に点灯する。待機中は3秒ごとに次のパターンを繰り返す。短い点滅はその起動中に到達した最も進んだ段階を示す。長い行列積の最中はポーリングが止まり、LEDも途中で止まる。計算完了まで待ってから確認する。

| 発光 | 状態 |
|---|---|
| 長めに1回（約0.75秒） | USB構成完了。Macで `build/fmctl status` を実行できる |
| 短く1回（約0.12秒） | 起動したがUSB初期化が完了していない |
| 短く2回 | USB初期化完了 |
| 短く3回 | バスリセット受信 |
| 短く4回 | 制御要求を受信 |
| 短く5回 | アドレス設定要求を受信 |

USB未構成時はUARTからも同じプロトコルを使える。GPIO14が送信、GPIO15が受信、115200 bps、8N1。実ボードで確認した通信はUSB、仮想機で確認した通信はUART。復旧版のSDへ切り替えた後に、第3世代の第14版が実機で起動し4方式すべての積が一致した。[保存と起動のログ](../results/pi-deploy.log)を参照。

## ビルド

Go 1.27.5、Homebrew LLVM 23 の clang と llvm-objcopy、LLD 20、QEMU 11.1.2 で確認した。ホストのUSBクライアントはmacOS用。Goの行列ライブラリは単体で使える。以下はプロジェクトのルートで実行する。

```sh
mkdir -p build
go build -buildvcs=false -o build/fmctl ./cmd/fmctl
sh firmware/app.sh
build/fmctl status
build/fmctl check
```

`firmware/app.sh` は更新用の `build/app.bin` だけを作る。新しいモニターを生成する `sh firmware/build.sh` は初期SD用であり、更新のたびに行う必要はない。新しいモニターでは初期アプリも再リンクするため、SDに最初に置いた初期版のモニターとサイズが異なる。LLDの場所を変える場合は `LD_LLD` を指定する。

## プログラム更新

`install` は検証済みのSD上の内容を直ちに有効化する。通常の更新には再起動もケーブルの抜き差しも不要。同じターミナルから次の順で確認する。ベンチマークや分割転送中には別のプロセスからコマンドを送らない。

```sh
build/fmctl ram
build/fmctl check
build/fmctl install
build/fmctl status
build/fmctl check
```

- `ram` は即時実行用の置き換え。SDの世代番号とスロット番号は変わらない。電源を落とすと失われる。
- `install` は、専用の2ファイルのうち現行版でない方に書き込み、内容を比較してから世代ヘッダを確定し、最後にCRCと全体を読み戻す。対象は計算アプリで、常駐モニター、ブート設定、旧 `kernel.img` は書き換えない。クライアントは応答と直後の状態を読み、世代・スロット・サイズ・CRCを確かめる。同じアプリも再インストールできるため、応答を失ったときは再送前に `status` で世代番号とCRCを確認する。
- `reboot` は起動試験専用。最初のモニターで再起動後にUSBのアドレス設定が失敗した事例がある。抜き差しできない環境では使わない方がよい。`sh firmware/reboot.sh` で作る短い再起動用アプリをRAMだけに転送し、BCM2835ウォッチドッグでPiをリセットする。[LinuxのBCM2835ウォッチドッグ実装](https://github.com/torvalds/linux/blob/master/drivers/watchdog/bcm2835_wdt.c) も参照した。応答を失ったら、まず再認識を待って `status` を読む。104 Bの仮アプリのままなら通常の計算アプリを `ram` で読み直す。再起動アプリを `install` しない。
- 計算アプリは0x01000000で動くARMコードで、上限は523,264 B。アプリに実行権限の制限はない。既知のソースからビルドしたものだけを使う。
- `.local/update.key` とSDイメージはGit管理外。16バイトの更新用トークンを信頼できる場所に保管する。物理接続を前提としており、トークンはUSBで平文転送され、SD上でも読める。CRCは破損検出用。署名付きセキュアブートや秘匿通信は実装していない。信頼するMacだけにつなぐ。

## 転送と検査

16 Bのリトルエンディアンヘッダで、順にマジック値 FMX1、操作番号（応答ではエラー番号）、データ長、ペイロードのCRC32/IEEEを送る。操作番号は1が状態、2が計算、3がSD更新、4がRAM更新。応答エラー1はCRC、2は操作・イメージ・マウント条件、3はSD更新、4はアプリ入力、5はキー不一致。1要求ずつ応答を待つ。

計算用リクエストは6個のuint32（方式、m、k、n、繰返し数、結果省略フラグ）とデータ。通常はB、Aの順、両辺圧縮時は左ストリーム長、A、Bの順。応答は経過µs、繰返し数、出力チェックサム、アプリ版番号、その後にCが続く。転送の往復時間にはプロトコル処理、応答のチェックサム計算、待ち時間も含む。

| 番号 | 方式 | 保存・計算 |
|---:|---|---|
| 0 / 1 | ijk / ikj | FP32の単純三重ループ |
| 2 | panel | Cの2×4タイル |
| 3 | literal / scaled / joined | 左辺の辞書から直接計算 |
| 4 | compact | 16行ごとに部分展開 |
| 5 | vfp | 2×8、VFPv2のスカラー積和 |
| 6 | compact32 | 32行と8列を部分展開しVFPで計算 |
| 7 | dsp | 符号付きバイトの2×2整数積 |
| 8 | large | Pi内で入力を生成する大規模試験 |
| 9 | fused / literal-fused | 128代表・最大16組の部分積を一括合成 |
| 10 | stripe | 32列ごとに右辺を詰め替えて全行で再利用 |
| 11 | patch | 一括合成してから値の違う箇所を補正 |
| 12 | wide / adaptive | 右辺を最大256列ずつ復元して全行で再利用 |
| 13 | packed | wideと同じループの非圧縮対照 |
| 14 | combined | 左辺の辞書と可逆な右辺を一度ずつ読み込む |
| 15 | scaled8 | 2のべき乗の指数を3方向に分け、整数積の後に出力の指数を補正（第15版以降） |
| 16 / 17 | RAM転送 / 再実行 | オフセット指定の分割送信・キャッシュ利用 |
| 18 / 19 / 20 | 大容量転送 | 分割入力、計算、範囲指定の結果取得 |
| 21 / 22 | dsp-slab / scaled8-slab | 深さ64の符号拡張を再利用する整数積（第16版以降） |
| 23 | adaptive24 | 24ビット整数の先頭ビットを使った復元（第17版以降） |
| 24 / 25 | row16 / row16-combined | 16ビットの行参照、後者は右辺も圧縮（第18版以降） |
| 26 / 27 | ternary / signs | 三値の符号とゼロ情報、後者はゼロの出る位置をまとめる（第19版以降） |
| 28 | 分割した結果を可逆圧縮して取得 | FP32の出力を保持したまま小さく送れる区間だけ圧縮（第20版以降） |
| 29 / 30 | affine8 / affine8-slab | 画素などを符号付きバイトと原点・尺度に分け、整数のまま補正（第21版以降） |
| 31 | csr8 | 両辺を行ごとの非ゼロ位置とバイト値で表す（第22版以降） |
| 32 | tile8 系列 | 疎な外積の局所位置とバイト値を保持し、一致する入力を共有（第22版以降） |
| 33 / 34 | pair8 / pair8-full | 非空の2項を32ビットのマスクで管理。前者だけ先頭一致部分の対称性を利用（第23版以降） |

`bench` は各方式の入力を最大8個のRAMスロット（1個8 MiB−8 B）に送信する。測定中は実行指示だけを送る。結果の全量照合は各方式の最初の1回。以降はチェックサムを照合する。スロットは全容量を事前に初期化せず、転送した範囲だけ書く。`large` を実行するとスロットは無効になる。

`bench` の `joined` と `fused` は指定幅（`-width`、既定32）の辞書をGoで構築し、結合可能な隣接グループを結合する。同一の転送形式で実行ループが違う。`row16` も同じ辞書から作り、参照の配置を変える。`literal-fused` は完全一致だけを認め、`-span` の幅で符号化する。`patch` の補正は `-span` の固定幅。実行できない辞書は測定対象から外れる。`large` はPi内で符号化し、`-span` に従う固定幅の実装である。

## ファイルの行列積と容量

`mul` の各次元は1〜8192。行列は行優先、リトルエンディアン、ヘッダのないFP32ファイル。有限の正規値と0を受け付ける。既存の出力ファイルは上書きしない。結果を返す前に要求全体をRAMに保持する。

- 計算量上限は 2³⁶ 積和、入力は圧縮後のヘッダ込みで129 MiB以下、出力は64 MiB以下。4096角の非圧縮2入力と出力もこの範囲。ファイルを使う最大寸法でのUSB実測とPi内生成の `large` による大規模計測は区別する。
- 入力が8 MiB−8 Bを超える、応答が8 MiBを超える、積和数が20億を超える場合は大容量経路に切り替わる。`-stream` で明示指定も可能。USBで入力を最大4,064 Bずつ送ってからPiで1回計算し、出力を第14版以降では最大512 KiBずつ取得する。第10〜13版の場合は16 KiBずつ取得する。フラグメントのCRC、入力ID、位置、再構成した全体のチェックサムを確認する。計算結果の取得まで他のプログラムから操作を挟まない。アプリの更新と電源断で入力・出力は失われる。行列の一時保存にはSDを使わない。
- 小さい要求はRAMスロット0へ分割送信し、通常の計算要求で結果を返す。大容量経路とRAMスロットは同じ領域の一部を共有する。通常の計算へ戻ると古いスロットを無効化する。`bench` は各スロットを使う前に送信し直す。
- `-format auto` は転送時に元の入力より小さくなる表現を試す。符号表現、符号付きバイト、左辺の辞書と右辺の可逆パネル、[3方向の倍率付きバイト](AXES.md)、[原点の補正を使うバイト表現](PIXELS.md)、可逆パネルの順。符号表現は深さ32以上でゼロの情報が末尾の空きに入る場合、または深さ256以上で追加が1語までの場合に限る。辞書の試行は24行以上・深さ8以上。バイト形式が選べた場合や、辞書の左辺が半分未満になった場合などは残りの探索を省く。選べなければ `stripe` を使う。
- 対応アプリでは深さを4の倍数に切り上げて64以上のとき、`dsp` と `scaled8` に符号拡張を再利用する `-slab` 版を使う。第17版で `adaptive24`、第18版で `row16-combined` を優先する。自動選択の条件は実測から決めた目安で、最速の保証はない。
- `-format memory` は上記方式に加えて `ternary`、`patch`、左辺だけの辞書、`csr8`、4種類の幅の `tile8`、隣り合う2項をまとめる `pair8` を試す。小行列や三値でもこれらを候補に含め、使用可能な候補の中で入力バイト数を最小にする。Macでの準備時間とピークメモリは増える。Piでの作業領域や出力は選定基準に含めない。
- 手動選択の `dense` は `vfp`、`dict` は `joined`、`compact` は `compact32` に対応。ほかは `stripe, packed, fused, combined, patch, dsp, wide, adaptive, scaled8, dsp-slab, scaled8-slab, adaptive24, row16, row16-combined, ternary, signs, affine8, affine8-slab, csr8, tile8-16, tile8, tile8-64, tile8-128, tile8-separate, pair8, pair8-full` を使える。入力が表現できない場合はエラーを返す。辞書表現の1グループは128代表が上限。画像用の疎な形式は両辺が0〜255の整数のときに使える。

### ファイルを使う例

```sh
go build -buildvcs=false -o build/fmfiles ./cmd/fmfiles
build/fmfiles -dir build/sample -m 128 -k 128 -n 128
build/fmctl -m 128 -k 128 -n 128 -a build/sample/a.f32 -b build/sample/b.f32 plan
build/fmctl -m 128 -k 128 -n 128 -a build/sample/a.f32 -b build/sample/b.f32 \
  -out build/sample/c.f32 -verify mul
```

`fmfiles` の出力ディレクトリと `mul` の出力ファイルには新しい名前を指定する。サブコマンドの前にオプションを書く。`plan` は実際に圧縮して入力、変換後、出力のバイト数を表示する。USBには触れず、現在のクライアントが想定する最新アプリを基準にする。`mul` は新しい形式が選ばれた場合に小さな積でアプリの版を調べ、旧版への自動転送では利用可能な形式を改めて選ぶ。要求が大きすぎる場合には送信前に停止する。

`-json` は `plan` と `mul` の出力を機械可読にする。`prepare_ns` はMacの圧縮・整形、`transfer_compute_ns` は入力送信から出力再構成まで、`device_us` はそのうちPi内の積。時間単位が異なる。分割経路では `upload_ns`、`command_ns`、`download_ns` を区別し、通常経路では応答に結果全体が含まれるので `command_ns` が受信を含む。計時にファイル読み書きと参照計算は含めない。`-verify` は計算した出力をすべて検査してからファイルへ書く。整数経路ではFP64をFP32に1回丸めた値との一致も検査する。

大きいファイルには `-progress` が使える。進捗は標準エラーに出力し、`-json` の結果とは分ける。送信済みバイト数、計算の開始、受信と復元が終わったバイト数、Macの検算が済んだ行数の順に表示する。Piの計算中は結果が戻るまでメッセージが止まる。進捗表示のための追加のUSB通信は行わない。計測時には既定で表示しない。

### 結果のUSB転送も減らす場合

`mul` に `-pack-output` を付けると、小さい積でも分割転送を使う。第20版以降では、入力ID・位置・復元後の長さを指定して結果を取得する。返却区間ごとに、入力ID・位置・元の長さ・圧縮の有無の4語が先頭にある。第14〜19版など圧縮返却に対応しない分割転送版では、通常の取得要求に切り替える。

- 各区間は最大512 KiB。256要素単位で、全て正のゼロ、共通の2のべき乗に対する符号付き1〜3バイト整数、FP32のいずれかを選ぶ。[Piでの圧縮](../firmware/result.h) と [Goでの復元](../cmd/fmctl/result_darwin.go) を参照。縮まない区間はそのまま送る。負のゼロ等を含む記録もビット列のまま扱う。
- `returned_bytes` は結果区間のデータ部分の合計。各区間のヘッダ、USBのフレーム、再送は含めない。`packed_chunks` は実際に圧縮して送った区間の数。`download_ns` はPiでの圧縮、受信待ち、Macでの復元と全体のチェックサム検査を含む。縮まない入力では処理が増える。
- Piは再読出しに備えて元の出力をRAMに保持する。出力の上限は圧縮前で64 MiB。ディスクに書くファイルも通常のFP32で、圧縮して送ってもバイト列は同じ。

```sh
build/fmctl -m 128 -k 128 -n 128 -a build/sample/a.f32 -b build/sample/b.f32 \
  -out build/sample/returned.f32 -pack-output -verify -json mul
cmp build/sample/c.f32 build/sample/returned.f32
```

## キャッシュ計測

実機の `bench -pmu`（フラグはサブコマンドの前）は検証用の最初の実行のあと、結果省略フラグを2にする。第12版以降は40 Bの応答として従来の16 Bにサイクル数、データキャッシュのアクセス数とミス数、オーバーフロー、MIDR、キャッシュ種別を付ける。[ARM1176技術リファレンス](https://wiki.amperka.ru/_media/rpi%3Araspberry-pi-zero%3Abcm2835-arm1176jzf-s_reference-manual.pdf) と [Linux のARMv6 PMU定義](https://github.com/torvalds/linux/blob/v6.12/drivers/perf/arm_v6_pmu.c) のイベント0x0a、0x0bを参照した。PMU割込みは使わない。カウンターは32ビット。無効なサンプルは生ログに残し、計数値の集計から外す。計時とカウンター操作の境界には数命令分の差がある。仮想環境でこのフラグは使用しない。

## 復帰手順

起動時は2ファイルのヘッダとアプリのCRCを調べ、正常な最新世代を使用する。両方が無効ならモニター内の初期アプリで起動できる。CRC上正しいが計算中に停止するアプリの場合は、再起動後に実行要求を送る前に既知の正常版を再インストールする。モニター自体を更新するにはSDをMacに戻す。

今回の書き込み先は既存のMBR・FAT32のSDHCカード。モニターは `FMATRIX0.BIN` と `FMATRIX1.BIN` の固定サイズ、マーカー、キー、クラスタ範囲、重なりを確認してから対象ファイルの内容だけを更新する。FATやディレクトリは更新しない。突然の電源断に対するSDカード内部の完全性までは保証できない。

## QEMUでの試験

```sh
sh firmware/build.sh
go build -buildvcs=false -o build/fmctl ./cmd/fmctl
python3 tools/emulate.py
python3 tools/virtual_test.py
python3 tools/usbcheck.py
python3 tools/virtual.py check
```

一時的なスパースファイルに仮想FAT32を作り、[QEMUのraspi0モデル](https://www.qemu.org/docs/master/system/arm/raspi.html) で検査する。UARTでモニターを操作し、キー拒否、RAM更新、SD更新、再起動後の選択、破損した新世代からの復帰を試す。実カードにはアクセスしない。QEMUの命令実行時間は[実機のサイクル時間を模擬しない](https://www.qemu.org/docs/master/devel/tcg-icount.html)のでベンチマークには使用していない。


`tools/virtual.py` は専用の擬似端末だけを開き、通常と同じGoクライアントとARMコードを使う。実機が使えないときも、`build/fmctl` の代わりに `python3 tools/virtual.py` と書いて `status`、`check`、`mul` を試せる。仮想SDはコマンド終了時に消える。表示される時間は実機の性能データとして使えない。`virtual_test.py` は両方の転送経路とSDの更新を検査する。
