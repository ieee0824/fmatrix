// Raw signed bytes are an exact representation only for integral inputs.
// 8192 * 128^2 fits in int32. The final conversion rounds to float32 once.
extern void dot4(const byte *, const byte *, u32, int *);
static inline void store_dot(float *c, u32 pos, int sum, int raw) {
  if (raw)
    ((int *)c)[pos] = sum;
  else
    c[pos] = (float)sum;
}

static void byte_product(float *c, const byte *a, u32 m, u32 k, u32 n, int raw) {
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
          store_dot(c, r * n + q, s[0], raw);
          if (q + 1 < n)
            store_dot(c, r * n + q + 1, s[1], raw);
          if (r + 1 < m) {
            store_dot(c, (r + 1) * n + q, s[2], raw);
            if (q + 1 < n)
              store_dot(c, (r + 1) * n + q + 1, s[3], raw);
          }
        }
    }
}

#include "byte_slab.h"

// A[i,l] = X[i,l] 2^(r[i]-t[l]), B[l,j] = Y[l,j] 2^(t[l]-u[j]).
// The t vector permits lossless reconstruction but cancels in every dot
// product. Check the range of all output exponents in O(m+n) time.
static int scaled_bytes(float *c, const byte *data, u32 len, u32 m, u32 k, u32 n, int slab) {
  u32 header = ((m + k + n + 1) & ~1u) * 2;
  if (len != header + (((m + 1) & ~1u) + ((n + 1) & ~1u)) * ((k + 3) & ~3u))
    return 0;
  const short *r = (const short *)data, *u = r + m + k;
  int low = u[0], high = u[0];
  for (u32 j = 1; j < n; j++) {
    if (u[j] < low)
      low = u[j];
    if (u[j] > high)
      high = u[j];
  }
  for (u32 i = 0; i < m; i++)
    if (r[i] - high < -126 || r[i] - low > 100)
      return 0;
  if (slab)
    byte_slab(c, data + header, m, k, n, 0);
  else
    byte_product(c, data + header, m, k, n, 0);
  // Every nonzero rounded dot has exponent 0..27. After scaling it
  // remains normal, so an unsigned exponent adjustment is exact.
  for (u32 i = 0; i < m; i++) {
    u32 *row = (u32 *)(c + i * n);
    u32 offset = (u32)r[i] << 23;
    for (u32 j = 0; j < n; j++)
      if (row[j])
        row[j] += offset - ((u32)u[j] << 23);
  }
  return 1;
}
