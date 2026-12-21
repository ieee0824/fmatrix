// The host orders A and B for the VFP11 load instructions. Slabs of
// 64 in K end with one extra zero depth when K is odd. Only a partial
// last block can end at a non-multiple of 64 consecutive floats.
static inline const float *panel4_read(float *buf, const byte **cur, const byte *end, u32 width,
                                       u32 d, int compact) {
  u32 even = (d + 1) & ~1u, count = ((width + 3) & ~3u) * even;
  const float *out;
  if (compact) {
    *cur = expand24(buf, count, *cur, end);
    if (!*cur)
      return 0;
    out = buf;
  } else {
    if ((u32)(end - *cur) < 4 * count)
      return 0;
    out = (const float *)*cur;
    *cur += 4 * count;
  }
  if (d != even) {
    // A nonzero final depth could change all four accumulators.
    for (u32 i = d * 4; i < count; i += 4 * even) {
      const u32 *v = (const u32 *)(out + i);
      if (v[0] | v[1] | v[2] | v[3])
        return 0;
    }
  }
  return out;
}

__attribute__((noinline)) static int panel4_product(float *c, const byte *src, const byte *end,
                                                    u32 m, u32 k, u32 n, int compact) {
  enum { ROWS = 128, COLS = 256, STRIPE = 32 };
  float left[ROWS * KR] __attribute__((aligned(32)));
  float right[COLS * KR] __attribute__((aligned(32)));
  u32 bytes;
  if (compact) {
    if (end - src < 4)
      return 0;
    bytes = *(const u32 *)src;
    src += 4;
  } else {
    bytes = 4 * ((m + 3) & ~3u) * ((k + 1) & ~1u);
    if ((u32)(end - src) != bytes + 4 * ((n + 3) & ~3u) * ((k + 1) & ~1u))
      return 0;
  }
  if (bytes > (u32)(end - src))
    return 0;
  const byte *aend = src + bytes, *bp = aend;
  clear(c, m * n);
  for (u32 p = 0; p < k; p += KR) {
    u32 d = small(k - p, KR), even = (d + 1) & ~1u;
    const byte *ap = src;
    for (u32 col = 0; col < n; col += COLS) {
      u32 w = small(n - col, COLS);
      const float *y = panel4_read(right, &bp, end, w, d, compact);
      if (!y)
        return 0;
      ap = src;
      for (u32 start = 0; start < m; start += ROWS) {
        u32 h = small(m - start, ROWS);
        const float *x = panel4_read(left, &ap, aend, h, d, compact);
        if (!x)
          return 0;
        for (u32 j = 0; j < w; j += STRIPE) {
          u32 width = small(STRIPE, w - j);
          for (u32 i = 0; i < h; i += 4) {
            float *dst = c + (start + i) * n + col + j;
            if (i + 4 <= h && !(width & 3))
              vector4(dst, x + i * even, y + j * even, width, even, n);
            else
              quad_edge(vector4, dst, x + i * even, y + j * even, small(4, h - i), even, width, n);
          }
        }
      }
    }
    src = ap;
  }
  return src == aend && bp == end;
}
