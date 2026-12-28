# 圧縮した左の表引きを省ける条件を調べる

[5行をまとめる式と206種類の上限](../docs/TRIT_LINEAR28.md)を、同じ保存バイトで表を引く場合と比較する。左 M×K は三値、右 K×N は全域の符号付き8ビット。ベクトル積と2列の積を、1スレッドで INT32 に正確に出す。左の準備、積、準備を含む合計を分けて扱う。

## 何を比べるか

左の偶数行5本、奇数行5本を組にし、各列を2バイトで保存する。準備の最後に、10行組ごとに全2Kバイトを先頭から調べ、37種類の例外が一つでも現れればその組は従来の `Lookup28` を使う。隣接する同じ判定の組を一度に処理する。全てが同じ判定なら印は不要で、混ざったときだけ8組につき1バイトを追加する。入力を変えたり、例外を丸めたりはしない。

- `linear/look40` が全体の主比較。圧縮した左、右、出力の位置が同じ。`look40` は全組で表を引き、区切りを増やさず、最大40行で右を共有する。
- `linear/splitlookup` は判定、区切りと呼び出しをそろえ、許された区間で表引きを整数乗算に変えた効果を見る。`splitlookup/look40` は全組で表を引き、区切りや呼び出しの費用を見る。
- `copylinear/linear` は同じ関数とデータを共用する対照。`alias/auto` は一般入口の計画を別々に作る。`linlast` の `linear/splitlookup` は全ての組が表引きになる対照。準備の `linear/look40` には圧縮後の判定を含む。
- `sh40`、`look30`、`b48`、`nine36`、`auto`、および行順のまま・密・各幅専用の3種類のINT8の最速とも比較する。元がINT8で行順のままならその方式のコピーを免除する。準備を無視する条件と全てに課す条件も示す。

## 124条件と入力を固定する

[事前に作った表](../results/row-order/ternary/linear/profile.csv)には、入力と全出力を含むハッシュ、全組数、表を省ける組数、同じ処理が続く区間数、判定に使うバイト数、左の本体と印のバイト数を記録する。判定用のバイト数は論理上の読み出しで、実際の転送量を示す値ではない。計時コードとは別に元の5成分に5×5整数行列を掛けて範囲を検査し、実装が選んだ組数を照合する。

| K | M |
|---:|---|
| 128 | 10、40、240 |
| 512 | 80、720 |
| 2,048 | 40、240、1,920 |
| 8,192 | 80 |
| 65,408 | 40 |

上の10形状に N=1,2 を掛けて各20条件。最初の2種類は全組で表引きを省ける計40条件で、主な検証対象にする。全124条件、入力の種類ごと、1列と2列でも分ける。

| 名前 | 三値の作り方 | 目的 |
|---|---|---|
| lin2 | 5個のうち一様に選んだ2か所だけを独立に ±1 | 疎で必ず許される組 |
| lin206 | 許される206種類から一様。各組の最後の1バイトだけは +64 に固定 | 疎でなくても成立 |
| linlast | lin206 の各組の最終5成分だけ符号を反転して −64 にする | 最後まで調べて全てが例外 |
| linrandom | 各成分が独立に −1, 0, 1 の一様分布 | 通常は先頭付近ですぐ例外 |
| lin10 | 各成分が独立に確率0.05ずつで ±1、残りは0 | 途中で例外になる確率と K の関係 |
| linspread | lin206 と同じ生成順で偶数組は +64、奇数組は −64 で終える | 10行ごとに切り替え |
| lincluster | linspread と同じ10行組を偶数組、奇数組の順に安定に並べ替える | 1回だけ切り替え |

最後の2種類は M≥80 の各12条件。入力ごとに対応する直接積と比較し、別入力の生の時間どうしで速度の勝敗を決めない。行の並べ替えは実験の入力を作る操作で、実用上並べ替えと出力を戻す費用が無視できるという仮定は置かない。

非零数0〜5に対する例外の数は順に0、0、0、8、19、10。したがって `lin10` の1バイトの例外率は $8(0.05)^3(0.9)^2+19(0.05)^4(0.9)+10(0.05)^5=0.00092$。独立抽出なら10行組が丸ごと通る確率は $(1-0.00092)^{2K}$。K=128、512、2,048 で約79%、39%、2.3%に減る。`linrandom` では K=128 で既に $(206/243)^{256}$、約 $4.31\times10^{-19}$ である。この差が単一の長い組で判定することの弱点になる。

## 手順

Apple M2、Go 1スレッド、種2026122923。準備は2系列×正逆8対、積は3系列×正逆10対。各系列に15方式、右を4枚入れ替える積は1枚あたりで比較する。積の前後で全出力を照合する。各対内の実行順はシャッフルと逆順。[共有範囲の比較](2026-12-29-ternary-together.md)と同じ負荷と5%の基準を用いる。全対と負荷注意の対を除いた値で全系列の実時間・プロセス時間・スレッド時間が揃って閾値を越えたものだけを勝敗とする。いずれかの系列で有効対2未満なら不足。全条件の中央値と、有効な同一条件の除外前後の中央値、近傍を使う判定も確認する。速度による系列の選び直しは行わない。

```sh
go build -o build/tern-linear ./cmd/ternmulbench
mkdir -p build/tern-r44/linear
build/tern-linear -set linear -phase verify
build/tern-linear -set linear -phase profile | cmp results/row-order/ternary/linear/profile.csv -
export GOMAXPROCS=1
build/tern-linear -set linear -phase mul -series 1 -pairs 10 -target 5ms -probe 700us > build/tern-r44/linear/mul1.csv
build/tern-linear -set linear -phase mul -series 2 -pairs 10 -target 5ms -probe 700us > build/tern-r44/linear/mul2.csv
build/tern-linear -set linear -phase mul -series 3 -pairs 10 -target 5ms -probe 700us > build/tern-r44/linear/mul3.csv
build/tern-linear -set linear -phase pack -series 1 -pairs 8 -target 5ms -probe 700us > build/tern-r44/linear/pack1.csv
build/tern-linear -set linear -phase pack -series 2 -pairs 8 -target 5ms -probe 700us > build/tern-r44/linear/pack2.csv
```
