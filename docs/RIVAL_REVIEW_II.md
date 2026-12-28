# 端数をなくせる行と、そのために準備する価値のある行

初代 Raspberry Pi Zero の1コアで、幅128の二値行列 $A$ に、符号付き8ビットの $128\times4$ 行列 $B$ を掛ける。答えは各行4個の32ビット整数。左を繰り返し使うとき、列の組み方、符号の持ち方、CPUが読む順番のどこに次の工夫を加えるかを比べた。

**次の比較には、列の和を辞書にする `center` で、2項を読む命令の順序だけを変える案を選ぶ。** 項数を減らす方法は有力だが、調べた入力では別の方式がすでに少ない命令で積を計算できることが多かった。一方、同じ命令を並べ替える効果は別の積で実測できた。`center` でも再現するかはこれから確かめる。

## 共通の物差し

[前回の候補](RIVAL_SYNTHESIS.md)から、[累積和の45入力](../results/row-order/overlap/README.md)と[列辞書の42入力](../results/row-order/arbor/README.md)を照合した。名前の `arbor-` を除き、入力と答えのハッシュが両方一致するのは公開14件、列順7件、区間の幅を変えた人工12件の計33件。列順7件は同じ画像に由来し、別の母集団として勝ち数を水増しできない。両実装に共通する7方式で、33件すべての積の命令数は一致した。変換は `arbor` 版が一律8命令多い。以下は各記録の値をそのまま使う。

左の変換を $S$、毎回の右表の準備から出力までを $T$ とし、$R$ 回使う費用は $S+RT$。変換増を $s$、1回の積での削減を $\delta$ とすると、厳密に得をする条件は $s<R\delta$。$\delta=0$ で $s\ge0$ ならいくら繰り返しても得にならない。単位はQEMU上の動的命令数。ホストで辞書を設計する費用とUSBは含めない。実機の時間比を記す箇所だけは区別した。

## 同じ最短の中で、引く回数を変える

右の各行と、先頭から各行までの累積和を表にする。左のある行の答えを表からの加減算で表し、最少項数を $F=4q+r$、$0\le r<4$ と置く。`aligned` は加算と減算に分けて4項ずつ読む。両方の端数の合計が $r+4$ になると、4項を1語で読む代わりに4回ばらばらに読む。`tuned` は同じ $F$ で別の加減算を選び、可能な限り端数を $r$ にする。

[変換と積の記録](../results/row-order/overlap/arm/counts.csv)では4項の読み方が変わるたびに $4\times7-19=9$ 命令減る。全45件で35,054行を改善し、積1回で315,486命令減ったが、左の変換が1,113,713,393命令増えた。1回、16回、128回では個別にも45件すべてで未回収。全入力を等回数使うと合計で3,531回、公開14件だけなら3,064回でようやく得になる。補集合の12件では改善行がゼロだった。

[局所変更の追試](../experiments/2026-12-28-zero-shifts.md)の[理論と検算](TURNS_FAST_RANGE.md)では、全列の動的計画を省き、隣接する2列の係数を同時に動かす。元の最短解に1手だけ加えると26,853行、初回の候補から同じ向きに複数選ぶと34,325行を改善できる。後者は改善できた行の97.92%に当たる。残り729行を取りに行く価値は、1回につき最大6,561命令。例えば128回なら追加の探索に使えるのは全体で839,808命令未満である。これで同じ項数と加減算の個数を選べても、同じ位置を読むとは限らない。

## 変換の追加費をゼロにしても残る差

比較のため、変換は `aligned` と同じで積だけ `tuned` になると仮定した。左の変換そのものを作り直して `aligned` より安くする余地は別に残る。横に置くのは、符号1ビットを前の項と共有する `stagger` と、左の1の位置だけを保存する `index`。**改善した行がある25入力のすべてで、どちらか一つの既存方式が、変換と積の両方で仮定した案を下回った。** したがって同じ入力なら、何回使ってもその相手には勝てない。

| 変換と積の両方が少なかった対照 | 公開 | 列順 | 人工 | 合計 |
|---|---:|---:|---:|---:|
| `stagger` だけ | 5 | 4 | 0 | 9 |
| `index` だけ | 3 | 0 | 6 | 9 |
| 両方 | 5 | 2 | 0 | 7 |
| どちらも該当しない | 0 | 0 | 0 | 0 |

これは観察済みの入力ごとに比較先が存在するという結果で、実行時に適切な方式を選べることまでは示さない。`stagger` の右表は4,096 B、`tuned` は2,040 B。例えば右表を2,040 B以下に絞って `dense direct-or-csr index signed` と比べると、改善あり25件のうち6件では128回で、8件では積単独で仮定した案が全対照を下回る。左の保持量は別に数える必要がある。

