"""Replay on raspi0 before measuring a single designated ARM1176 via USB."""
import argparse
from hashlib import sha256
import json
from pathlib import Path

from build_probe import CRC, FIXTURES, NAMES, OUT, PILLM, event0, inventory, require, suite_for
from link import board, simulation, words
from schedule import acquire, prepare_folder


def inspect_images(out, *, restore_only=False):
    meta = json.loads((out / "image.json").read_text())
    data = (out / "kernel.img").read_bytes()
    back = (out / "return.bin").read_bytes()
    roster = (out / "inputs.json").read_bytes()
    require(sha256(data).hexdigest()==meta["sha256"] and len(data)==meta["size"] and
            CRC(data)==meta["crc"] and sha256(back).hexdigest()==meta["return_sha256"] and
            CRC(back)==meta["return_crc"] and data.count(back)==1, "inconsistent local images")
    cases = json.loads(roster)
    if not restore_only:
        require({event0(c["family"]) for c in cases}=={meta.get("counter0","access")},
                "wrong counter for this image")
        require(cases == inventory(suite=meta.get("suite","primary")), "changed inputs or ARM instruction references")
    return meta, data, cases, sha256(roster).hexdigest()


def negative(link, meta, case):
    # These requests must all fail before the first valid product.
    link.call(1, error=1, corrupt=True)
    link.call(3, words(case["tag"],0,1,0), error=1)
    link.call(4, words(meta["return_crc"]^1), error=1)
    link.call(2, words(case["tag"])+bytes(64), error=1)
    body = bytearray((FIXTURES/(case["case"]+".pmm1")).read_bytes())
    body[-1] ^= 1
    link.call(2, words(case["tag"])+body, error=1)
    link.load(case)
    link.call(3, words(case["tag"],len(case["methods"]),1,0), error=1)
    link.call(3, words(case["tag"],0,0,0), error=1)
    link.call(3, words(case["tag"],0,case["methods"][0]["reps"]+1,0), error=1)
    link.call(3, words(case["tag"],0,1,1), error=1)
    if case["family"]=="boundary":
        link.call(3, words(case["tag"],0,3,0), error=1)


def replay(link, meta, cases, smoke):
    negative(link,meta,cases[0])
    total = 0
    for case in cases:
        link.load(case)
        for m in case["methods"]:
            if smoke:
                print("  checking",m["method"],flush=True)
            link.measure(case,m,1 if smoke and case["family"]!="boundary" else m["reps"])
            total += 1
        print("verified",case["case"],total,flush=True)
    return total


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--hardware",action="store_true",help="use the Pi-LLM development device")
    ap.add_argument("--direct",action="store_true",help="start the monitor directly in QEMU")
    ap.add_argument("--restore",action="store_true",help="only leave an identified running RAM probe")
    ap.add_argument("--replicate",action="store_true",help="collect the extra pair of runs")
    ap.add_argument("--smoke",action="store_true",help="quick QEMU launch and return check")
    ap.add_argument("--family",choices=NAMES,default="paint")
    ap.add_argument("--pillm",type=Path,default=PILLM)
    ap.add_argument("--out",type=Path)
    args = ap.parse_args()
    require(not args.hardware or not (args.smoke or args.direct), "use full replay for hardware")
    require(not args.restore or args.hardware, "restore requires a real RAM session")
    require(not args.replicate or (args.hardware and not args.restore), "replication requires hardware")
    suite = suite_for(args.family)
    dest = OUT if suite=="primary" else OUT.with_name("zeroprobe-"+suite)
    out = (args.out or dest).resolve()
    meta,data,roster,digest = inspect_images(out, restore_only=args.restore)
    cases = [c for c in roster if c["family"]==args.family]
    require(cases and meta.get("suite","primary")==suite,"wrong guest for this suite")
    if args.smoke:
        cases = cases[:1]
    receipt = out / ("replay-"+args.family+".json")
    proof = dict(sha256=meta["sha256"],roster=digest,family=args.family,
                 checked=sum(len(c["methods"]) for c in cases))
    if args.hardware and not args.restore:
        require(json.loads(receipt.read_text())==proof, "full QEMU check required")
        first = 3 if args.replicate else 1
        folder = prepare_folder(args.family, first)
    device = board() if args.hardware else simulation(out,args.pillm,meta,handoff=not args.direct)
    with device as link:
        if args.restore:
            link.identify(meta,roster)
            link.restore(meta)
            return
        if not args.direct:
            link.start(data,meta)
        else:
            link.ready(meta)
        try:
            require(link.identify(meta,roster)==0,"unexpected resident input")
            if args.hardware:
                acquire(link,cases,proof,first,folder)
            else:
                require(replay(link,meta,cases,args.smoke)==proof["checked"], "incomplete replay")
        except BaseException:
            # The previous reply may be truncated or the frame may still
            # be incomplete. Re-establish identity before returning.
            if args.hardware:
                link.resync(meta,roster)
                link.restore(meta)
            raise
        link.restore(meta)
    if not (args.hardware or args.smoke or args.direct):
        receipt.write_text(json.dumps(proof,indent=2)+"\n")
    print("complete",proof,flush=True)


if __name__=="__main__":
    main()
