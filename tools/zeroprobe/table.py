"""Refresh the board index from verified logs and the same predefined method pairs."""
from argparse import ArgumentParser
from collections import defaultdict
from datetime import datetime, timedelta, timezone

from analyze import FOCUS
from build_probe import INTEGRATED, LANE_TRIALS, LANE_USES, require
from row_compact import read
from schedule import BASE

JST = timezone(timedelta(hours=9))
START = "## 実機で終えた"
END = "## 手元で再集計する"


def unique(records):
    r = {x["family"]:x for x in records}
    require(len(r)==len(records),"duplicate family")
    return r


def describe(f,selection,runs,pin):
    d = BASE/f
    require((d/"README.md").is_file(),f+" board report")
    a,b = selection["method"],selection["reference"]
    sample = [r for r in read(d/"summary.csv") if (r["group"],r["method"],r["reference"])==("focus",a,b)]
    require(len(sample)==1,"missing comparison "+f+" "+a+"/"+b)
    r = sample[0]
    n = int(r["n"])
    counts = [int(r[k]) for k in ("faster","slower","held")]
    require(sum(counts)==n==int(pin["cases"]),"decision count "+f)
    series = [int(x["series"]) for x in runs]
    require(series in ([1,2],[1,2,3,4]) and
            all(int(x["batches"])==16*int(pin["checked"]) for x in runs),"batches "+f)
    ratios = " / ".join(f'{float(r["speed"+str(j)]):.4f}' for j in series)
    mode = "準備込み" if f in INTEGRATED else "積"
    if f in LANE_USES:
        mode = f"準備＋積{LANE_USES[f]}回"
    return (f'| [{f}]({f}/README.md) | {selection["topic"]} | `{a}` / `{b}` | {mode} | {n} | '
            f'{ratios} | {" / ".join(map(str,counts))} |')


def render():
    picks = unique(read(BASE/"highlights.csv"))
    pins = unique(read(BASE/"replays.csv"))
    raw = read(BASE/"runs.csv")
    completed = defaultdict(list)
    for x in raw:
        completed[x["family"]].append(x)
    require(set(completed)<=pins.keys() and set(picks)==set(pins),"missing comparison or receipt")
    # Reject typos for pending boards before the hardware run begins.
    for name,rec in picks.items():
        require(rec["method"]+"/"+rec["reference"] in FOCUS[name].split(),"unknown focus "+name)
    done = sorted(completed,key=lambda f:completed[f][0]["began"])
    pending = [f for f in pins if f not in completed]
    links = []
    for f in pending:
        folder = "lanes" if f in LANE_TRIALS else f
        require((BASE.parent/"row-order"/folder/"arm/counts.csv").is_file(),"unverified suite "+f)
        links.append(f'[{f}](../row-order/{folder}/)')
    images = len({r["suite"] for r in pins.values()})
    cases = lambda order:sum(int(pins[f]["checked"]) for f in order)
    batches = sum(int(x["batches"]) for x in raw)
    first = min(datetime.fromisoformat(x["began"]) for x in raw).astimezone(JST)
    last = max(datetime.fromisoformat(x["ended"]) for x in raw).astimezone(JST)
    bad = sum(int(x["bad"]) for x in raw)
    overflow = sum(int(x["setup_overflow"]) for x in raw)
    rows = [describe(f,picks[f],completed[f],pins[f]) for f in done]
    intro = f"""## 実機で終えた{len(done)}実験

[集計する比較](highlights.csv)を実験ごとに一つ選んだ。速度比は同じ入力での**基準の時間÷候補の時間**の中央値。1より大きいと候補が速い。通常は毎回の右表作成と積、出力を含む。`opening` と `braid` は左の準備から1回の積までを続けて計測した。USB転送は全ての時間から除いた。

各系列で5%の幅を越え、時計、順序、巡の方向までそろったものに限り勝敗を付けた。保留には小差も含む。実験をまたいで入力を再使用しているため、合計件数は独立な標本数を表さない。各報告に他の基準を含めた勝敗、準備と容量、元ログがある。

| 実験 | 比べたこと | 候補 / 基準 | 計時 | 入力数 | 速度比 系列順 | 速い / 遅い / 保留 |
|---|---|---|---|---:|---:|---:|
"""
    details = f"""

ARM1176JZF-Sの1コア、OSなし。日本時間{first:%Y年%m月%d日 %H:%M}から{last:%Y年%m月%d日 %H:%M}までに記録した{len(raw)}系列、{batches:,}バッチを再集計した。積に注意印が付いたバッチは{bad:,}件、準備でカウンターがあふれたのは{overflow:,}件。[各系列の時刻と検査結果](runs.csv)を参照。

各系列で入力と方式の順序を正逆に入れ替え、同じ積の反復を測った。反復の途中で毎回出力を読むと計測が変わるため、計測前の暖機とバッチの最後に、出力の全成分、入力のCRC、領域の境界などを検査する。計測時のRAMイメージは実験ごとに固定し、切替時には開発用の互換イメージへRAM上で復帰する。SD上の起動ファイルは変更しない。

## 実機の時間と区別した記録

[QEMUでRAMの起動と復帰を確認した台帳](replays.csv)には{images}イメージ、{len(pins)}実験、入力と方式の組が{cases(pins):,}件ある。実機の測定まで終えたのは{cases(done):,}件。"""
    if pending:
        details += (f"次の{len(pending)}実験、計{cases(pending):,}件はQEMU照合までで、初代Zeroでの速度は未確定。\n\n"
                    +" · ".join(links))
    details += """

公開行列以外に、理論の上限を確かめるための人工入力も使う。一般のFP32行列積や学習全体、モデルの処理速度への換算は行わない。

"""
    return intro+"\n".join(rows)+details


def main(check):
    path = BASE/"README.md"
    prior = path.read_text()
    require(prior.count(START)==prior.count(END)==1,"index headings")
    updated = prior[:prior.index(START)]+render()+prior[prior.index(END):]
    if check:
        require(updated==prior,"stale board index")
    elif updated!=prior:
        path.write_text(updated)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