### 変換そのものを軽くした追試

[変換経路をそろえた追加対照](../experiments/2026-12-28-zero-shifts-controls.md)で、前節の仮定を外した。[13方式の記録](../results/row-order/shifts/arm/counts.csv)では、正負の項を変えず左の変換経路だけを新しくした `bypass` は `aligned` より45件計82,841,445命令少ない。同じ経路に従来の動的計画を戻した `path` と `tuned` の差も同じだった。この削減を局所変更の効果に数えないよう、同じ経路の `bypass` からの増減を比べた。

| 新経路での選び方 | 変換で増えた命令 | 積1回で減った命令 | 合計で回収する最初の回 | 128回で回収した入力 |
|---|---:|---:|---:|---:|
| `single` 1手のみ | 17,345,441 | 241,677 | 72 | 21/45 |
| `batch` 初回候補だけ | 23,006,470 | 308,925 | 75 | 18/45 |
| `local` 変更ごとに再探索 | 24,937,818 | 315,486 | 80 | 17/45 |

`local` は公開14件の合計なら56回で回収する。`batch` からさらに729行を改善する差分に限れば準備増は1,931,348命令で、回収は295回になる。

右表の上限を設けず、13方式の中で $S+RT$ が**単独で最小**になる正の整数 $R$ を、各対照との不等式の共通範囲として求めた。上の3方式では `batch` だけに該当例があり、列順2で74～85回、列順3で65～299回。区間内で次点との命令比が最大でも順に1.00058倍、1.00182倍である。経路の変更により前節の仮定を上回れるが、実時間の首位や、別の辞書を含む全方式での首位はここからは決められない。

同じ13方式から右表が2,040 Bを超える `stagger` だけを外すと、128回で `single` が2件、`batch` が5件の単独最少になる。7件で次点との比が最大でも1.00203倍。作業表の制約で順位は変わっても、命令数の差は小さい。

## 積だけならどんな行で逆転するか

1行の非零数を $z$、最適化後も4個余計に端数が残るときだけ $c=1$ とする。[走査の式](../tools/row_overlap_arm.py)と[非零位置のループ](../internal/indexpanel/alternating_arm.s)から、行数 $m$ に対する積の命令数は次のようになる。固定部分は今回の `overlap` 版に限る。

$$
\begin{aligned}
T &= T_{\rm tuned}=1583+\sum(19+19q+7r+9c),\\
T_{\rm aligned}&=T+9a,\\
T_{\rm stagger}&=2339+\sum(14+20q+8r),\\
T_{\rm index}&=146+\sum(14+18\lfloor z/4\rfloor+6(z\bmod 4)).
\end{aligned}
$$

$a$ は改善した行数。$U=\sum(q+r)$、$C=\sum c$、$D=\sum(z-F)$、$H=\sum(\lfloor z/4\rfloor-q)$ とすれば、

$$
T_{\rm stagger}-T=756+U-5m-9C,\qquad
T_{\rm index}-T=-1437+6(D-H)-5m-U-9C.
$$

単独の正の項だけで $z$ 項にできるので $F\le z$、従って $H\ge0$。両方の差が正になるには、少なくとも $U>5m+9C-756$ と $6D>10m+18C+681$ が同時に必要になる。つまり、4項をまとめて読む回数や端数が十分多く、しかも非零位置を並べるより十分に項数が減ることが必要だ。改善あり25件ではこの両条件を満たすものがなかった。

### 58行で達する上限

この25件から「端数の最適化では常に負ける」とは言えない。幅128、同じ固定費、積だけという条件の下で、3方式のうち命令数が最少のものに対する上限は

$$
\frac{\min(T_{\rm aligned},T_{\rm stagger},T_{\rm index})}{T}
\ \le\ \frac{4309}{3787}\simeq1.13784.
$$

達成例は互いに異なる58行。$j=63,\ldots,120$ ごとに、左から1を $j$ 個、その直後に `010101`、残りを0にする。先頭 $j$ 列の和に3項を足しても、先頭 $j+6$ 列の和から3項を引いても答えは同じ。最少は4項で、元の減算3回を0回にできる。減算を1回減らせる隣接対は、0始まりで最初は $j+4$ のみ、次は $j+2$、最後に $j$。最初の候補だけをまとめて変える方法は、この58行では1行も救えない。

