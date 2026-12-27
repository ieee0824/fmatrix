"""INCREMENTS §2.5 の法2の必要条件を、軸名を同一視したDPで調べる。

python3 check_increment_bound.py
python3 check_increment_bound.py --large

出力される lower は準備だけの下界。条件を満たす記号列は回路ではない。
"""

import argparse
from functools import lru_cache


WIDTHS = (3, 3, 2, 3, 4, 4, 5, 3)


def bits(value):
    """立っている位置を、各1ビットの整数として返す。"""
    while value:
        k = value & -value
        yield k
        value ^= k


def signature(b, c, s, t):
    """C,S,T の各所属パターンの人数を一意に定める8個の値。"""
    return (
        b,
        c.bit_count(), s.bit_count(), t.bit_count(),
        (c & s).bit_count(), (c & t).bit_count(), (s & t).bit_count(),
        (c & s & t).bit_count(),
    )


@lru_cache(None)
def local(width, b, nc, first, need):
    """既存 b 軸のうち先頭 nc 個が C に属する。0 は零像。

    第1桁は中央を消した後の二つの端で、両端間の差の制約は課さない。
    他の桁ではすべての隣接差の像の重みが1以下である。
    同じ状態遷移に対しては桁の文字列を一つだけ保存する。
    """
    c = (1 << nc) - 1
    out = {}

    def visit(word, used):
        left = width - len(word)
        if used + left < need:
            return
        if left == 0:
            # 零がある桁では零を一つ選べば十分。証明は本文参照。
            for y in ((0,) if 0 in word else sorted(set(word))):
                key = (used, word[0], word[-1], y)
                out.setdefault(key, word)
            return
        if first or not word:
            z = 0
        else:
            x = word[-1]
            z = c ^ (1 << (x - 1) if x else 0)
        # wt(z XOR 次の文字) <= 1 を満たす全ての文字。
        if not z:
            options = range(used + 2)  # 零、既存、新しい軸1個
        elif z.bit_count() == 1:
            options = (0, z.bit_length())
        elif z.bit_count() == 2:
            options = tuple(e.bit_length() for e in bits(z))
        else:
            return
        for label in options:
            visit(word + (label,), max(used, label))

    visit((), b)
    return tuple((*key, word) for key, word in out.items())


def solve(widths, stop, verbose=False):
    """stop 回以下での反例の必要条件を調べ、最大 stop+1 まで認証。"""
    assert len(widths) >= 3 and widths[0] == 3 and min(widths) >= 2
    n = sum(widths) - 1  # 第1桁の中央を消した後の生入力数
    q = 1 + sum(x - 1 for x in widths[1:])  # Y0 と第2桁以降の差
    base = 2 + n + q
    min_b = base - stop
    # 状態には軸名を付けた実例を一つ保持。キーだけで対称性を除く。
    # 値は b, C, S, T, w, 各桁の記号列である。
    states = {signature(0, 0, 0, 0): (0, 0, 0, 0, 0, ())}
    visits = 0
    for i, width in enumerate((2,) + widths[1:]):
        tail = widths[i + 1:]
        # 余る一つは奇数幅のときだけ。直後の桁の床不足で支払える。
        cap = sum(r // 2 for r in tail) + int(bool(tail) and tail[-1] % 2)
        need = max(0, min_b - cap)
        nxt = {}
        for b, c, s, t, w, history in states.values():
            # local の符号をこの状態の軸名（単位ベクトル）へ写す。
            other = ((1 << b) - 1) ^ c
            names = (0, *bits(c), *bits(other), *(1 << (b + j) for j in range(width)))
            words = local(width, b, c.bit_count(), i == 0, need)
            visits += len(words)
            for nb, left, right, y, word in words:
                first = names[left]
                cc = c ^ first ^ names[right]
                if tail and cc.bit_count() > 3:
                    continue  # 隣接2個の単位を足しても重さ1にはならない
                ss = s ^ first
                if ss.bit_count() > 1 + len(tail):
                    continue  # 残り各桁で高々1個しか消せない
                tt = t ^ first ^ names[y]
                ww = w + (y != 0)
                key = signature(nb, cc, ss, tt)
                if key in nxt and nxt[key][4] <= ww:
                    continue
                group = tuple(names[x].bit_length() for x in word)
                nxt[key] = (nb, cc, ss, tt, ww, history + (group,))
        states = nxt
        if verbose:
            print("stage", i + 1, "need", need, "states", len(states), "transitions", visits)
    lower = stop + 1
    best = {}
    for b, c, s, t, w, history in states.values():
        assert s.bit_count() <= 1 and b >= min_b
        # w+wt(T) <= 3 + [S=0] + 2 h' から余分な同一視の下界を得る。
        gap = w + t.bit_count() - 3 - (not s)
        bound = base - b + max(0, (gap + 1) // 2)
        lower = min(lower, bound)
        key = (b, s == 0)
        candidate = (bound, w + t.bit_count(), history)
        best[key] = min(candidate, best.get(key, candidate))
    print("widths", widths, "stop", stop, "states", len(states), "transitions", visits)
    for (b, zero), (bound, cost, witness) in sorted(best.items()):
        print("b", b, "Y0_zero", int(zero), "min_nonzero", cost, "bound", bound)
        if bound <= stop:
            print("necessary_conditions_only", witness)
    print("lower", lower, "visits", visits)
    return lower


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--large", action="store_true",
                        help="準備38回までの状態も一緒に調べる")
    args = parser.parse_args()
    solve(WIDTHS, 38 if args.large else 35, verbose=True)


if __name__ == "__main__":
    main()
