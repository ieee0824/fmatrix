// Streamed multiplication uses a contiguous request up to 129 MiB and
// an FP32 output up to 64 MiB. Only small frames occupy the monitor's
// RX/TX buffers while this workspace is live. No SD scratch is needed.
// [0x02200000,0x06200010) overlaps ordinary RX beyond its first 2 MiB.
// [0x07800000,0x0f900000) overlaps ordinary TX and resident input slots.
#include "result.h"
#define BULK_C ((byte *)0x02200000u)
#define BULK_INPUT ((byte *)0x07800000u)
#define BULK_STATE ((volatile u32 *)0x06f40000u)
enum { BULK_MAGIC = 0x31425346, BULK_MAX = 129u << 20, BULK_OUT = 64u << 20 };
static u32 compute(const byte *, u32, byte *, u32, int);

static void bulk_close(void) {
  if (BULK_STATE[0] == BULK_MAGIC) {
    BULK_STATE[0] = 0;
    // Never interpret streamed matrix words as resident slot headers.
    for (u32 i = 0; i < 8; i++)
      ((volatile u32 *)(0xc000000 + i * 0x800000))[1] = 0;
  }
}
// State = magic, host identifier, expected length, high water mark,
// result length. Stop-and-wait frames are CRC checked by the monitor.
// Request 19 is idempotent if its acknowledgement was lost.
static u32 bulk(const u32 *x, u32 len, u32 *out) {
  volatile u32 *s = BULK_STATE;
  if (len < 8 || len > 4096)
    return 0;
  u32 id = x[1];
  if (x[0] == 18) {
    if (len <= 16)
      return 0;
    u32 total = x[2], pos = x[3], count = len - 16;
    if (total < 24 || total > BULK_MAX || pos > total || count > total - pos)
      return 0;
    if (!pos) {
      s[0] = BULK_MAGIC;
      s[1] = id;
      s[2] = total;
      s[3] = s[4] = 0;
    }
    if (s[0] != BULK_MAGIC || s[1] != id || s[2] != total || pos > s[3])
      return 0;
    const byte *data = (const byte *)(x + 4);
    for (u32 i = 0; i < count; i++)
      BULK_INPUT[pos + i] = data[i];
    s[4] = 0;
    s[3] = pos + count;
    out[0] = id;
    out[1] = pos + count;
    return 8;
  }
  if (s[0] != BULK_MAGIC || s[1] != id || s[2] < 24 || s[2] > BULK_MAX || s[2] != s[3])
    return 0;
  const u32 *res = (const u32 *)BULK_C;
  if (x[0] == 19 && len == 8) {
    const u32 *q = (const u32 *)BULK_INPUT;
    if (q[0] < 3 || q[0] == 4 || q[4] != 1 || q[5] != 0)
      return 0;
    if (!s[4])
      s[4] = compute(BULK_INPUT, s[2], BULK_C, BULK_OUT + 16, 1);
    if (s[4] <= 16 || s[4] > BULK_OUT + 16)
      return 0;
    for (u32 i = 0; i < 4; i++)
      out[i] = res[i];
    out[4] = s[4] - 16;
    out[5] = id;
    return 24;
  }
  if ((x[0] == 20 || x[0] == 28) && len == 16) {
    u32 pos = x[2], count = x[3];
    if (s[4] <= 16 || s[4] > BULK_OUT + 16 || !count || count > (512u << 10) || pos > s[4] - 16 ||
        count > s[4] - 16 - pos)
      return 0;
    out[0] = id;
    out[1] = pos;
    if (x[0] == 28) {
      if (pos & 3)
        return 0;
      return packed_result(out, (const u32 *)(BULK_C + 16 + pos), count);
    }
    byte *dst = (byte *)(out + 2);
    for (u32 i = 0; i < count; i++)
      dst[i] = BULK_C[16 + pos + i];
    return count + 8;
  }
  return 0;
}
