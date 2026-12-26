"""全ての3×3二値入力で、固定次数を仮定しない形式を検査。公開アーカイブ不要。"""
import struct
from expand import pack, signatures, unpack_and_check

B = [-128, 127, 0, -1, 127, 127, -128, 1, 0, -128, 127, -128]
families = (((0, 1, 2),), ((2, 1), (0,)), ((0,), (1,), (2,)))
tested = varied = 0
for rowbits in range(512):
    a = [(rowbits >> i) & 1 for i in range(9)]
    sig = signatures(a, 3, 3)
    varying = len({sum(a[3*i:3*i+3]) for i in range(3)}) > 1
    varied += varying
    y = [sum(a[3*i+j]*B[4*j+k] for j in range(3)) for i in range(3) for k in range(4)]
    for partition in families:
        stream = pack(sig, 3, partition)
        unpack_and_check(stream, 3, 3, a, B, struct.pack("<12i", *y))
        tested += 1
assert varied == 456 and tested == 1536
print("binary 3x3", 512, "nonconstant degrees", varied, "verified images", tested)
