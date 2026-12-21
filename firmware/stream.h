// Streamed multiplication uses a contiguous request up to 129 MiB and
// an FP32 output up to 64 MiB. Only small frames occupy the monitor's
// RX/TX buffers while this workspace is live. No SD scratch is needed.
// [0x02200000,0x06200020) overlaps ordinary RX beyond its first 2 MiB.
// [0x07800000,0x0f900008) overlaps ordinary TX and resident input slots.
#include "result.h"
// Leave room for the result header (16 B) and request header (24 B)
// before the next 32-byte line. Neither offset is in the USB payload.
#define BULK_C ((byte *)0x02200010u)
#define BULK_INPUT ((byte *)0x07800008u)
#define BULK_STATE ((volatile u32 *)0x06f40000u)
enum { BULK_MAGIC = 0x31425346, BULK_MAX = 129u << 20, BULK_OUT = 64u << 20 };
enum { BULK_LEFT = 0x31554146, BULK_PLACEMENT = 0x31504d46 }; // FAU1, distinct from numeric product modes
static u32 compute(const byte *, u32, byte *, u32, int);

static void bulk_close(void) {
  if (BULK_STATE[0] == BULK_MAGIC) {
    BULK_STATE[0] = 0;
    // Never interpret streamed matrix words as resident slot headers.
    for (u32 i = 0; i < 8; i++)
      ((volatile u32 *)(0xc000000 + i * 0x800000))[1] = 0;
  }
}
// Check the actual retained bytes before skipping an upload. This is an
// integrity check for accidental stale state, not an access control.
static __attribute__((noinline)) u32 left_crc(const byte *p, u32 bytes) {
  u32 tab[256], crc = ~0u;
  for (u32 i = 0; i < 256; i++) {
    u32 x = i;
    for (u32 bit = 0; bit < 8; bit++)
      x = (x >> 1) ^ (0xedb88320u & (0u - (x & 1u)));
    tab[i] = x;
  }
  while (bytes--)
    crc = (crc >> 8) ^ tab[(crc ^ *p++) & 255];
  return ~crc;
}

// Reuse only a validated, A-first representation of the previous result.
// The data bytes after the prefix are never considered received. A stale
// result returns zero accepted bytes and keeps the old state intact.
static u32 keep_left(const u32 *x, u32 len, u32 *out) {
  if (len != 40)
    return 0;
  volatile u32 *s = BULK_STATE;
  u32 *q = (u32 *)BULK_INPUT;
  u32 id = x[1], prev = x[2], total = x[3], pos = x[4];
  u32 mode = x[5], m = x[6], k = x[7], n = x[8];
  int patch = mode >= 53 && mode <= PATCH_LAST;
  if (!(patch || mode == 50 || mode == 51 || mode == 14 || mode == 25 || mode == 23 || mode == 37 || mode == 38 ||
        (mode >= 45 && mode <= 49)) ||
      !m || !k || !n || m > 8192 || k > 8192 || n > 8192 || m * n > BULK_OUT / 4 ||
      (unsigned long long)m * k * n > (1ULL << 36) || total > BULK_MAX ||
      pos <= (patch ? 32u : 28u) || pos >= total)
    return 0;
  out[0] = BULK_LEFT;
  out[1] = id;
  out[2] = prev;
  out[3] = 0;
  if (s[0] != BULK_MAGIC || s[2] <= pos || s[2] > BULK_MAX ||
      q[0] != mode || q[1] != m || q[2] != k || q[4] != 1 || q[5] != 0)
    return 16;
  int complete = s[1] == prev && s[3] == s[2] && s[4] > 16 && s[4] <= BULK_OUT + 16;
  int retry = s[1] == id && s[2] == total && s[3] == pos && !s[4] &&
              s[5] == pos && s[6] == prev && q[3] == n;
  if (!complete && !retry)
    return 16;
  // Widen before adding the two lengths from the wire.
  unsigned long long expected = 28ULL + q[6];
  if (patch)
    expected += 4ULL + 8ULL * q[7];
  if (mode == 50) {
    // Raw panel4 has no leading length field. Its zero-padded extent
    // depends only on M and K. Validate both the old and new extents.
    u32 stride = 4 * ((k + 1) & ~1u);
    expected = 24 + stride * ((m + 3) & ~3u);
    if (!q[3] || q[3] > 8192 || s[2] != expected + stride * ((q[3] + 3) & ~3u) ||
        total != expected + stride * ((n + 3) & ~3u))
      return 16;
  }
  if (expected != pos || left_crc(BULK_INPUT + 24, pos - 24) != x[9])
    return 16;
  q[3] = n;
  s[1] = id;
  s[2] = total;
  s[3] = pos;
  s[4] = 0;
  s[5] = pos;
  s[6] = prev;
  out[3] = pos;
  return 16;
}

// State = magic, host identifier, expected length, high water mark,
// result length, pending reused prefix length, predecessor identifier.
// Stop-and-wait frames are CRC checked by the monitor.
// Request 19 is idempotent if its acknowledgement was lost.
static u32 bulk(const u32 *x, u32 len, u32 *out) {
  volatile u32 *s = BULK_STATE;
  if (len < 8 || len > 4096)
    return 0;
  u32 id = x[1];
  if (x[0] == BULK_LEFT)
    return keep_left(x, len, out);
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
    s[5] = s[6] = 0;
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

// Run the same resident request at four streamed address pairs. Copy
// outside the timed region. The 8 MiB cap keeps both work areas disjoint
// from every resident slot and the monitor buffers. No stream survives a
// resident access. Result bytes are returned from the usual TX address.
static __attribute__((noinline)) u32 placement(const u32 *x, u32 len, byte *out, u32 cap) {
  if (len != 24 || x[1] >= 8 || x[5] > 3 || x[4] > 2)
    return 0;
  u32 cmd[5] = {17, x[1], x[2], x[3], x[4]};
  const byte *req = (const byte *)cmd;
  u32 size = sizeof(cmd);
  if (resident(&req, &size, out) != 1)
    return 0;
  byte *input = (byte *)(0x07800000u + ((x[5] & 1) ? 8 : 0));
  byte *result = (byte *)(0x02200000u + ((x[5] & 2) ? 16 : 0));
  for (u32 i = 0; i < size; i++)
    input[i] = req[i];
  u32 bytes = compute(input, size, result, small(cap, 8u << 20), 0);
  for (u32 i = 0; i < bytes; i++)
    out[i] = result[i];
  return bytes;
}
