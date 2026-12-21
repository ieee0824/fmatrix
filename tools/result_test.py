"""Exercise version-20 raw and packed reads against a known FP32 row."""
from struct import pack, unpack_from


def verify_result(call, p):
    def words(*values):
        return pack(f"<{len(values)}I", *values)

    def packed(data, pos, count):
        assert unpack_from("<III", data) == (7, pos, count)
        kind = unpack_from("<I", data, 12)[0]
        if not kind:
            return data[16:], []
        assert kind == 1 and len(data) < count+16
        cursor, widths, result = 16, [], bytearray()
        for i in range(0, count//4, 256):
            n = min(256, count//4 - i)
            width, e = data[cursor:cursor+2]
            widths.append(width)
            cursor += 2
            if width == 4:
                result.extend(data[cursor:cursor+4*n])
                cursor += 4*n
            elif width == 0:
                result.extend(bytes(4*n))
            else:
                assert 1 <= width <= 3 and 1 <= e <= 254
                for _ in range(n):
                    v = int.from_bytes(data[cursor:cursor+width], "little", signed=True)
                    result.extend(pack("<f", v * 2.0**(e-127)))
                    cursor += width
        assert cursor == len(data)
        return bytes(result), widths

    values = ([0]*256 + [-127.0, 1, 3.5*2, 0]*64 + [0.5, 1024, -231.5, -1]*64
              + [-70001, 1, 81, 0]*64 + [1, 2.0**-24, -0.125, 1.25]*64
              + [-0.25, 1, 0, 2.75, -3])
    result = pack(f"<{len(values)}f", *values)
    req = words(13, 1, 1, len(values), 1, 0) + result + words(0x3f800000)
    for pos in range(0, len(req), 4064):
        data = req[pos:pos+4064]
        assert call(p, 2, words(18, 7, len(req), pos)+data) == words(7, pos+len(data))
    call(p, 2, words(19, 7))
    for start, count in [(0, len(result)), (4*1024, 4*256), (12, 4*283), (0, 4*256), (4*256, 4)]:
        q = words(28, 7, start, count)
        reply = call(p, 2, q)
        assert call(p, 2, q) == reply
        out, widths = packed(reply, start, count)
        assert out == result[start:start+count]
        if count == len(result):
            assert widths == [0, 1, 2, 3, 4, 1], widths
        assert call(p, 2, words(20, 7, start, count)) == words(7, start)+out
    for start, count in [(0, 0), (0, 5), (3, 4), (0, len(result)+4), (len(result), 4)]:
        call(p, 2, words(28, 7, start, count), 4)
    print("verified output compression, raw fallback and idempotent reads", flush=True)
