// Reuse signed halfword pairs across output rows and columns. The
// 64x64 right panel uses 8192 bytes and the left pair uses 256 bytes.
// During the inner loop there is no sign extension or exponent handling.
extern void dot64(const u32 *, const u32 *, int *);
static inline void byte_expand(u32 *d, const byte *p) {
  const u32 *s = (const u32 *)p;
  for (u32 z = 0; z < 32; z += 2) {
    u32 x = s[z], y = s[z + 1], a, b, c, e;
    __asm__("sxtb16 %0,%4\nsxtb16 %1,%5\nsxtb16 %2,%4,ror #8\nsxtb16 %3,%5,ror #8"
            : "=&r"(a), "=&r"(b), "=&r"(c), "=r"(e) : "r"(x), "r"(y));
    d[2 * z] = a;
    d[2 * z + 1] = b;
    d[2 * z + 2] = c;
    d[2 * z + 3] = e;
  }
}

// Use C for exact int32 partial sums. Convert to FP32 only at the end.
static inline void accumulate_byte(float *c, u32 index, int part, u32 off, int last) {
  int *acc = (int *)c;
  if (off)
    part += acc[index];
  if (last)
    c[index] = (float)part;
  else
    acc[index] = part;
}

static void byte_slab(float *c, const byte *a, u32 m, u32 k, u32 n, int raw) {
  u32 d = (k + 3) & ~3u;
  if (d < 64) {
    byte_product(c, a, m, k, n, raw);
    return;
  }
  const byte *b = a + ((m + 1) & ~1u) * d;
  u32 left[64] __attribute__((aligned(32))), right[32 * 64] __attribute__((aligned(32)));
  for (u32 p = 0; p < d; p += 64) {
    u32 depth = small(64, d - p);
    int last = !raw && p + depth == d;
    for (u32 col = 0; col < n; col += 64) {
      u32 end = small(col + 64, n);
      if (depth == 64)
        for (u32 j = col; j < end; j += 2)
          byte_expand(right + (j - col) * 32, b + j * d + 2 * p);
      for (u32 i = 0; i < m; i += 2) {
        const byte *input = a + i * d + 2 * p;
        if (depth == 64)
          byte_expand(left, input);
        for (u32 j = col; j < end; j += 2) {
          int v[4];
          if (depth == 64)
            dot64(left, right + (j - col) * 32, v);
          else
            dot4(input, b + j * d + 2 * p, depth >> 2, v);
          u32 pos = i * n + j;
          accumulate_byte(c, pos, v[0], p, last);
          if (j + 1 < n)
            accumulate_byte(c, pos + 1, v[1], p, last);
          if (i + 1 < m) {
            accumulate_byte(c, pos + n, v[2], p, last);
            if (j + 1 < n)
              accumulate_byte(c, pos + n + 1, v[3], p, last);
          }
        }
      }
    }
  }
}