| 58行での予測 | `tuned` | `aligned` | `stagger` | `index` |
|---|---:|---:|---:|---:|
| 右の準備込みの積の命令数 | 3,787 | 4,309 | 4,311 | 25,756 |

上限も確かめられる。$g=\min(T_{\rm aligned},T_{\rm stagger})-T$ とし、$g>0$ の場合だけ考える。改善行には最低4項必要なので $q\ge1$。改善行で $q-1+r$、その他の行で $\max(q+r-5-9c,0)$ を足したものを $t$ とすると、

$$
T\ge1583+38a+7t,\qquad g\le\min(9a,756-4a+t).
$$

$a\le58$ なら $g/T\le9a/(1583+38a)\le522/3787$。$a\ge59$ なら $T\ge66a-3709+7g$ であり、$66a-3709>0$ なので $g/T\le9a/(129a-3709)\le531/3902$。後者の方が小さい。上の58行では `index` も両対照を上回る命令を使うので、3方式を含めた上限にちょうど届く。

大きい行列では事情が変わる。幅128で $F\le64$ だから、行走査だけの `stagger` と `tuned` の比は最大でも $338/325=1.04$（$F=63$）。固定費を戻しても

$$
20T_{\rm stagger}-21T
=13537+\sum(q+13r-119)-189C\le13537-65m.
$$

したがって**209行以上では、どんな入力もこの2方式の命令比で1.05倍に届かない**。例えば左から `11111001` を16回並べると、非零96、$F=32$、減算15回を16回にできる。積は `tuned` で $1583+171m$、`stagger` で $2339+174m$。命令比が1.05を超えるのは121行までで、多数行では $174/171$ に近づく。ここまでの上限はこの実装の命令に対するもの。右の準備費やループが変われば式も変わり、初代Zeroの実時間には直接適用できない。

### 3方式のすべてに1.05倍を超えるのは最大162行

`aligned` にも同時に勝つための行数の限界はさらに小さい。行ごとに改善したときだけ $I=1$、それ以外は0として、

$$
A_i=180I-(19+19q+7r+9c),\quad
B_i=119-q-13r+189c
$$

と置く。`aligned` と `stagger` の両方で比較先の命令数が $1.05T$ を超えるなら、整数なので $\sum A_i\ge1584$、$\sum B_i\le13536$ が必要になる。改善行は $q\ge1,r\le2,c=0$、その他は $q\ge0,r\le3,c\ge0$。どちらも $14B_i-A_i\ge1160$ となり、$1160m\le14\times13536-1584=187920$ だから $m\le162$。

境界に届く例も作れる。先頭に1を $j$ 個置き、次の列から下表の並びを置き、残りを0とする。

| $j$ の範囲 | 続く並び | 行数 | $F$ | 減算の回数 |
|---|---|---:|---:|---:|
| 65～112 | `0010110101` | 48 | 6 | 3 → 2 |
| 10～123 | `0101` | 114 | 3 | 2 → 2 |

この162行では $T=8639$、$T_{\rm aligned}=T_{\rm stagger}=9071$、$T_{\rm index}=58112$。$20\times9071-21\times8639=1$ と、上限の直前では判定幅をわずか1だけ上回る。58行と162行は式の限界を確かめるために構成した入力で、登録済み45件の集計に加えていない。

## 代案のどこが競合するか

### 符号を1語の中で閉じる

`stagger` は前の項から符号を受け継ぐ。[4項を閉路にする方法](TURNS_TAIL_ALTERNATIVE.md)では、単独項で状態を維持し、累積和で状態を反転する。4項の最後の状態が最初の状態に戻れば、最初の1項にも同じ語から符号を渡せる。

先頭の端数と最初の2語を従来通りにすれば、残りは1語あたり1命令減る見込み。行走査は $14+20q+8r-\max(q-2,0)$。`tuned` との差は $\min(q,2)+r-5-9c\le0$ で、短い行では `stagger` との差が出ない。右表は4,096 B。固定費を `stagger` と同じと仮定すると、公開14件での予測比の中央値は1.00149倍。128回使っても、並べ替えのために使える命令は1行あたりの中央値で11.67命令にとどまる。`aligned` の正負別処理と競合するため、両方の削減数を足すことはできない。

従来通り読む語数を行列ごとに選べば、45件のうち28件は0語、17件は1語で足りた。公開14件で `stagger` との予測比は中央値1.01985倍に上がる一方、`index` に対しては0.96326倍。別の行列には2語必要な例があり、常に1語以下と仮定することはできない。

### 列の組み方を未知の行にも使う

