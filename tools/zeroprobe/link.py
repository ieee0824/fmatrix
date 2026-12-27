"""Use the Pi-LLM RAM handoff, run known tests, and reinstate its developer kernel."""
from contextlib import contextmanager
import fcntl
from hashlib import sha256
import os
from pathlib import Path
import select
import struct
import subprocess
import termios
import time

from build_probe import CRC, FIXTURES, MODEL, require

PORT = Path("/dev/cu.usbmodemPILLM11")
LOCK = Path.home() / "Library/Application Support/pi-llm/queue/PILLM1/device.lock"
MAGIC = 0x31505a46


def words(*v):
    return struct.pack("<%dI" % len(v), *v)


class Link:
    def __init__(self, r, w, hardware):
        self.r, self.w, self.hardware = r, w, hardware
        self.buf = bytearray()

    def write(self, data):
        data = memoryview(data)
        while data:
            if not select.select([], [self.w], [], 10)[1]:
                raise TimeoutError("wire write")
            try:
                n = os.write(self.w, data[:16384])
            except BlockingIOError:
                continue
            if n <= 0:
                raise EOFError("short write")
            data = data[n:]

    def more(self, wait):
        if not select.select([self.r], [], [], max(wait, 0))[0]:
            raise TimeoutError(f"wire reply length {len(self.buf)}")
        try:
            data = os.read(self.r, 4096)
        except BlockingIOError:
            return
        if not data:
            raise EOFError("receiver stopped")
        self.buf.extend(data)

    def read(self, n, limit=30):
        until = time.monotonic()+limit
        while len(self.buf)<n:
            self.more(until-time.monotonic())
        data = self.buf[:n]
        del self.buf[:n]
        return bytes(data)

    def line(self, limit=30):
        until = time.monotonic()+limit
        while b"\n" not in self.buf:
            require(len(self.buf)<4096, "unexpected developer response")
            self.more(until-time.monotonic())
        return self.read(1+self.buf.index(b"\n")).decode("ascii").strip()

    def dev(self, cmd):
        self.write((":dev "+cmd+"\n").encode("ascii"))
        return self.line()

    def idle(self, returning=None):
        # Preserve the original SFM2 model on this particular development
        # board. Never begin a transfer over another active update.
        until = time.monotonic()+210
        if not self.hardware:
            msg = self.line(90)
            require(msg.startswith(f"SARA MODEL ready crc={MODEL[1]:08x} load_us="),msg[:120])
        while time.monotonic()<until:
            self.write(b"!")
            msg = self.line(40)
            if not msg.startswith("Pi-LLM ready"):
                raise ValueError(f"unexpected greeting {msg[:120]}")
            f = msg.split()
            require(len(f)==5 and f[2]=="sara-dev1", "expected the SFM2 dev-cold loader")
            if f[3] in ("checking", "loading", "starting", "init", "boot"):
                time.sleep(.4)
                continue
            require(f[3]=="ready" and int(f[4],16)==MODEL[1], msg)
            s = self.dev("info").split()
            require(len(s)==12 and s[:2]==["DEV","info"] and s[2] in ("ram","sd") and
                    (int(s[4],16),int(s[5],16))==MODEL and s[6:8]==["1","idle"], "model or stage mismatch")
            if returning is not None:
                require(s[2]=="ram" and int(s[3],16)==returning, "restored image")
            print("Pi-LLM",s[2],"image",s[3],"model",s[5],"valid idle",flush=True)
            return s
        raise TimeoutError("model start")

    def start(self, data, meta):
        size, crc = len(data), CRC(data)
        require((size,crc,sha256(data).hexdigest())==(meta["size"],meta["crc"],meta["sha256"])
                and 32 <= size <= 8<<20 and data[:12]==b"\x03\0\0\xeaPILLMDEV"
                and struct.unpack_from("<2I",data,12)==MODEL,"RAM probe image")
        old = self.idle()
        require(old[2]=="sd" or int(old[3],16)==meta["return_crc"], "another RAM session")
        label = f"{size:08x} {crc:08x}"
        s = self.dev("begin "+label).split()
        require(len(s)==12 and s[:8]==old[:7]+["kernel"] and s[8:]==label.split()+["00000000"]*2,
                "developer begin")
        for pos in range(0,size,32768):
            packet = data[pos:pos+32768]
            n = len(packet)
            reply = self.dev(f"data {pos:08x} {n:08x} {CRC(packet):08x}")
            require(reply==f"DEV send {pos:08x}", reply)
            self.write(packet)
            phase = "ready" if pos+n==size else "kernel"
            reply = self.line()
            require(reply==f"DEV ok {pos+n:08x} {phase}", reply)
        ready = self.dev("info").split()
        require(ready==old[:7]+["ready"]+label.split()+[f"{size:08x}","00000000"],
                "verified kernel required, no model transfer")
        require(self.dev(f"run {crc:08x}")==f"DEV go {crc:08x}", "RAM handoff")
        self.ready(meta)

    def ready(self,meta):
        if not self.hardware and meta.get("uart_ready"):
            require(self.line(30)=="FZP1","missing probe greeting")
        else:
            time.sleep(.45 if self.hardware else 2)

    def call(self, op, data=b"", error=0, timeout=30, *, corrupt=False):
        require(not corrupt or not self.hardware, "negative tests only in QEMU")
        self.write(words(MAGIC, op, len(data), CRC(data) ^ int(corrupt))+data)
        magic, err, n, check = struct.unpack("<4I",self.read(16,timeout))
        require(magic==MAGIC and n%4==0 and n<=144, "framing")
        reply = self.read(n)
        require(CRC(reply)==check and err==error, f"op={op} error={err} len={n}")
        return struct.unpack("<%dI" % (n//4), reply)

    def identify(self, meta, cases):
        version, crc, usb, count, selected, back = self.call(1)
        require((version,crc,usb,count,back)==(1,meta["crc"],int(self.hardware),len(cases),meta["return_crc"]),
                f"wrong probe {(version,crc,usb,count,back)}")
        print("probe",hex(crc),"USB",usb,"registered cases",count,flush=True)
        return selected

    def resync(self, meta, cases):
        require(self.hardware, "hardware recovery only")
        # Allow an unfinished frame to expire and discard stale input.
        # Never repeat an update or a measurement following an error.
        time.sleep(3.25)
        self.buf.clear()
        termios.tcflush(self.r,termios.TCIFLUSH)
        return self.identify(meta,cases)

    def load(self, case):
        data = (FIXTURES / (case["case"]+".pmm1")).read_bytes()
        require(sha256(data).hexdigest()==case["sha256"], "input changed")
        require(self.call(2,words(case["tag"])+data)==(case["tag"],case["crc"]),"resident input")

    def measure(self, case, m, reps):
        args = case["tag"],m["id"],reps,int(self.hardware)
        r = self.call(3,words(*args),timeout=120)
        require(len(r)==22 and r[:4]==args and r[4:6]==(m["left"],m["work"]) and
                r[7]==case["m"]*4,f"wrong plan {case['case']} {m['method']} {r[:8]}")
        require(r[6]==m["allocated"],f"unexpected setup bytes {case['case']} {m['method']} {r[6]} != {m['allocated']}")
        if self.hardware:
            require(r[13] & 0xff00fff0 == r[20] & 0xff00fff0 == 0x4100b760 and r[14]==r[21], "ARM1176 PMU")
        else:
            require(not any(r[9:15]+r[16:22]), "PMU must be off")
        return r

    def restore(self, meta):
        c = meta["return_crc"]
        require(self.call(4,words(c))==(c,), "warm return")
        time.sleep(.45)
        self.idle(c)


@contextmanager
def board():
    # Use the same nonblocking exclusive device lock as the Pi-LLM CLI.
    lock = os.open(LOCK, os.O_RDWR | os.O_NOFOLLOW)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX|fcntl.LOCK_NB)
        fd = os.open(PORT,os.O_RDWR|os.O_NOCTTY|os.O_NONBLOCK|os.O_NOFOLLOW)
        try:
            old = termios.tcgetattr(fd)
            attr = termios.tcgetattr(fd)
            attr[:6] = [0,0,termios.CS8|termios.CREAD|termios.CLOCAL,0,termios.B115200,termios.B115200]
            attr[6][termios.VMIN], attr[6][termios.VTIME] = 1,0
            termios.tcsetattr(fd,termios.TCSAFLUSH,attr)
            try:
                yield Link(fd,fd,True)
            finally:
                termios.tcsetattr(fd,termios.TCSANOW,old)
        finally:
            os.close(fd)
    finally:
        os.close(lock)


@contextmanager
def simulation(out,pillm,meta,*,handoff=True):
    # A warm entry into the unmodified local loader, or directly into
    # the probe for replay. Model and all build products remain local.
    old = (out/"return.bin").read_bytes()
    require(sha256(old).hexdigest()==meta["return_sha256"],"return image")
    image = out/("return.bin" if handoff else "kernel.img")
    model = pillm/"build/sarashina/dev/boot/MODEL.SFM"
    require(model.stat().st_size==MODEL[0],"reference archive size")
    boot = out/"warm.bin"
    # ldr r0,magic; mvn r1,r0; ldr r2,crc; mvn r3,r2; b 0x8000
    boot.write_bytes(words(0xe59f000c,0xe1e01000,0xe59f2008,0xe1e03002,0xea000ffa,
                           0x504c4431,CRC(image.read_bytes())))
    args = ["qemu-system-arm","-M","raspi0","-accel","tcg,thread=single","-display","none",
            "-serial","stdio","-monitor","none","-nic","none"]
    for path, addr in ((model,0x5000000),(image,0x8000),(boot,0x4000)):
        require("," not in str(path),"unsupported path")
        args.extend(["-device", f"loader,file={path},addr={addr:#x},force-raw=on"])
    args.extend(["-device","loader,addr=0x4000,cpu-num=0"])
    with subprocess.Popen(args,stdin=subprocess.PIPE,stdout=subprocess.PIPE,bufsize=0) as p:
        try:
            os.set_blocking(p.stdin.fileno(),False)
            yield Link(p.stdout.fileno(),p.stdin.fileno(),False)
        finally:
            if p.poll() is None:
                p.terminate()
            try:
                p.wait(5)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
