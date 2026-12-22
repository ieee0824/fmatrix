"""Preload private request images in virtual board RAM and test app v33+.

This saves QEMU UART time only. The real device uses store() over USB.
Use the serial commands for all computation and result checks.
"""
from hashlib import sha256
from pathlib import Path
import struct
import subprocess
from tempfile import TemporaryDirectory
import argparse
import math
from emulate import makecard, words, call, readexact, unpack


def run(requests,dst,bios="build/fmatrix.img"):
    if len(requests)>8 or not requests:
        raise ValueError("one to eight requests")
    with TemporaryDirectory() as d:
        tmp=Path(d)
        image=tmp/"card.img"
        makecard(image)
        args=["qemu-system-arm","-M","raspi0","-display","none","-serial","stdio","-monitor","none",
              "-nic","none","-bios",str(bios),"-drive",f"file={image},if=sd,format=raw"]
        sizes=[]
        for i,path in enumerate(requests):
            data=path.read_bytes()
            assert 64<len(data)<=0x7ffff8
            sizes.append(len(data))
            slot=tmp/f"slot-{i}.bin"
            slot.write_bytes(words(len(data),0x314d5246)+data)
            args+=["-device",f"loader,file={slot},addr={0xc000000+i*0x800000},force-raw=on"]
        with subprocess.Popen(args,stdin=subprocess.PIPE,stdout=subprocess.PIPE,bufsize=0) as p:
            try:
                line=b""
                while not line.endswith(b"READY\r\n"):
                    line+=readexact(p,1)
                    if len(line)>512:
                        raise ValueError("no virtual boot")
                assert b"APP OK" in line
                for i,path in enumerate(requests):
                    raw=path.read_bytes()
                    op,n,flags,known=unpack(raw[:16])
                    assert op==110 and 1<=known<=n<=64
                    req=words(17,i,sizes[i],1,0)
                    reply=call(p,2,req)
                    us,reps,checksum,ver=unpack(reply[:16])
                    assert reps==1 and ver>=33 and len(reply)==16+n*(4352+1)*4
                    out=reply[16:16+n*4352*4]
                    scores=struct.unpack("<"+"f"*(4352*n),out)
                    assert all(math.isfinite(x) for x in scores)
                    for t,top in enumerate(unpack(reply[len(out)+16:])):
                        row=scores[4352*t:4352*(t+1)]
                        assert top==row.index(max(row))
                    c=0
                    for v in unpack(reply[16:]):
                        c=(31*c+v)&0xffffffff
                    assert c==checksum
                    short=unpack(call(p,2,words(17,i,sizes[i],1,1)))
                    assert short[1:]==(reps,checksum,ver)
                    if ver>=42:
                        if flags&32:
                            phases=unpack(call(p,2,words(17,i,sizes[i],1,4)))
                            assert len(phases)==23 and phases[1:4]==short[1:4] and not any(phases[4:10])
                            assert phases[0]==sum(phases[10:]) and phases[0]>0
                            call(p,2,words(17,i,sizes[i],2,4),4)
                        else:
                            call(p,2,words(17,i,sizes[i],1,4),4)
                    print(f"verified app={ver} steps={n} profile={path.stem} logits_sha256={sha256(out).hexdigest()}",flush=True)
                    if dst:
                        dst.mkdir(parents=True,exist_ok=True)
                        with (dst/(path.stem+".logits")).open("xb") as f:
                            f.write(out)
                # Corrupt only RAM in the private emulator. Request length
                # must stay unchanged while replacing one header word.
                for index,value in ((1,65),(1,0),(2,0x80000000),(3,0),(6,0),(7,1),(8,83),(10,0xffffffff),(14,99),(sizes[0]//4-1,4352)):
                    offset=4*index
                    original=requests[0].read_bytes()[offset:]
                    def update(tail):
                        # Updating offset zero opens a new slot, and a short
                        # write truncates it. For these tests retain the end
                        # only through a short tail write where possible.
                        assert offset>0
                        ack=unpack(call(p,2,words(16,0,offset)+tail))
                        assert ack==(sizes[0],)
                    if len(original)>4096:
                        short=bytearray(requests[0].read_bytes()[:64])
                        short[offset:offset+4]=words(value)
                        call(p,2,bytes(short),4)
                    else:
                        update(words(value)+original[4:])
                        call(p,2,words(17,0,sizes[0],1,0),4)
                        update(original)
                print("PASS finite full outputs, argmax, repeated checksums and invalid frames",flush=True)
            finally:
                p.terminate()


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("requests",type=Path,nargs="+")
    parser.add_argument("--dst",type=Path)
    parser.add_argument("--bios",default="build/fmatrix.img")
    args=parser.parse_args()
    run(args.requests,args.dst,args.bios)