各列で1が過半数ならその列を反転し、全行に共通の初期値を加える。反転後に頻繁に共存する2項の和を繰り返し作るのが `center`。どんな行にも対応できるよう、元の128列の単独項も残す。

[少ない行で辞書を決める試験](ARBOR_SAMPLE.md)では、学習128行と選択64行を同じにした2入力を比べた。後続の1,856行には重複がなく、どちらも各行に1が64個、各列に1が928個ある。それでも共存する8列の組を変えるだけで、同じ辞書を使った積の予測は86,966命令から559,912命令に変わった。辞書を学習しない対照は両方174,577命令。行と列の非零数をすべて知っても、どちらを選ぶべきか決まらない。

既存42件では、64行で辞書の方式を一つ選び、採用前に後続の行で使う辞書語数を決め直した。予測が非学習方式の最小の95%未満になったときだけ採用すると、右の作業表に32 KiBを許す場合の積は合計18,484,301命令から13,561,188命令に減る。非学習方式も後続の行の非零数を使って `direct-or-csr index word4 word-rot` から選ぶ。これは全行を見てからの判断で、学習した辞書だけによる未知の行の予測とは区別する。全281,860行に対する採否の検査と左の変換増を賄えるのは、積1回あたり平均17.47命令/行である。

## 選んだ比較と判定

`center` は[既存のARM実装](../internal/indexpanel/arbor_arm.s)で2項ずつ足している。`arbor` と `overlap` の一致33件では `center` の積の命令数が `index`、`stagger`、`tuned` のいずれよりも少なかった。次の表は、`center` が `index`、`stagger`、`word-rot` のすべてより少ない命令で済む入力の個数。左の変換と毎回の右表作成を含む。ホストでの辞書探索を済ませ、同じ左を使う前提である。

| 区分 | 1回 | 16回 | 128回 | `center` の2項ループ実行数 | 積の総命令に占める2項ループ |
|---|---:|---:|---:|---:|---:|
| 公開14件 | 0 | 5 | 13 | 219,010 | 62.09% |
| 列順7件 | 0 | 3 | 5 | 188,930 | 68.68% |
| 区間の幅12件 | 0 | 0 | 12 | 83,952 | 47.69% |

読み順の効果については初代Zeroで手掛かりがある。一度しか使わない入力を直接読む別の実験で、`flat4` と `pipe4` は同じ右表を引き、行あたりの命令数も等しかった。ロードと加算の間に別の処理を挟んだ `pipe4` が[27件すべてで速く、速度比の中央値は独立2系列で1.1785倍、1.1784倍](../results/zero-ram/braid/summary.csv)。[公開14件で元の左を直接読む `borrow` に対しては `pipe4` が約1.811倍、`issue32` が約1.631倍](../results/zero-ram/braid/bands.csv)だった。初回向けのこの結果を、左を準備済みの `center` にそのまま掛け合わせることはできない。

そこで `arborBiasARM` の2項ループだけを変える。入力の番号2個を先に `R5` と `R11` に読む。1個目の表の値を読む命令と加算の間で2個目のオフセットを計算し、2個目の読み取りと加算の間でループ残数を2減らす。既存の `SADD16` が変更するのはGEビットで、ループ継続の `BGE` が使う符号とオーバーフローは `SUB.S` のまま保てる。辞書、左のバイト列、表、読み取り回数、2項当たり12命令は変えない。未知の行に対する辞書の採否を同じ比較の途中で変えず、読み順だけの効果を調べる。

検査には全42件を使う。`MNIST-2` は2項ループが46,775回で全命令の77.96%。`MNIST-6` は33回、列順6は0回。この2件でも大きな差が出れば、コード配置や測定の揺れを先に疑う。行末の1項、空行、左右の境界、符号付き8ビットの両極値、全出力、表の読み書き範囲を確認する。

**速度目的での棄却条件を一つにする。** 同じ辞書を用いた元の `center` との積で、[初代Zeroの既定の判定](../experiments/2026-12-27-zero-extensions.md)で1.05倍を超える改善を再現できない入力には、並べ替えた版を推さない。判定は右表の準備込み。2系列、時計とサイクル、順逆での向きを確認する。これは候補を絞る提案で、登録済みの局所変更試験の主比較は変えない。

## CSVでの照合と58行の再現

リポジトリのルートで以下を `python3 -B` に渡す。2項の反復数は既存版の条件分岐数 `bcc` から辞書作成分、行の固定分、行数に依存しない分を引いて求め、動的命令の総数とも照合している。別の実装にはこの固定値を流用しない。

