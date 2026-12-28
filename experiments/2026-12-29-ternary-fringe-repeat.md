# 端数を途中で区切る効果を、同じ入力で測り直す

[初回の計画](2026-12-29-ternary-fringe.md)に対し、初回の全測定が終わった後に追加する。Apple M2で同じバイナリ、同じ行列を使用し、別の時間と順番で再現するかを調べる。初回は `fringe/fringe128` の積で357件中110件が速く、遅いものは0件だったが、169件で系列全体を用いる負荷判定を通る対が足りなかった。結果が出る形状だけを抜き出さず、全件、全手法、準備も含めて繰り返す。最初の結果や負荷判定の条件を変えない。

- 主比較、対象と保留幅は初回通り。同一の三値行列と右4枚の全要素を検算する。新しい入力への一般化は調べない。積は系列4〜6、準備は系列3と4。右の入力数、正逆対、計時の目標長を維持し、系列番号に従って順番を変える。初回の時刻と追加分の時刻が重ならず、入力、メモリ量と実装が一致することを調べる。
- 2回とも速い、2回とも遅い、2回とも保留、片方だけ保留、速と遅の逆転、片方以上で不足、の6通りに分類する。不足を除く共通の形状だけの全対中央値と負荷除外後の中央値、全形状の全対中央値をそれぞれ示す。系列全体の判定を主とし、対の前後だけを見る判定とその両方を満たす判定も並べる。不足を補うために2回の対を混ぜない。比較に有利な回を選び直さない。
- 追加計測前にバイナリ SHA-256 が初回と同じ `db3cccba9bc14562ae3de0421166824d68c20ecf517a69d069118c51889ac875` であることを確認した。Go コードは `ad7f870f` 時点。負荷がかかる他のビルドや計算を重ねない。ZeroのUSB計測は別のCPUで進める。

```sh
mkdir -p build/tern-r36-repeat/fringe build/tern-r36-repeat/fringe4
export GOMAXPROCS=1
build/tern-fringe -set fringe -phase mul -series 4 -pairs 8 -target 5ms -probe 700us > build/tern-r36-repeat/fringe/mul4.csv
build/tern-fringe -set fringe4 -phase mul -series 4 -pairs 8 -target 5ms -probe 700us > build/tern-r36-repeat/fringe4/mul4.csv
build/tern-fringe -set fringe4 -phase mul -series 5 -pairs 8 -target 5ms -probe 700us > build/tern-r36-repeat/fringe4/mul5.csv
build/tern-fringe -set fringe -phase mul -series 5 -pairs 8 -target 5ms -probe 700us > build/tern-r36-repeat/fringe/mul5.csv
build/tern-fringe -set fringe -phase mul -series 6 -pairs 8 -target 5ms -probe 700us > build/tern-r36-repeat/fringe/mul6.csv
build/tern-fringe -set fringe4 -phase mul -series 6 -pairs 8 -target 5ms -probe 700us > build/tern-r36-repeat/fringe4/mul6.csv
build/tern-fringe -set fringe4 -phase pack -series 3 -pairs 6 -target 5ms -probe 700us > build/tern-r36-repeat/fringe4/pack3.csv
build/tern-fringe -set fringe -phase pack -series 3 -pairs 6 -target 5ms -probe 700us > build/tern-r36-repeat/fringe/pack3.csv
build/tern-fringe -set fringe -phase pack -series 4 -pairs 6 -target 5ms -probe 700us > build/tern-r36-repeat/fringe/pack4.csv
build/tern-fringe -set fringe4 -phase pack -series 4 -pairs 6 -target 5ms -probe 700us > build/tern-r36-repeat/fringe4/pack4.csv
```
