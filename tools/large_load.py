"""Supplemental sensitivity analysis of the v28 8192-square pairs.

The matched product is the experimental unit. The tile table is a
diagnostic for USB stalls. Tiles are not independent repetitions.
"""
import argparse
from bisect import bisect_left, bisect_right
from datetime import datetime
import json
import re
from statistics import median

from retain_large import PLAN, PREFIX, ORDER, pair_stats, paths, reference, schedule, write

SLOP=100_000_000  # Extra margin in ns when relating wall and monotonic time.
MAX_GAP=7.5
HEADER=re.compile(r"rows 1\.\.8192 of 8192, columns (\d+)\.\.(\d+) of 8192")
OPS={16:"upload",18:"upload",19:"command",28:"download",0x31554146:"retain"}


def repeats(log):
    result=[]
    for line in log.splitlines():
        if row:=HEADER.fullmatch(line):
            j=len(result)
            if tuple(map(int,row.groups()))!=(j*1024+1,(j+1)*1024):
                raise ValueError("bad tile position in log")
            result.append([])
        if "retry after serial timeout" in line:
            retry=re.search(r"retry after serial timeout, op (\d+) index \d+$",line)
            if not result or not retry or int(retry[1]) not in OPS:
                raise ValueError("unrecognized retry")
            result[-1].append(OPS[int(retry[1])])
    if len(result)!=8:
        raise ValueError("incomplete tile log")
    return result


def bounds(rec):
    # fmctl stores a UTC time immediately before each request. The host
    # sampler starts on a monotonic clock before launching the process.
    # Bound (rather than guess) their common unknown origin. Include the
    # entire unknown startup, verification and final file-sync slack.
    t=rec["tiles"]
    stamps=[datetime.fromisoformat(q["utc"].replace("Z","+00:00")) for q in t]
    starts=[round((s-stamps[0]).total_seconds()*1e9) for s in stamps]
    low=rec["layout_ns"]+rec["prepare_ns"]-sum(q["prepare_ns"] for q in t[1:])
    high=rec["process_ns"]-starts[-1]-t[-1]["transfer_compute_ns"]
    if low<0 or high<low-SLOP or any(b-a+SLOP<q["transfer_compute_ns"]
            for a,b,q in zip(starts,starts[1:],t)):
        raise ValueError("inconsistent clock bounds")
    return max(0,low-SLOP),high+SLOP,starts


def tiles(rec,log):
    first,last,delta=bounds(rec)
    times,loads=zip(*rec["load_samples"])
    for j,(t,offset,repeat) in enumerate(zip(rec["tiles"],delta,repeats(log),strict=True)):
        # Take the sample immediately before and after the envelope too.
        start=max(0,bisect_right(times,first+offset)-1)
        end=min(len(times)-1,bisect_left(times,last+offset+t["transfer_compute_ns"]))
        values=loads[start:end+1]
        gaps=[(times[i+1]-times[i])/1e9 for i in range(start,end)]
        if len(values)<2 or not gaps:
            raise ValueError("no bracketing samples")
        sent=t["encoded_bytes"]-t.get("reused_bytes",0)
        yield dict(round=rec["round"],order=rec["order"],name=rec["name"],tile=j,
                 sent_bytes=sent,returned_bytes=t["returned_bytes"],device_s=t["device_us"]/1e6,
                 upload_s=t["upload_ns"]/1e9,download_s=t["download_ns"]/1e9,
                 usb_compute_s=t["transfer_compute_ns"]/1e9,
                 origin_uncertainty_s=(last-first)/1e9,
                 sample_first=start,sample_last=end,max_gap_s=max(gaps),
                 load_min=min(values),load_max=max(values),
                 retries=len(repeat),retry_phases="+".join(repeat))


def load_ranges(data):
    if [(r["round"],r["order"],r["name"]) for r in data]!=list(schedule()):
        raise ValueError("bad paired trial order")
    by={(r["round"],r["name"]):r for r in data}
    pairs=[(by[j,"full"],by[j,"keep"]) for j in range(len(ORDER))]
    def quiet(a,b):
        return max(a["load_max"],b["load_max"])<=8 and max(a["max_sample_gap_s"],b["max_sample_gap_s"])<=MAX_GAP
    def clean(a,b):
        return not(a["retries"] or b["retries"])
    for name,test in (
        ("all",lambda a,b:True),
        ("no_retry",clean),
        ("both_peaks_at_most_8",lambda a,b:clean(a,b) and quiet(a,b)),
        ("one_or_both_above_8",lambda a,b:clean(a,b) and max(a["load_max"],b["load_max"])>8),
        ("both_peaks_at_most_8_span_at_most_1",lambda a,b:clean(a,b) and quiet(a,b) and
            max(a["load_max"],b["load_max"])-min(a["load_min"],b["load_min"])<=1)):
        subset=[(a,b) for a,b in pairs if test(a,b)]
        for metric in ("first_upload_s","other_upload_s","upload_s","device_s","download_s","total_s","process_s"):
            ratios=[a[metric]/b[metric] for a,b in subset]
            yield dict(subset=name,metric=metric,pairs=len(subset),
                rounds="+".join(str(a["round"]) for a,b in subset),
                full_first=sum(a["order"]==0 for a,b in subset),
                full_s=median(a[metric] for a,b in subset) if subset else "",
                keep_s=median(b[metric] for a,b in subset) if subset else "",
                paired=median(ratios) if ratios else "",
                minimum=min(ratios,default=""),maximum=max(ratios,default=""),
                saved_s=median(a[metric]-b[metric] for a,b in subset) if subset else "")


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("op",choices=("tiles","sensitivity"))
    p.add_argument("--prefix",default=PREFIX)
    args=p.parse_args()
    plan=json.loads(PLAN.read_text())
    ref=reference()
    rows,parts=[],[]
    for key in schedule():
        path,log=paths(args.prefix,*key)
        r=json.loads(path.read_text())
        trace=log.read_text()
        summary=pair_stats(r,trace,key,plan,ref)
        items=list(tiles(r,trace))
        if sum(t["retries"] for t in items)!=summary["retries"]:
            raise ValueError("dropped retries")
        parts.extend(items)
        first=items[0]["upload_s"]
        rows.append(dict(summary,first_upload_s=first,other_upload_s=summary["upload_s"]-first))
    write(parts if args.op=="tiles" else list(load_ranges(rows)))


if __name__=="__main__":
    main()
