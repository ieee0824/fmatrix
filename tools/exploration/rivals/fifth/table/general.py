"""Fixed-weight projection, retaining the low 16 bits throughout."""
from random import Random
from check import split,signed


def run():
    rng=Random(5432)
    good=bad=zero=checks=0
    for n in range(2,129):
        widths=split(n,min(4,n))
        for d in range(1,n+1):
            delta=2*d-n
            if not delta:
                zero+=1
                continue
            step=abs(delta)&-abs(delta)
            odd=delta//step
            # This is a constant of the fixed-point format.
            inv=pow(odd,-1,1<<16)
            period=32768//step
            ok=d*step<=128
            assert ok==(255*d<period)
            if not ok:
                z=-128*d
                assert z+period<=127*d
                assert signed(2*step*z,16)==signed(2*step*(z+period),16)
                bad+=1
                continue
            good+=1
            # Generate block totals as well as final sums. Test a selected
            # prefix and an independent random permutation of the inputs.
            b=[rng.randrange(-128,128) for _ in range(n)]
            total=sum(b)
            correction=(inv*total)&65535
            acc=start=0
            for w in widths:
                k=max(0,min(w,d-start))
                a=sum(b[start:start+k])
                t=sum(b[start:start+w])
                value=step*(2*a-t)+(2*k-w)*correction
                other=step*(2*(t-a)-t)+(2*(w-k)-w)*correction
                assert value==-other
                acc=signed(acc+value,16)
                start+=w
            assert acc==2*step*sum(b[:d])
            for y in (-128*d,127*d,sum(b[:d])):
                assert signed(2*step*y,16)//(2*step)==y
                checks+=1
    print('exact-recovery cases',good,'alias cases',bad,'balanced',zero,'sums',checks)


if __name__=='__main__':
    run()
