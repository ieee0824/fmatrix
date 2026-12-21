// Feed two alternating banks of four A and four B values to VFP11.
// The external record format is unchanged. A row strip or an 8-column
// B panel is decoded at a time. Split the latter into two 4-column paths.
typedef void quad_fn(float *, const float *, const float *, u32, u32, u32);
extern quad_fn scalar4, vector4;
enum { QUAD_STRIP = 256 };

static inline void quad_pack_left(float *panel, const float *a, u32 h, u32 d, u32 step) {
  if (h == 4) {
    for (u32 l = 0; l < d; l++) {
      panel[4 * l] = a[l];
      panel[4 * l + 1] = a[l + step];
      panel[4 * l + 2] = a[l + 2 * step];
      panel[4 * l + 3] = a[l + 3 * step];
    }
  } else {
    for (u32 l = 0; l < d; l++)
      for (u32 r = 0; r < 4; r++)
        panel[4 * l + r] = r < h ? a[l + r * step] : 0;
  }
  if (d & 1)
    clear(panel + 4 * d, 4);
}

static inline void quad_pack_right(float *panel, const float *b, u32 d, u32 w, u32 n) {
  for (u32 z = 0; z < w; z += 4) {
    if (z + 4 <= w) {
      for (u32 l = 0; l < d; l++)
        for (u32 q = 0; q < 4; q++)
          panel[l * 4 + q] = b[l * n + z + q];
    } else {
      for (u32 l = 0; l < d; l++)
        for (u32 q = 0; q < 4; q++)
          panel[l * 4 + q] = z + q < w ? b[l * n + z + q] : 0;
    }
    if (d & 1)
      clear(panel + d * 4, 4);
    panel += ((d + 1) & ~1u) * 4;
  }
}

// Stage only the unmatched bottom row group or rightmost partial strip.
__attribute__((noinline)) static void quad_edge(quad_fn *kernel, float *c, const float *a,
                                                const float *b, u32 h, u32 d, u32 w, u32 n) {
  float tmp[4 * QUAD_STRIP] __attribute__((aligned(32)));
  u32 cols = (w + 3) & ~3u;
  clear(tmp, 4 * cols);
  for (u32 i = 0; i < h; i++)
    for (u32 j = 0; j < w; j++)
      tmp[i * cols + j] = c[i * n + j];
  kernel(tmp, a, b, cols, d, cols);
  for (u32 i = 0; i < h; i++)
    for (u32 j = 0; j < w; j++)
      c[i * n + j] = tmp[i * cols + j];
}

// Modes 39..49 stage a block of transposed left rows once per 256
// columns of B. Reuse each smaller substrip of B across the entire block.
// Input decoding order, accumulator order and the 4x4 kernel stay fixed.
__attribute__((noinline)) static int quad_reuse(
    float *c, const float *right, const float *a, const byte **next, const byte *aend, u32 m,
    u32 n, u32 k, u32 p, u32 d, u32 w, u32 mode) {
  quad_fn *kernel = mode == 44 ? scalar4 : vector4;
  u32 stripe = mode == 39 || mode == 45 ? 16 : mode == 41 || mode == 47 ? 64 : 32;
  u32 block = mode == 42 || mode == 48 ? 16 : mode == 43 || mode == 49 ? 128 : 64;
  u32 even = (d + 1) & ~1u;
  float packed[block * KR] __attribute__((aligned(32)));
  float decoded[MR * KR] __attribute__((aligned(32)));
  for (u32 start = 0; start < m; start += block) {
    u32 height = small(block, m - start);
    for (u32 i = 0; i < height; i += MR) {
      u32 h = small(MR, height - i);
      if (!a) {
        *next = expand24(decoded, d * h, *next, aend);
        if (!*next)
          return 0;
      }
      for (u32 r = 0; r < h; r += 4)
        quad_pack_left(packed + (i + r) * even,
                       a ? a + (start + i + r) * k + p : decoded + r * d, small(4, h - r), d,
                       a ? k : d);
    }
    for (u32 j = 0; j < w; j += stripe) {
      u32 width = small(stripe, w - j);
      for (u32 r = 0; r < height; r += 4) {
        float *dst = c + (start + r) * n + j;
        const float *x = packed + r * even, *y = right + j * even;
        if (r + 4 <= height && !(width & 3))
          kernel(dst, x, y, width, even, n);
        else
          quad_edge(kernel, dst, x, y, small(4, height - r), even, width, n);
      }
    }
  }
  return 1;
}

static int quad_product(float *c, const byte *src, const byte *end, u32 m, u32 k, u32 n,
                        const float *a, const float *b, u32 mode, totals *stats) {
  quad_fn *kernel = mode == 36 || mode == 38 ? vector4 : scalar4;
  float right[KR * QUAD_STRIP] __attribute__((aligned(32)));
  float left[4 * KR] __attribute__((aligned(32)));
  float decoded[MR * KR] __attribute__((aligned(32)));
  const byte *aend = 0, *bp = 0;
  if (!a) {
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
    u32 d = small(k - p, KR), even = (d + 1) & ~1u;
    const byte *next = src;
    for (u32 col = 0; col < n; col += QUAD_STRIP) {
      if (stats)
        profile_slice(stats, 1);
      u32 w = small(QUAD_STRIP, n - col);
      for (u32 j = 0; j < w; j += NR) {
        u32 width = small(NR, w - j);
        if (!a) {
          bp = expand24(decoded, d * width, bp, end);
          if (!bp)
            return 0;
          quad_pack_right(right + j * even, decoded, d, width, width);
        } else {
          quad_pack_right(right + j * even, b + p * n + col + j, d, width, n);
        }
      }
      next = src;
      if (mode >= 39) {
        if (!quad_reuse(c + col, right, a, &next, aend, m, n, k, p, d, w, mode))
          return 0;
        continue;
      }
      for (u32 i = 0; i < m; i += MR) {
        u32 h = small(m - i, MR);
        if (!a) {
          next = expand24(decoded, d * h, next, aend);
          if (!next)
            return 0;
        }
        for (u32 r = 0; r < h; r += 4) {
          u32 rows = small(4, h - r);
          quad_pack_left(left, a ? a + (i + r) * k + p : decoded + r * d, rows, d, a ? k : d);
          float *dst = c + (i + r) * n + col;
          if (rows == 4 && !(w & 3))
            kernel(dst, left, right, w, even, n);
          else
            quad_edge(kernel, dst, left, right, rows, even, w, n);
        }
      }
    }
    src = next;
  }
  return a || (src == aend && bp == end);
}
