# 三値5行の積を同じ実行ファイルで追試する

[最初の試験](2026-12-28-ternary-carry.md)は全61,200区間中16,501区間に注意印が付いた。参照計算の20%点も1回あたり約17.4〜24.2 µsと系列によって異なる。例えばK=128の1列、`carry/dense` の全25件は1.141倍だったが、全系列で印を外しても2対残る12件に限定するだけで0.953倍、印も外すと0.951倍だった。この変化は主に比較に残った行数の種類が変わったために起きた。初回の結果を全て残し、同じ入力を使って全形状を再測定する。

## 変えるものと変えないもの

- 実行ファイルのSHA-256は `539978c265cf033d69c7dbb8a2a8c9a13592118d5b89bb120abec41bc68dddb2`。初回と同じ左、右4個、計画、作業領域の大きさ。スレッド、事前・事後照合、各時計、時間の目安、負荷判定、対の数も同じ。
- 前半と後半の2集合を計測する順を初回と入れ替える。系列番号を積4〜6、準備3〜4にし、各入力と方式の実行順を改める。各系列とも正逆一対を維持。負荷条件を見て都合の悪い系列だけを追加・破棄しない。初代Zero上の別計時とUSB制御は継続し、Macでの他のビルド、解析、QEMU実行を止める。
- `rerun` に作る表の時刻列の添字はその試験の中で1から始まる。元の番号は `audit.csv` に記録する。初回と追試の入力ハッシュ、サイズ、時刻区間の重なりを[検査](../tools/tern_load.py)する。

## 判定の感度

以前の系列ごとの `series` が主判定。前後の参照計算は必ず反復数で割る。補足として、候補と基準を正逆で測った4区間の前後計8個の参照計算を一組にし、最大が最小の1.10倍以下かを調べる。全4区間でスレッド・プロセスのCPU時間がそれぞれ経過の95〜105%に入ることも要求する。これを `local` とする。全区間が同じように遅い場合も残るため、計算速度が通常であることは保証しない。`common` は同じ対番号で両方の条件を満たすものだけを使う。それぞれ各系列2対以上必要である。

`best8` は各方向・各時計で2種類のINT8のうち実際に短かった方。一方だけに勝つことと、両方に対する余裕を区別するための厳しい対照である。ここでは3方式×2方向、局所の基準時間も12個を同時に検査する。`filters.csv` は各規則で残る形状の集合を固定したときの全対と、同じ集合で印を外した後の両方を示す。`both` 等の列は形状数でなく、正逆対の件数である。

初回の `local` では、同じコードを別々に用意する `alias/auto` の積に1件の逆転例がある。2,040行、K=384、2列で全対0.836、局所0.841倍、以前の系列判定では不足。この形状の個別結果は注意を要する。局所判定で不足を埋めて主判定の勝ち数には加えない。どの測定でも同種の負の対照を必ず報告する。

```sh
mkdir -p build/tern-r24b/{carry,carrylong}
export GOMAXPROCS=1
set -C
build/tern-carry -set carrylong -phase mul -series 4 -pairs 8 -target 5ms -probe 700us > build/tern-r24b/carrylong/mul4.csv
build/tern-carry -set carry -phase mul -series 4 -pairs 8 -target 4ms -probe 700us > build/tern-r24b/carry/mul4.csv
build/tern-carry -set carry -phase mul -series 5 -pairs 8 -target 4ms -probe 700us > build/tern-r24b/carry/mul5.csv
build/tern-carry -set carrylong -phase mul -series 5 -pairs 8 -target 5ms -probe 700us > build/tern-r24b/carrylong/mul5.csv
build/tern-carry -set carrylong -phase mul -series 6 -pairs 8 -target 5ms -probe 700us > build/tern-r24b/carrylong/mul6.csv
build/tern-carry -set carry -phase mul -series 6 -pairs 8 -target 4ms -probe 700us > build/tern-r24b/carry/mul6.csv
build/tern-carry -set carrylong -phase pack -series 3 -pairs 6 -target 5ms -probe 700us > build/tern-r24b/carrylong/pack3.csv
build/tern-carry -set carry -phase pack -series 3 -pairs 6 -target 4ms -probe 700us > build/tern-r24b/carry/pack3.csv
build/tern-carry -set carry -phase pack -series 4 -pairs 6 -target 4ms -probe 700us > build/tern-r24b/carry/pack4.csv
build/tern-carry -set carrylong -phase pack -series 4 -pairs 6 -target 5ms -probe 700us > build/tern-r24b/carrylong/pack4.csv
```

```sh
python3 -B tools/tern_load.py carry carrylong --check
python3 -B tools/tern_load.py carry carrylong --rerun --check
```
