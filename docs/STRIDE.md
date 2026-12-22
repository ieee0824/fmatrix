# 同じ行列で行末の余白だけを変える

[12月22日の記事](https://blog.ast.moe/blog/2026-12-22/)では、GPUの[4組の所要時間](https://blog.ast.moe/files/2026-12-22-sarashina/tiles.csv)を積和1回あたりに換算すると、幅4096が幅1280の8.47〜9.85倍だった。ここでは同じ幅、同じ値で余白だけ変える。対象はApple M2の単一スレッド。VideoCore IVのボトルネックは特定できない。

[記事の時間表](https://blog.ast.moe/files/2026-12-22-sarashina/timings.csv)を再計算すると、方式Eの続きの生成は3問各5トークンで1個あたり平均20.007212秒、うち `unpack_s` は平均18.122421秒（90.58%）。GPUの実行と一部が重なるので、展開を省いてこの秒数をそのまま差し引けるとは限らない。[4ビット同士を詰めた状態での内積](LOWBIT.md)では、符号化済みのバイトを次の計算にそのまま使える場合の効果を別に測る。記事のrANSで圧縮したファイルをそのまま読めるわけではない。

## 観測

- 1バイトの重みを16行ずつ、各行の4要素を連続で読む場合、幅4096での速度比は **0.995〜1.002倍**。開始位置2通り、右辺1列と3列、余白4・32・64・128 Bの計16条件で、各8往復の中央値の範囲。いずれも5%の改善に届かない。基準の安定した組だけにしても0.995〜1.002倍。
- 同じ16行でも各行で読む個数を4から32に増やすと、両方の幅、両開始位置、両列数の[8条件](../results/residual/read-order.csv)で **1.49〜1.53倍**。各条件の8往復で最低でも1.43倍。行を切り替える回数、ループ回数、連続アクセスの長さが一緒に変わる。
- FP32のAccelerate SGEMVでは余白4 Bの効果が逆転した。下表は[反復をCにまとめた12往復](../results/residual/stride-batch-summary.csv)で、速度比は余白なしの時間を余白ありの時間で割った値。余白を常に足す規則にはできない。

| 内積長 | 先頭のずれ | 余白4 Bの速度比 | 各往復の最小〜最大 | 基準内の組 | その組での速度比 |
|---:|---:|---:|---:|---:|---:|
| 1280 | 0 B | 0.619 | 0.587〜0.634 | 9/12 | 0.619 |
| 1280 | 68 B | 0.636 | 0.633〜0.654 | 11/12 | 0.636 |
| 4096 | 0 B | 1.365 | 1.329〜1.461 | 11/12 | 1.364 |
| 4096 | 68 B | 1.442 | 1.428〜1.483 | 7/12 | 1.442 |

### 仮説と限界

単純なセット連想キャッシュを仮定すると、1行の物理長がキャッシュラインの $d$ 倍の場合、セット数 $S$ に対して同じ列の先頭は $S/\gcd(S,d)$ 行で同じセットに戻る。少数のセットに集中する場合、[Hongらの配列パディングの研究](https://doi.org/10.1145/2980983.2908123)のように余白が効き得る。実際のCPUのインデックス方式、ライブラリ内部の経路、プリフェッチ、TLB、ミス回数は測っていない。4 B追加時はラインの整数倍でもない。この観測だけからキャッシュ競合と断定することはできない。

## 計測方法

1. 行数384、内積長1280と4096、右辺1列と3列。左右の値は独立な−7〜7の整数で、入力シード20261223。積は全要素を別の整数ループと照合した。通常のGo実装は左をint8またはFP32で読み、右と積和はFP32を使う。列が複数なら1本ずつ処理する。BLASだけは行優先の右辺を渡す。モデルの復号、倍率の適用、GPUへの転送は含まない。
2. データ型と開始位置を固定した組の中で、余白の全条件が同じ領域を使う。16 KiBの倍数から0または68 Bずらし、各回の前に全域を番兵値で埋め、元の入力を指定した間隔で並べ直す。配置と検査は計測外。物理アドレスの固定は行っていない。
3. [探索](../results/residual/stride-pilot.csv)の後に[8往復6,080区間](../results/residual/stride.csv)を測った。[集計](../results/residual/stride-summary.csv)では、同じ内積長・同じコードの余白なしの時間を各条件の時間で割った。各往復内は順方向と逆方向の比の幾何平均、往復間は中央値。各区間のプロセスCPU時間比0.90〜1.10、前後の96角の基準時間の大きい方と小さい方の比1.10以下を、比較する両手法で往復とも満たす組を基準内とした。
4. FP32の1列で基準内の組が少ない条件があり、プロセス全体と呼び出しスレッドのCPU時間を分けた。[Goで繰り返した960区間](../results/residual/stride-repeat.csv)ではCPU時間比の基準外がプロセスで42、スレッドで1。[同じBLAS呼び出しをCのループにまとめた960区間](../results/residual/stride-batch.csv)ではいずれも2になった。BLAS自体は呼び出すスレッドで[シングルスレッドに設定](https://developer.apple.com/documentation/accelerate/blassetthreading%28_%3A%29)し、設定を読み戻した。[別々の呼び出しの結果](../results/residual/stride-repeat-summary.csv)でも4 Bの方向は同じ。実行時系などの影響があり得るため、プロセスCPU時間比だけから別スレッドでの乗算の有無を判定しない。

## 再現

```sh
mkdir -p build
go build -tags accelerate -o build/stridebench ./cmd/stridebench
build/stridebench -m 384 -k 1280,4096 -n 1,3 -types i8,f32 -offsets 0,68 -streams 1x16384,16x4,16x32,64x4 -pads 0,4,32,64,128 -blas -target 10ms -pairs 8 -seed 20261223 -order 231228 >build/stride.csv
build/stridebench -m 384 -k 1280,4096 -n 1 -types f32 -offsets 68,0 -streams none -pads 0,4,32,64,128 -blas -target 25ms -pairs 12 -seed 20261223 -order 912723 >build/repeat.csv
build/stridebench -m 384 -k 1280,4096 -n 1 -types f32 -offsets 68,0 -streams none -pads 0,4,32,64,128 -blas -target 25ms -pairs 12 -seed 20261223 -order 912723 -cbatch >build/batch.csv
python3 tools/single.py --base padding build/stride.csv >build/stride-summary.csv
python3 tools/single.py --base padding build/batch.csv >build/batch-summary.csv
python3 tools/single.py --base 16x4-p0 build/stride.csv >build/streams.csv
```

Goだけでも実行できる。ビルドの `-tags accelerate`、実行の `-blas` と `-cbatch` を外し、`-streams` は具体的な行数と連続個数を指定する。
