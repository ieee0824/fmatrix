// Keep a bounded strip, not an expanded matrix. The inner 16x64 by
// 64x8 micro-panels fit in 6 KiB. The staging area beyond that active
// panel trades RAM for fewer repeated decodes of the right operand.
static int wide_product(float *c, const byte *src, const byte *end, u32 m, u32 k, u32 n,
                        const float *a, const float *b, int use24, totals *stats) {
  const byte *(*decode)(float *, u32, const byte *, const byte *) = use24 ? expand24 : expand;
  enum { STRIP = 256 };
  float right[KR * STRIP], left[MR * KR];
  int packed = a == 0;
  const byte *aend = 0, *bp = 0;
  if (packed) {
    if (end - src < 4)
      return 0;
    u32 alen = *(const u32 *)src;
    src += 4;
    if (alen > (u32)(end - src))
      return 0;
    aend = bp = src + alen;
  }
  clear(c, m * n);
  for (u32 p = 0; p < k; p += KR) {
    u32 d = small(k - p, KR);
    const byte *next = src;
    for (u32 col = 0; col < n; col += STRIP) {
      if (stats)
        profile_slice(stats, 1);
      u32 width = small(STRIP, n - col);
      for (u32 j = 0; j < width; j += NR) {
        u32 w = small(NR, width - j);
        if (packed) {
          bp = decode(right + d * j, d * w, bp, end);
          if (!bp)
            return 0;
        } else
          pack_right(right + d * j, b + p * n + col + j, d, w, n);
      }
      next = src;
      for (u32 i = 0; i < m; i += MR) {
        u32 h = small(m - i, MR);
        if (packed) {
          next = decode(left, d * h, next, aend);
          if (!next)
            return 0;
        } else {
          for (u32 r = 0; r < h; r++)
            for (u32 z = 0; z < d; z++)
              left[r * d + z] = a[(i + r) * k + p + z];
        }
        for (u32 j = 0; j < width; j += NR)
          fast_tile(c + i * n + col + j, left, right + d * j, h, d, small(NR, width - j), n);
      }
    }
    src = next;
  }
  return !packed || (src == aend && bp == end);
}