```python
import csv
from collections import Counter
from pathlib import Path

def read(group, name):
    with (Path("results/row-order") / group / name).open() as f:
        return list(csv.DictReader(f))

rows = read("overlap", "cases.csv")
def traces(group):
    return {(r["case"].removeprefix("arbor-"), r["method"], r["phase"]): r
            for r in read(group, "arm/counts.csv")}

O, A = traces("overlap"), traces("arbor")
def count(t, x, method, phase="full"):
    return int(t[x, method, phase]["insns"])

def cost(t, x, method, n):
    return count(t, x, method, "setup") + n*count(t, x, method)

witness = Counter()
for r in rows:
    x = r["case"]
    assert count(O,x,"aligned") - count(O,x,"tuned") == 9*int(r["better"])
    if int(r["better"]):
        witness[tuple(k for k in ("stagger","index")
                      if count(O,x,k,"setup") < count(O,x,"aligned","setup")
                      and count(O,x,k) < count(O,x,"tuned"))] += 1
print(witness)

keys = {r["case"].removeprefix("arbor-"): r for r in read("arbor","cases.csv")}
plans = read("arbor","plans.csv")
wins, pairs = Counter(), Counter()
for r in rows:
    x = r["case"]
    if x not in keys:
        continue
    assert all(r[z] == keys[x][z] for z in ("inputs","answer"))
    for k in ("dense","direct-or-csr","word4","word-rot","index","shared","signed"):
        assert count(A,x,k) == count(O,x,k)
        assert count(A,x,k,"setup") == count(O,x,k,"setup") + 8
    for n in (1,16,128):
        wins[n] += cost(A,x,"center",n) < min(
            cost(O,x,k,n) for k in ("index","stagger","word-rot"))
for p in plans:
    if p["method"] == "center":
        x = p["case"].removeprefix("arbor-")
        d, t, m = int(p["pairs"]), int(p["terms"]), int(keys[x]["m"])
        q = int(A[x,"center","full"]["bcc"]) - d - 3*m - (48 if d else 47)
        assert 0 <= t - 2*q <= m
        assert count(A,x,"center") == (1733 if d else 1713) + 14*d + 13*m + 5*t + 2*q
        pairs[keys[x]["band"]] += q
print(wins, pairs)

S = traces("shifts")
assert len(S) == 1170
methods = {k for _, k, _ in S}
for k in ("single","batch","local"):
    intervals = []
    for r in rows:
        x = r["case"]
        lo, hi = 1, None
        for other in methods - {k}:
            s = count(S,x,k,"setup") - count(S,x,other,"setup")
            gain = count(S,x,other) - count(S,x,k)
            if gain > 0:
                lo = max(lo, s//gain + 1)
            elif gain < 0:
                bound = (s+1)//gain
                hi = bound if hi is None else min(hi, bound)
            elif s >= 0:
                hi = 0
        if hi is None or lo <= hi:
            assert hi is not None
            ratio, at = max(
                (min(cost(S,x,j,n) for j in methods-{k}) / cost(S,x,k,n), n)
                for n in range(lo,hi+1))
            intervals.append((x, lo, hi, ratio, at))
    print(k, intervals)

small = {k for (_,k,_), rec in S.items() if int(rec["work_B"]) <= 2040}
assert methods - small == {"stagger"}
for k in ("single","batch","local"):
    ratios = [min(cost(S,r["case"],j,128) for j in small-{k}) /
              cost(S,r["case"],k,128) for r in rows]
    print(k, sum(v > 1 for v in ratios), max(ratios))

from tools.turns_rival_bound import interval
from tools.turns_rival_codec import signed

def predict(xs):
    opt, original, window, index = 1583, 1583, 2339, 146
    assert len(set(xs)) == len(xs)
    for x in xs:
        z = x.bit_count()
        _, tokens = signed(x,128)
        f, lo, hi = interval(x,128)
        n = sum(t >> 7 for t in tokens[:-1])
        assert len(tokens) == f and lo <= n <= hi
        q, r = divmod(f, 4)
        base = 19 + 19*q + 7*r
        opt += base + 9*all(v%4 > r for v in range(lo, hi+1))
        original += base + 9*(n%4 > r)
        window += 14 + 20*q + 8*r
        index += 14 + 18*(z//4) + 6*(z%4)
    return opt, original, window, index

def pattern(start, stop, tail):
    return [((1 << j)-1) | (tail << j) for j in range(start, stop+1)]

assert predict(pattern(63,120,0b101010)) == (3787,4309,4311,25756)
assert predict(pattern(65,112,0x2b4) + pattern(10,123,0xa)) == (8639,9071,9071,58112)
```
