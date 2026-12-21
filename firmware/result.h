// Return a reversible view of a completed FP32 result. The resident FP32
// output is untouched, so raw and packed reads may be repeated in any order.
// Groups of at most 256 values use two header bytes (width, biased unit).
static u32 output_record(byte *out, const u32 *src, u32 n) {
  int unit = 255, high = 0;
  for (u32 i = 0; i < n; i++) {
    u32 u = src[i];
    if (!u)
      continue;
    int e = (int)((u >> 23) & 255);
    if (e == 0 || e == 255)
      goto raw; // preserve -0, nonnormal values and NaN payloads
    u32 mag = 0x800000u | (u & 0x7fffffu);
    int low = e - 23 + __builtin_ctz(mag);
    if (low < unit)
      unit = low;
    if (e > high)
      high = e;
    if (unit < 1 || high - unit > 22)
      goto raw;
  }
  if (!high) {
    out[0] = out[1] = 0;
    return 2;
  }
  // Reserve the sign bit on both sides. Negative powers at the most
  // negative signed boundary may use a wider record, never fewer bits.
  u32 width = high - unit < 7 ? 1 : high - unit < 15 ? 2 : 3;
  out[0] = (byte)width;
  out[1] = (byte)unit;
  byte *p = out + 2;
  for (u32 i = 0; i < n; i++) {
    u32 u = src[i], value = 0;
    if (u) {
      u32 shift = 23u + (u32)unit - ((u >> 23) & 255);
      u32 mag = (0x800000u | (u & 0x7fffffu)) >> shift;
      value = (u >> 31) ? 0u - mag : mag;
    }
    *p++ = (byte)value;
    if (width >= 2)
      *p++ = (byte)(value >> 8);
    if (width == 3)
      *p++ = (byte)(value >> 16);
  }
  return 2 + n * width;

raw:
  out[0] = 4;
  out[1] = 0;
  for (u32 i = 0; i < 4 * n; i++)
    out[i + 2] = ((const byte *)src)[i];
  return 2 + 4 * n;
}

static u32 packed_result(u32 *out, const u32 *src, u32 count) {
  if (count & 3)
    return 0;
  out[2] = count;
  byte *dst = (byte *)(out + 4);
  u32 used = 0;
  // Worst temporary size is 512 KiB + 1024 bytes, well inside the
  // monitor's TX region below the bulk input at TX + 8 MiB.
  for (u32 i = 0; i < count / 4; i += 256)
    used += output_record(dst + used, src + i, small(256, count / 4 - i));
  out[3] = used < count;
  if (!out[3]) {
    for (u32 i = 0; i < count; i++)
      dst[i] = ((const byte *)src)[i];
    used = count;
  }
  return 16 + used;
}
