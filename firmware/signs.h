// Signed ternary inner products on ARM1176. No NEON or POPCNT.
// Accumulate independent byte counts before using USAD8 as a horizontal sum.
static inline u32 byte_counts(u32 x) {
  x -= (x >> 1) & 0x55555555u;
  x = (x & 0x33333333u) + ((x >> 2) & 0x33333333u);
  return (x + (x >> 4)) & 0x0f0f0f0fu;
}
static inline u32 byte_total(u32 x) {
  u32 total;
  __asm__("usad8 %0,%1,%2" : "=r"(total) : "r"(x), "r"(0));
  return total;
}

static inline int sign_dot(const u32 *a, const u32 *b, u32 k, u32 words, u32 masks, u32 mixed) {
  u32 missing = 0, different = 0;
  // If there is room, the first zero flags share the final sign word.
  u32 embedded = !masks && mixed;
  u32 free = words * 32 - k;
  u32 lost = embedded ? (a[words - 1] | b[words - 1]) >> (32 - free) : 0;
  if (embedded)
    missing = mixed == 1 ? lost : byte_total(byte_counts(lost));
  for (u32 pos = 0; pos < words;) {
    // 31*8 <= 255: no carry can cross a byte lane.
    u32 stop = small(words, pos + 31), x = 0, y = 0;
    for (; pos < stop && pos < masks; pos++) {
      u32 zero = a[words + pos] | b[words + pos];
      x += byte_counts(zero);
      y += byte_counts((a[pos] ^ b[pos]) & ~zero);
    }
    if (masks)
      missing += byte_total(x);
    for (; pos < stop; pos++) {
      u32 d = a[pos] ^ b[pos];
      if (embedded && !pos)
        d &= ~lost;
      if (embedded && pos == words - 1)
        d &= ~0u >> free;
      y += byte_counts(d);
    }
    different += byte_total(y);
  }
  return (int)k - (int)missing - 2 * (int)different;
}

// For up to 64 features a single or double word can contain the whole
// row, including all missing-value flags. Strip them from the XOR first.
static inline void short_signs(float *c, const u32 *a, const u32 *b, u32 m, u32 k, u32 n,
                               u32 words, u32 mixed) {
  u32 free = words * 32 - k;
  for (u32 i = 0; i < m; i++, a += words) {
    for (u32 j = 0; j < n; j++) {
      const u32 *v = b + j * words;
      u32 lost = mixed ? (a[words - 1] | v[words - 1]) >> (32 - free) : 0;
      u32 missing = mixed <= 1 ? lost : byte_total(byte_counts(lost));
      u32 d = (a[0] ^ v[0]) & ~lost;
      u32 changes = words == 1 ? byte_counts(d & (~0u >> free))
                               : byte_counts(d) + byte_counts((a[1] ^ v[1]) & (~0u >> free));
      *c++ = (float)((int)k - (int)missing - 2 * (int)byte_total(changes));
    }
  }
}

static int signs_product(float *c, const u32 *src, u32 len, u32 m, u32 k, u32 n, int compact) {
  u32 words = (k + 31) >> 5, free = words * 32 - k, mixed = k, masks = words;
  if (compact) {
    u32 header = 4 * (words + 1);
    if (len < header)
      return 0;
    mixed = *src++;
    u32 actual = 0;
    for (u32 w = 0; w < words; w++)
      actual += byte_total(byte_counts(src[w]));
    if (mixed != actual || (src[words - 1] & ~(~0u >> free)))
      return 0;
    masks = mixed <= free ? 0 : (mixed + 31) >> 5;
    src += words;
    len -= header;
  }
  u32 stride = words + masks;
  if (len != 4 * stride * (m + n))
    return 0;
  // Reject nonzero padding. This also bounds the count extracted from the
  // last sign word. There is never a shift by the full word width.
  u32 sign_pad = free - (masks ? 0 : mixed);
  u32 mask_pad = masks ? masks * 32 - mixed : 0;
  for (u32 i = 0; i < m + n; i++) {
    const u32 *row = src + i * stride;
    if ((row[words - 1] & ~(~0u >> sign_pad)) ||
        (masks && (row[stride - 1] & ~(~0u >> mask_pad))))
      return 0;
  }
  const u32 *b = src + m * stride;
  if (!masks && words <= 2) {
    if (words == 1)
      short_signs(c, src, b, m, k, n, 1, mixed);
    else
      short_signs(c, src, b, m, k, n, 2, mixed);
    return 1;
  }
  for (u32 i = 0; i < m; i++, src += stride)
    for (u32 j = 0; j < n; j++)
      *c++ = (float)sign_dot(src, b + j * stride, k, words, masks, mixed);
  return 1;
}
