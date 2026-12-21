// Raw signed bytes are an exact representation only for integral inputs.
// 8192 * 128^2 fits in int32. The final conversion rounds to float32 once.
extern void dot4(const byte *, const byte *, u32, int *);
static void byte_product(float *c, const byte *a, u32 m, u32 k, u32 n) {
  u32 depth = (k + 3) & ~3u;
  const byte *b = a + ((m + 1) & ~1u) * depth;
  // Visit 8 rows by 8 columns before moving to the next slab. The common
  // 64-feature case touches only 1 KiB of input within each such tile.
  for (u32 i = 0; i < m; i += 8)
    for (u32 j = 0; j < n; j += 8) {
      for (u32 r = i; r < small(i + 8, m); r += 2)
        for (u32 q = j; q < small(j + 8, n); q += 2) {
          int s[4];
          dot4(a + r * depth, b + q * depth, depth >> 2, s);
          c[r * n + q] = (float)s[0];
          if (q + 1 < n)
            c[r * n + q + 1] = (float)s[1];
          if (r + 1 < m) {
            c[(r + 1) * n + q] = (float)s[2];
            if (q + 1 < n)
              c[(r + 1) * n + q + 1] = (float)s[3];
          }
        }
    }
}
