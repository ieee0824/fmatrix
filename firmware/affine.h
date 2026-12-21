// A row is 2^exp * (X + bias), and B columns use the same form.
// A's sum includes the bias, B's sum excludes it. Check both against
// the interleaved byte stream before using them in a correction.
typedef struct {
  short exp, bias;
  int sum;
} affine_axis;
_Static_assert(sizeof(affine_axis) == 8, "affine wire layout");

static int valid_affine(const affine_axis *v, const byte *data, u32 size, u32 k, int left,
                        int *low, int *high) {
  u32 d = (k + 3) & ~3u;
  *low = 128;
  *high = -150;
  for (u32 i = 0; i < size; i++) {
    int e = v[i].exp, bias = v[i].bias;
    if (e < -149 || e > 127 || bias < -383 || bias > 383)
      return 0;
    if (e < *low)
      *low = e;
    if (e > *high)
      *high = e;
    const u32 *row = (const u32 *)(data + (i & ~1u) * d) + (i & 1);
    int sum = left ? (int)k * bias : 0;
    for (u32 l = 0; l < d; l += 4) {
      u32 packed = row[l >> 1], count;
      // Flipping each sign bit adds 128, then USAD8 sums unsigned bytes.
      u32 x = packed ^ 0x80808080u;
      __asm__("usad8 %0,%1,%2" : "=r"(count) : "r"(x), "r"(0));
      if (l + 4 > k && (packed >> ((k - l) * 8)))
        return 0;
      sum += (int)count - 512;
    }
    if (sum != v[i].sum)
      return 0;
  }
  return 1;
}

static int affine_bytes(float *c, const byte *data, u32 len, u32 m, u32 k, u32 n, int slab) {
  u32 header = (m + n) * 8, d = (k + 3) & ~3u;
  u32 base = ((m + 1) & ~1u) * d;
  if (len != header + base + ((n + 1) & ~1u) * d)
    return 0;
  const affine_axis *a = (const affine_axis *)data, *b = a + m;
  const byte *x = data + header;
  int lo, hi, lo2, hi2;
  if (!valid_affine(a, x, m, k, 1, &lo, &hi) ||
      !valid_affine(b, x + base, n, k, 0, &lo2, &hi2) || lo + lo2 < -126 || hi + hi2 > 96)
    return 0;
  if (slab)
    byte_slab(c, x, m, k, n, 1);
  else
    byte_product(c, x, m, k, n, 1);

  // The sum of absolute bounds on all three terms is at most
  // k * (128^2 + 511*383 + 383*128) = k * 511^2 < INT32_MAX.
  for (u32 i = 0; i < m; i++) {
    for (u32 j = 0; j < n; j++) {
      u32 pos = i * n + j;
      int v = ((int *)c)[pos] + a[i].sum * b[j].bias + a[i].bias * b[j].sum;
      c[pos] = (float)v;
      if (v)
        ((u32 *)c)[pos] += (u32)(a[i].exp + b[j].exp) << 23;
    }
  }
  return 1;
}
