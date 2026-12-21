// Decode a signed, 24-bit integer times 2^(biased-127) without a VFP
// conversion or a multiplication. A nonzero magnitude fits in 24 bits.
// Its leading one is at bit (31-z), so its FP32 exponent is biased+31-z.
// The normalized leading one contributes one unit to the exponent below.
static inline u32 signed24(u32 bits, u32 biased) {
  int q = (int)(bits << 8) >> 8;
  if (!q)
    return 0;
  u32 mag = (u32)(q < 0 ? -q : q);
  u32 z = (u32)__builtin_clz(mag); // 8..31
  return ((u32)q & 0x80000000u) | (((biased + 30 - z) << 23) + (mag << (z - 8)));
}

static inline u32 load24(const byte *p) {
  return p[0] | (u32)p[1] << 8 | (u32)p[2] << 16;
}

// Same stream as adaptive. No speculative reads across a record boundary,
// including the final partial panel. Use the original decoder for records
// with a different code or a scale where the largest input could overflow.
static const byte *expand24(float *dst, u32 count, const byte *p, const byte *end) {
  while (count) {
    u32 n = small(64, count);
    count -= n;
    if (end - p < 2)
      return 0;
    if (p[0] != 36 || p[1] > 231) {
      p = expand(dst, n, p, end);
      if (!p)
        return 0;
      dst += n;
      continue;
    }
    u32 e = p[1];
    if (!e || (u32)(end - p) < 2 + 3 * n)
      return 0;
    p += 2;
    u32 *out = (u32 *)dst;
    dst += n;
    for (; n && ((u32)p & 3u); n--, p += 3)
      *out++ = signed24(load24(p), e);
    for (; n >= 4; n -= 4, p += 12, out += 4) {
      const u32 *s = (const u32 *)p;
      u32 a = s[0], b = s[1], c = s[2];
      out[0] = signed24(a, e);
      out[1] = signed24((a >> 24) | (b << 8), e);
      out[2] = signed24((b >> 16) | (c << 16), e);
      out[3] = signed24(c >> 8, e);
    }
    for (; n; n--, p += 3)
      *out++ = signed24(load24(p), e);
  }
  return p;
}
