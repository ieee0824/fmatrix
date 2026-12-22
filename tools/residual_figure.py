"""Static report figure generated from the two single-thread size sweeps."""
import csv
import math
import sys
from pathlib import Path
from xml.sax.saxutils import escape


def chart(data):
    main, repeat = {}, {}
    for row in data:
        if row["case"].startswith("step:") and row["suite"] in ("size", "repeat"):
            width = int(row["case"].split(":")[1])
            (main if row["suite"] == "size" else repeat)[width] = row
    if not main or not repeat or set(repeat)-set(main):
        raise ValueError("missing matched sizes")
    left, right = 104, 941
    x = lambda q: left + (right-left)*(math.log2(q)-5)/7
    y = lambda v: 356 - 36*math.log2(v)
    out = ['<svg xmlns="http://www.w3.org/2000/svg" width="1120" height="616" viewBox="0 0 1120 616" role="img" aria-labelledby="t d">',
           '<title id="t">段差を持つ正方行列の単一スレッド速度比</title>',
           '<desc id="d">単一スレッドのBLASと比較した圧縮後の積と圧縮込み初回。線は昇順の中央値。縦の線は10往復の最小と最大。白抜きのひし形は別の降順試行。</desc>',
           '<rect width="1120" height="616" rx="14" fill="#f8fafb"/>',
           '<g font-family="system-ui, sans-serif" fill="#142b3e">']
    def text(x0,y0,label,size=16,anchor="start",color="#142b3e",bold=400):
        out.append(f'<text x="{x0:.2f}" y="{y0:.2f}" font-size="{size}" text-anchor="{anchor}" fill="{color}" font-weight="{bold}">{escape(str(label))}</text>')
    def line(a,b,c,d,color,width=1):
        out.append(f'<path d="M{a:.2f} {b:.2f} L{c:.2f} {d:.2f}" stroke="{color}" stroke-width="{width}"/>')
    text(34,42,"段差のある行列は、どの大きさで速くなるか",25,bold=700)
    text(34,73,"Apple M2  /  1スレッド  /  密な全出力を作成  /  各点10往復",16,color="#485f72")
    text(104,104,"速度比 ＝ Accelerate SGEMM の時間 ÷ 差分積の時間",16)
    text(104,580,"丸は小さい順、ひし形は大きい順の中央値。縦の線は各10往復の最小〜最大。両軸は対数目盛。",16,color="#425971")
    for i in range(5,13):
        px=x(2**i)
        line(px,124,px,520,"#dde6eb")
        text(px,545,f"{2**i:,}",16,"middle")
    text(970,544,"辺の長さ",16)
    for v,label in [(1/16,"1/16"),(1/4,"1/4"),(1,"1"),(4,"4"),(16,"16"),(64,"64")]:
        py=y(v)
        line(89,py,955,py,"#60788c" if v==1 else "#d5e0e8",2 if v==1 else 1)
        text(77,py+5,label+"倍",16,"end")
    text(970,y(1)+5,"同じ時間",15,color="#425971")
    for name,prefix,color,dy,label in (("speed","","#006b63",0,"積のみ"),("first_speed","first_","#8d410f",12,"初回")):
        xx=" ".join(f"{x(w):.1f},{y(float(main[w][name])):.1f}" for w in sorted(main))
        out.append(f'<polyline points="{xx}" stroke="{color}" stroke-width="2.6" fill="none"/>')
        for group,offset in ((main,0),(repeat,8)):
            for w,row in group.items():
                px=x(w)+offset
                py=y(float(row[name]))
                lo,hi=y(float(row[prefix+"lo"])),y(float(row[prefix+"hi"]))
                line(px,lo,px,hi,color,1.7)
                for v in (lo,hi):
                    line(px-3,v,px+3,v,color,1.3)
                if offset:
                    out.append(f'<path d="M{px:.2f} {py-4.5:.2f}l4.5 4.5 -4.5 4.5 -4.5 -4.5z" stroke="{color}" stroke-width="1.8" fill="#f8fafb"/>')
                else:
                    out.append(f'<circle cx="{px:.2f}" cy="{py:.2f}" r="4.2" fill="{color}"/>')
        value=float(main[max(main)][name])
        text(970,y(value)+dy+4,label,17,color=color,bold=650)
        text(970,y(value)+dy+23,f"{value:.2f}倍",16,color=color)
    text(x(160)-14,y(float(main[160]["speed"]))-9,"160角",15,"end","#006b63",600)
    text(x(384)+12,y(float(main[384]["first_speed"]))+29,"384角",15,color="#8d410f",bold=600)
    out.append("</g></svg>")
    return "\n".join(out)+"\n"


if __name__=="__main__":
    with Path(sys.argv[1]).open(encoding="utf8",newline="") as f:
        print(chart(csv.DictReader(f)),end="")
