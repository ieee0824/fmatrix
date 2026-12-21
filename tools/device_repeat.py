"""Audit the completed prefix after the switch to on-device times only.

The v28 registration is intentionally preserved. Ten complete products
were taken, ending at the in-flight product at the change in scope. There
is no estimate of a transfer benefit and no missing pair is imputed.
"""
from argparse import ArgumentParser
from datetime import datetime
import json
from statistics import median

from large_load import repeats
from retain_large import PLAN, PREFIX, REGISTERED, pair_stats, paths, reference, schedule, write

COUNT = 10


def audit(prefix):
    target = json.loads(PLAN.read_text())
    frozen = json.loads(REGISTERED.read_text())
    ref = reference()
    order = list(schedule())
    if (frozen["order"] != [list(k) for k in order] or frozen["version"] != 28 or
            frozen["plan"] != target or frozen["reference"] != ref):
        raise ValueError("original plan changed")
    previous = None
    for num,key in enumerate(order):
        path,log = paths(prefix,*key)
        if num >= COUNT:
            if path.exists() or log.exists():
                raise ValueError("unexpected evidence after the stop")
            continue
        rec = json.loads(path.read_text())
        trace = log.read_text()
        stats = pair_stats(rec, trace, key, target, ref)
        if rec["encoded_bytes"] != frozen["counts"][key[2]]["encoded_bytes"]:
            raise ValueError("unexpected payload")
        retries = repeats(trace)
        if sum(map(len,retries)) != stats["retries"]:
            raise ValueError("retry accounting")
        for tile in rec["tiles"]:
            t = datetime.fromisoformat(tile["utc"].replace("Z","+00:00"))
            if previous and previous >= t:
                raise ValueError("time order")
            previous = t
        times = {f"tile_{i}_us":t["device_us"] for i,t in enumerate(rec["tiles"])}
        if min(times.values()) <= 0 or sum(times.values()) != rec["device_us"]:
            raise ValueError("inconsistent device intervals")
        yield dict(sequence=num+1,round=key[0],position=key[1],transfer=key[2],
                   version=28,mode=54,device_us=rec["device_us"],**times,
                   verified=rec["verified_elements"],peak_bytes=stats["peak_bytes"],
                   retries=stats["retries"],compute_retries=sum(x.count("command") for x in retries),
                   host_load_min=stats["load_min"],host_load_max=stats["load_max"],
                   output_sha256=stats["output_sha256"])


def summarize(data):
    if len(data)!=COUNT or any(r["compute_retries"] for r in data):
        raise ValueError("expected ten complete products and no repeated computation")
    for group,subset in (("all",data),("no_retry",[r for r in data if not r["retries"]])):
        for metric in ("device_us",*(f"tile_{i}_us" for i in range(8))):
            values = [r[metric] for r in subset]
            mid = median(values)
            yield dict(group=group,metric=metric,count=len(values),
                       median_us=mid,min_us=min(values),max_us=max(values),
                       range_us=max(values)-min(values),mad_us=median(abs(v-mid) for v in values),
                       range_percent=100*(max(values)-min(values))/mid)


if __name__=="__main__":
    p=ArgumentParser(description=__doc__)
    p.add_argument("--prefix",default=PREFIX)
    p.add_argument("--summary",action="store_true")
    args=p.parse_args()
    data=list(audit(args.prefix))
    write(list(summarize(data)) if args.summary else data)
