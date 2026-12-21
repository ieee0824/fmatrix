"""Exercise the audit against known products and synthetic VFP timings."""
from datetime import datetime, timedelta, timezone
import unittest

from ref_trial import OLD_OUTPUTS, PLAN, SHORT, WORK, records, shape, shapes_of, summary


class ReferenceTrialTest(unittest.TestCase):
    def setUp(self):
        self.plan=records(PLAN)

    def sample(self,name):
        kind,seed,spec,methods=WORK[name]
        rows=[]
        log=["SD=1 slot=0 generation=5 app=55840 CRC=a1c89f11 sd_error=00000000 USB=1"]
        t=datetime(2026,1,1,tzinfo=timezone.utc)
        for s in shapes_of(spec):
            locked=[r for r in self.plan if r["case"]==name and shape(r)==s]
            prior=next((r for r in records(OLD_OUTPUTS) if r["case"]==name and
                         shape(r)==s and r["method"]==methods[0]),None)
            sha,diff,error=("a"*64,"0","0") if prior is None else (
                prior["output_sha256"],prior["different_from_rounded_fp64"],prior["max_error"])
            for r in locked:
                log.append(f"verified kind={kind} shape={s[0]}x{s[1]}x{s[2]} seed={seed} "
                           f"method={r['method']} count={s[0]*s[2]} different={diff} "
                           f"checksum=12345678 sha256={sha}")
            for j in range(-1,6):
                order=locked if j==-1 or not j%2 else locked[::-1]
                for pos,r in enumerate(order):
                    factor=1 if r["method"] in SHORT else 2
                    rows.append(dict(r,utc=t.isoformat(),version="29",round=str(j),order=str(pos),
                        device_us=str(1000*factor),cycles=str(700000*factor),l1d_access="300",
                        l1d_miss=str(12*factor),max_error=error,overflow="0",roundtrip_us="5000",
                        midr="410fb767",cache_type="1d152152"))
                    t+=timedelta(seconds=1)
        return rows,"\n".join(log)

    def test_expected(self):
        count=0
        for name in WORK:
            rows,log=self.sample(name)
            values=list(summary(name,rows,log,self.plan))
            self.assertEqual(len(values)*7,len(rows))
            count+=len(values)
            for r in values:
                want=2 if r["method"] in SHORT else 1
                for k in ("balanced","ratio","clean_ratio","cycles_ratio"):
                    self.assertEqual(r[k],want)
                self.assertEqual(r["miss_change_pct"],(1/want-1)*100)
        self.assertEqual(count,77)

    def test_reject(self):
        name="holdout"
        rows,log=self.sample(name)
        for field,value in (("version","28"),("crc","broken"),("order","0"),
                ("cycles","1"),("roundtrip_us","5"),("max_error","0.00001")):
            with self.subTest(field=field),self.assertRaises(ValueError):
                list(summary(name,rows[:-1]+[dict(rows[-1],**{field:value})],log,self.plan))
        for bad in (log.replace("app=55840","app=0"),log.replace("sha256=a","sha256=b",1)):
            with self.assertRaises(ValueError):
                list(summary(name,rows,bad,self.plan))
        log+="\n2026-01-01 00:00:06.999000 +0000 UTC retry after serial timeout, op 17 index 3\n"
        stats=list(summary(name,rows,log,self.plan))
        self.assertEqual([r["kept_rounds"] for r in stats[:7]],[4]*6+[6])


if __name__=="__main__":
    unittest.main()
